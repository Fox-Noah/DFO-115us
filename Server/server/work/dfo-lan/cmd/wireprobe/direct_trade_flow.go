package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
)

// directTradeInvite is a pending C10 mode-1 invitation. The client generated
// requestData is echoed back in the N7 notice; the server never treats it as
// authorization or as an offer.
type directTradeInvite struct {
	from, target *lanPeer
	requestData  uint32
	expires      time.Time
}

// directTradeHub owns invitations and live sessions across connections. A
// session is registered under both character IDs so each side's C24 can find
// the same revision without relying on client-reported ownership.
type directTradeHub struct {
	mu       sync.Mutex
	invites  map[uint16]*directTradeInvite
	sessions map[int64]*directTradeSession
}

func newDirectTradeHub() *directTradeHub {
	return &directTradeHub{invites: make(map[uint16]*directTradeInvite), sessions: make(map[int64]*directTradeSession)}
}

func (h *directTradeHub) session(character int64) *directTradeSession {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sessions[character]
}

func (h *directTradeHub) register(session *directTradeSession) bool {
	if h == nil || session == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, party := range session.parties {
		if h.sessions[party.CharacterID] != nil {
			return false
		}
	}
	for _, party := range session.parties {
		h.sessions[party.CharacterID] = session
	}
	return true
}

func (h *directTradeHub) remove(session *directTradeSession) {
	if h == nil || session == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, party := range session.parties {
		if h.sessions[party.CharacterID] == session {
			delete(h.sessions, party.CharacterID)
		}
	}
}

func (h *directTradeHub) dropInvite(actor uint16) {
	if h != nil {
		h.mu.Lock()
		delete(h.invites, actor)
		h.mu.Unlock()
	}
}

func (h *directTradeHub) leave(peer *lanPeer) {
	if h == nil || peer == nil {
		return
	}
	h.mu.Lock()
	for actor, invite := range h.invites {
		if invite.target == peer || invite.from == peer {
			delete(h.invites, actor)
		}
	}
	session := h.sessions[peer.roleID]
	h.mu.Unlock()
	if session == nil {
		return
	}
	i := session.participant(peer.roleID)
	if i < 0 || session.peers[i] != peer || !session.cancel(peer.roleID) {
		return
	}
	h.remove(session)
	other := session.peers[1-i]
	if other != nil && other.send != nil {
		_ = other.send(0, protocol.NotiDirectTradeCancel, protocol.DirectTradeCancelNotice(peer.actorID, other.actorID, 1))
		other.queueTradeInventoryRefresh()
	}
}

// peekInviteByTarget is the non-consuming form used by the C11 dispatcher.
// C10/C11 share opcodes with ordinary party invitations, so a C11 must only
// be claimed as a trade answer when this role actually has a live invite.
// Every other C11 goes to partyAccept untouched.
func (h *directTradeHub) peekInviteByTarget(roleID int64) *directTradeInvite {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, invite := range h.invites {
		if invite.target.roleID == roleID && !time.Now().After(invite.expires) {
			return invite
		}
	}
	return nil
}

// takeInviteByTarget consumes the pending invitation from the responder's
// role, never from the u16 in C11 (实机该 u16 与组队应答共用同一发送器，
// 不能当邀请者身份用).
func (h *directTradeHub) takeInviteByTarget(roleID int64) *directTradeInvite {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for actor, invite := range h.invites {
		if invite.target.roleID != roleID {
			continue
		}
		delete(h.invites, actor)
		if time.Now().After(invite.expires) {
			return nil
		}
		return invite
	}
	return nil
}

// dispatchDirectTrade is placed before the ordinary party handlers because
// C10 and C11 share command numbers with party invitations and only the mode
// byte separates them.
func (client *gameConnection) dispatchDirectTrade(request *clientRequest) dispatchAction {
	if client.gatewayRuntime == nil || client.gatewayRuntime.directTrades == nil ||
		client.worldState == nil || client.worldState.peer == nil || client.worldState.role.ID == 0 ||
		request.frame.Type != 1 || !request.verified || !client.bootstrapped {
		return dispatchNext
	}
	switch request.frame.ID {
	case 19:
		move, err := protocol.DecodeItemMove(request.plaintext)
		if err == nil && protocol.IsDirectTradeMove(move) {
			return client.directTradeMove(move)
		}
	case protocol.CmdDirectTradeInvite:
		return client.directTradeInvite(request.plaintext)
	case protocol.CmdDirectTradeAnswer:
		return client.directTradeAnswer(request.plaintext)
	case protocol.CmdDirectTradeState:
		return client.directTradeState(request.plaintext)
	}
	return dispatchNext
}

func (client *gameConnection) directTradeInvite(payload []byte) dispatchAction {
	// C10 mode 0 is the ordinary party invitation and must stay untouched.
	if len(payload) < 3 || payload[2] != 1 {
		return dispatchNext
	}
	invite, err := protocol.DecodeDirectTradeInvite(payload)
	if err != nil {
		return client.directTradeRefuse(protocol.CmdDirectTradeInvite, err)
	}
	w := client.worldState
	target := client.hub.partyPeer(w.peer, invite.Actor, true)
	if target == nil || target.roleID == w.role.ID {
		return client.directTradeRefuse(protocol.CmdDirectTradeInvite, fmt.Errorf("交易目标不在当前场景"))
	}
	h := client.directTrades
	h.mu.Lock()
	h.invites[w.peer.actorID] = &directTradeInvite{
		from: w.peer, target: target, requestData: invite.RequestData, expires: time.Now().Add(60 * time.Second),
	}
	h.mu.Unlock()
	client.directTradeInviteNotices(w.peer, target, invite.RequestData)
	return client.directTradeAck(protocol.CmdDirectTradeInvite)
}

// directTradeInviteNotices sends the mode-1 N7 invitation to the INVITEE only.
// N7 mode 1 is the "someone invited you" UI: the native readers at 0x14530ff50
// and 0x145292ff0 both show the answer window and write the peer actor via
// 0x145afc710. Sending it to the inviter as well made the inviter pop its own
// answer window, which is wrong (实机 2026-12-03 00:44 用户明确反馈).
// The inviter's own trade state is handled by the C11 ACK + N17 path instead.
func (client *gameConnection) directTradeInviteNotices(from, target *lanPeer, requestData uint32) {
	if from == nil || target == nil {
		return
	}
	notice := protocol.DirectTradeInviteNotice(from.actorID, requestData, uint32(from.roleID), 0)
	if client.event != nil {
		client.event(map[string]any{
			"kind": "direct_trade_downlink", "packet": "N7_invite", "side": "invitee",
			"target_role": target.roleID, "target_actor": target.actorID,
			"actor": from.actorID, "request": requestData, "hex": fmt.Sprintf("%x", notice),
		})
	}
	if err := target.send(0, protocol.NotiDirectTradeInvite, notice); err != nil {
		client.event(map[string]any{"kind": "direct_trade_invite_notice_error", "error": err.Error()})
	}
}

func (client *gameConnection) directTradeAnswer(payload []byte) dispatchAction {
	// C11 mode0 is the ordinary party reply (DecodePartyPeerReply115 要求
	// p[2]==0, 7/8B)。同一段线上格式既属于组队也属于交易，只能靠 mode 加
	// 本角色是否真有交易邀请来分流，绝不能把 mode0 一律当交易拒绝。
	if len(payload) < 3 || (payload[2] != 1 && payload[2] != 0x0c) {
		return dispatchNext
	}
	w := client.worldState
	if client.directTrades.peekInviteByTarget(w.role.ID) == nil {
		return dispatchNext
	}
	actor, mode, responseData, err := protocol.DecodeDirectTradeAnswer(payload)
	if err != nil {
		return client.directTradeRefuse(protocol.CmdDirectTradeAnswer, err)
	}
	h := client.directTrades
	invite := h.takeInviteByTarget(w.role.ID)
	if invite == nil {
		return dispatchNext
	}
	if invite.target != w.peer || invite.from.actorID != actor || client.hub.partyPeer(w.peer, actor, true) != invite.from {
		return client.directTradeRefuse(protocol.CmdDirectTradeAnswer, fmt.Errorf("交易邀请者已离开当前区域或身份不匹配"))
	}
	// 实机接受帧 020001f3c4000000：mode=1、u32=0xc4f3（客户端回传数据，
	// 不是布尔值）。mode 0xc 才是 N7 拒绝分支写的值；u32 不参与判定。
	if mode == 0x0c {
		client.directTradeCancelNotices(invite.from, invite.target)
		return client.directTradeAnswerAck(actor, mode)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	first, err := w.store.AdminCharacter(ctx, invite.from.roleID)
	if err != nil {
		return client.directTradeRefuse(protocol.CmdDirectTradeAnswer, err)
	}
	second, err := w.store.AdminCharacter(ctx, invite.target.roleID)
	if err != nil {
		return client.directTradeRefuse(protocol.CmdDirectTradeAnswer, err)
	}
	session := &directTradeSession{
		key:   fmt.Sprintf("direct-trade:%d:%d:%d", time.Now().UnixNano(), first.ID, second.ID),
		peers: [2]*lanPeer{invite.from, invite.target},
		parties: [2]database.DirectTradeParty{
			{AccountID: first.AccountID, CharacterID: first.ID, ConfigVersion: first.ConfigVersion},
			{AccountID: second.AccountID, CharacterID: second.ID, ConfigVersion: second.ConfigVersion},
		},
	}
	if _, err := session.accept(second.ID); err != nil {
		return client.directTradeRefuse(protocol.CmdDirectTradeAnswer, err)
	}
	if !h.register(session) {
		return client.directTradeRefuse(protocol.CmdDirectTradeAnswer, fmt.Errorf("交易双方已有进行中的会话"))
	}
	// ACK11 and N8 initialize the trade windows. N17 state 1 is a
	// player lock and must only be sent after that player requests it.
	ackResult := client.directTradeAnswerAck(actor, mode)
	if ackResult == dispatchClose {
		h.remove(session)
		return ackResult
	}
	notice := protocol.DirectTradeAcceptedNotice(invite.target.actorID, responseData)
	if err := invite.from.send(0, protocol.NotiDirectTradeAccept, notice); err != nil {
		h.remove(session)
		client.event(map[string]any{"kind": "direct_trade_accept_notice_error", "error": err.Error()})
		client.directTradeCancelNotices(invite.from, invite.target)
		return dispatchHandled
	}
	return ackResult
}

func (client *gameConnection) directTradeState(payload []byte) dispatchAction {
	if len(payload) == 0 || payload[0] > 5 {
		return dispatchNext
	}
	state, err := protocol.DecodeDirectTradeState(payload)
	if err != nil {
		return dispatchNext
	}
	w := client.worldState
	session := client.directTrades.session(w.role.ID)
	if session == nil {
		// 没有会话时 C24 只是本地关窗/未触发交易，交回通用链，不再自行拒绝。
		return dispatchNext
	}
	peer := client.tradePeer(session, w.role.ID)
	session.wireMu.Lock()
	defer session.wireMu.Unlock()
	switch state {
	case 0, 5:
		if !session.setLocked(w.role.ID, state == 5) {
			return dispatchHandled
		}
		if state == 5 && peer != nil && session.bothLocked() {
			for _, recipient := range []*lanPeer{w.peer, peer} {
				// A non-nil empty body sends a header-only packet.
				// preparePackets skips nil bodies entirely.
				if err := recipient.send(0, protocol.NotiDirectTradeReveal, []byte{}); err != nil {
					client.event(map[string]any{"kind": "direct_trade_reveal_error", "error": err.Error()})
					return dispatchClose
				}
			}
		}
		// Keep the native state 5: state 1 advances to the confirmation dialog.
		client.sendTradeLockNotice(peer, w.peer.actorID, state)
		client.sendTradeLockNotice(w.peer, w.peer.actorID, state)
	case 1:
		if peer == nil || !session.bothLocked() {
			return dispatchHandled
		}
		client.sendTradeLockNotice(peer, w.peer.actorID, 1)
		client.sendTradeLockNotice(w.peer, w.peer.actorID, 1)
	case 2:
		if !session.cancel(w.role.ID) {
			return dispatchHandled
		}
		client.directTrades.remove(session)
		client.directTradeCancelNotices(w.peer, peer)
	case 3:
		if peer == nil {
			if session.cancel(w.role.ID) {
				client.directTrades.remove(session)
				client.directTradeCancelNotices(w.peer, nil)
			}
			return dispatchHandled
		}
		if !client.directTradeConfirm(session, state) {
			return dispatchHandled
		}
	}
	return client.directTradeAck(protocol.CmdDirectTradeState)
}

func (client *gameConnection) sendTradeLockNotice(recipient *lanPeer, actor uint16, state byte) {
	if recipient != nil {
		if err := recipient.send(0, protocol.NotiDirectTradeState, protocol.DirectTradeStateNotice(actor, state)); err != nil {
			client.event(map[string]any{"kind": "direct_trade_lock_notice_error", "error": err.Error()})
		}
	}
}

// directTradeConfirm settles both offers in one database transaction. Each
// side's confirmation hashes its own saved inventory; CommitDirectTrade
// re-checks both hashes against the locked rows before writing either state.
func (client *gameConnection) directTradeConfirm(session *directTradeSession, state byte) bool {
	w := client.worldState
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	self := session.participant(w.role.ID)
	if self < 0 {
		return false
	}
	role, err := w.store.AdminCharacter(ctx, w.role.ID)
	if err != nil {
		client.event(map[string]any{"kind": "direct_trade_character_state_error", "error": err.Error()})
		return false
	}
	if w.loot == nil {
		client.event(map[string]any{"kind": "direct_trade_catalog_unavailable"})
		return false
	}
	peer := client.tradePeer(session, w.role.ID)
	roles, applied, err := session.confirm(ctx, w.role.ID, session.currentRevision(), role.State, w.store,
		func(pair [2]json.RawMessage, offers [2]inventory.DirectTradeOffer) ([2]json.RawMessage, error) {
			return inventory.ExchangeDirectTrade(pair, offers, w.loot.Catalog, w.loot.BagRules, w.loot.Equipment)
		})
	if err != nil {
		client.event(map[string]any{"kind": "direct_trade_refused", "state": state, "error": err.Error()})
		if errors.Is(err, errDirectTradeSettlement) {
			client.directTrades.remove(session)
			client.directTradeCancelNotices(w.peer, peer)
		}
		return false
	}
	if !applied {
		return true
	}
	client.directTrades.remove(session)
	w.role.State = roles[self].State
	client.directTradeFinish(peer)
	return true
}

func (client *gameConnection) tradePeer(session *directTradeSession, character int64) *lanPeer {
	i := session.participant(character)
	self := client.worldState.peer
	if i < 0 || session.peers[i] != self || session.peers[1-i] == nil {
		return nil
	}
	other := session.peers[1-i]
	client.hub.mu.Lock()
	defer client.hub.mu.Unlock()
	_, selfOnline := client.hub.peers[self]
	_, otherOnline := client.hub.peers[other]
	if selfOnline && otherOnline && visible(self, other) {
		return other
	}
	return nil
}

func (client *gameConnection) directTradeFinish(peer *lanPeer) {
	// N18 entries map peer trade slots to receiving bag slots. Send zero
	// entries because both recipients receive a full authoritative snapshot.
	notice := protocol.DirectTradeFinishNotice()
	_ = client.output.send(0, protocol.NotiDirectTradeFinish, notice)
	if peer != nil {
		_ = peer.send(0, protocol.NotiDirectTradeFinish, notice)
	}
	if err := client.refreshTradeInventory(); err != nil {
		client.event(map[string]any{"kind": "direct_trade_refresh_error", "error": err.Error()})
	}
	peer.queueTradeInventoryRefresh()
}

func (client *gameConnection) refreshTradeInventory() error {
	w := client.worldState
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	role, err := w.store.AdminCharacter(ctx, w.role.ID)
	if err != nil {
		return err
	}
	w.role.State = role.State
	packet, err := mailBagPacket(role.State)
	if err != nil {
		return err
	}
	return client.sendPlan([]outboundPacket{packet}, client.logWorldResponseBody)
}

func selfActor(peer *lanPeer) uint16 {
	if peer == nil {
		return 0
	}
	return peer.actorID
}

func (client *gameConnection) directTradeCancelNotices(self, peer *lanPeer) {
	first, second := selfActor(self), uint16(0)
	if peer != nil {
		second = peer.actorID
	}
	notice := protocol.DirectTradeCancelNotice(first, second, 1)
	if self != nil {
		_ = self.send(0, protocol.NotiDirectTradeCancel, notice)
		self.queueTradeInventoryRefresh()
	}
	if peer != nil {
		_ = peer.send(0, protocol.NotiDirectTradeCancel, notice)
		peer.queueTradeInventoryRefresh()
	}
}

func (p *lanPeer) queueTradeInventoryRefresh() {
	if p != nil {
		select {
		case p.tradeInventoryChanged <- p:
		default:
		}
	}
}

func (client *gameConnection) directTradeAck(id uint16) dispatchAction {
	if err := client.output.send(1, id, []byte{1}); err != nil {
		client.event(map[string]any{"kind": "direct_trade_ack_error", "id": id, "error": err.Error()})
		return dispatchClose
	}
	return dispatchHandled
}

func (client *gameConnection) directTradeAnswerAck(actor uint16, mode byte) dispatchAction {
	body := protocol.DirectTradeAnswerAck(actor, mode)
	if err := client.output.send(1, protocol.CmdDirectTradeAnswer, body); err != nil {
		client.event(map[string]any{"kind": "direct_trade_ack_error", "id": protocol.CmdDirectTradeAnswer, "error": err.Error()})
		return dispatchClose
	}
	return dispatchHandled
}

func (client *gameConnection) directTradeRefuse(id uint16, err error) dispatchAction {
	client.event(map[string]any{"kind": "direct_trade_refused", "id": id, "error": err.Error()})
	if e := client.output.send(1, id, []byte{0}); e != nil {
		return dispatchClose
	}
	return dispatchHandled
}
