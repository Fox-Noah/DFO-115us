package main

import (
	"context"
	"encoding/json"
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

func (h *directTradeHub) register(session *directTradeSession) {
	if h == nil || session == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, party := range session.parties {
		h.sessions[party.CharacterID] = session
	}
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
	if err := target.send(0, protocol.NotiDirectTradeInvite,
		protocol.DirectTradeInviteNotice(w.peer.actorID, invite.RequestData, uint32(w.role.ID), 0)); err != nil {
		client.event(map[string]any{"kind": "direct_trade_invite_notice_error", "error": err.Error()})
		return dispatchClose
	}
	return client.directTradeAck(protocol.CmdDirectTradeInvite)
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
	actor, mode, _, err := protocol.DecodeDirectTradeAnswer(payload)
	if err != nil {
		return client.directTradeRefuse(protocol.CmdDirectTradeAnswer, err)
	}
	h := client.directTrades
	invite := h.takeInviteByTarget(w.role.ID)
	if invite == nil {
		return dispatchNext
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
		key: fmt.Sprintf("direct-trade:%d:%d:%d", time.Now().UnixNano(), first.ID, second.ID),
		parties: [2]database.DirectTradeParty{
			{AccountID: first.AccountID, CharacterID: first.ID, ConfigVersion: first.ConfigVersion},
			{AccountID: second.AccountID, CharacterID: second.ID, ConfigVersion: second.ConfigVersion},
		},
	}
	if _, err := session.accept(second.ID); err != nil {
		return client.directTradeRefuse(protocol.CmdDirectTradeAnswer, err)
	}
	h.register(session)
	client.directTradeStateNotices(invite.from, invite.target, 1)
	return client.directTradeAnswerAck(actor, mode)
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
	switch state {
	case 0:
		session.unconfirm(w.role.ID)
	case 2, 5:
		session.cancel(w.role.ID)
		client.directTrades.remove(session)
		client.directTradeCancelNotices(w.peer, peer)
	case 1, 3:
		if !client.directTradeConfirm(session, state) {
			return dispatchHandled
		}
	}
	return client.directTradeAck(protocol.CmdDirectTradeState)
}

// directTradeConfirm settles both offers in one database transaction. Each
// side's confirmation hashes its own saved inventory; CommitDirectTrade
// re-checks both hashes against the locked rows before writing either state.
func (client *gameConnection) directTradeConfirm(session *directTradeSession, state byte) bool {
	w := client.worldState
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var states [2]json.RawMessage
	for i, party := range session.parties {
		role := w.role
		if i == 1 {
			loaded, err := w.store.AdminCharacter(ctx, party.CharacterID)
			if err != nil {
				client.event(map[string]any{"kind": "direct_trade_peer_state_error", "error": err.Error()})
				return false
			}
			role = loaded
		}
		states[i] = role.State
	}
	if w.loot == nil {
		client.event(map[string]any{"kind": "direct_trade_catalog_unavailable"})
		return false
	}
	peer := client.tradePeer(session, w.role.ID)
	self := 0
	if session.parties[1].CharacterID == w.role.ID {
		self = 1
	}
	roles, applied, err := session.confirm(ctx, w.role.ID, session.currentRevision(), states[self], w.store,
		func(pair [2]json.RawMessage, offers [2]inventory.DirectTradeOffer) ([2]json.RawMessage, error) {
			return inventory.ExchangeDirectTrade(pair, offers, w.loot.Catalog, w.loot.BagRules, w.loot.Equipment)
		})
	if err != nil {
		client.event(map[string]any{"kind": "direct_trade_refused", "state": state, "error": err.Error()})
		return false
	}
	if !applied {
		client.directTradeStateNotices(w.peer, peer, 1)
		return true
	}
	client.directTrades.remove(session)
	client.directTradeFinish(peer, roles[self].State)
	return true
}

func (client *gameConnection) tradePeer(session *directTradeSession, character int64) *lanPeer {
	other := session.parties[0].CharacterID
	if other == character {
		other = session.parties[1].CharacterID
	}
	if other == client.worldState.peer.roleID {
		return client.worldState.peer
	}
	client.hub.mu.Lock()
	defer client.hub.mu.Unlock()
	for peer := range client.hub.peers {
		if peer.roleID == other && peer.channel == client.channel {
			return peer
		}
	}
	return nil
}

func (client *gameConnection) directTradeFinish(peer *lanPeer, localState json.RawMessage) {
	first, second := client.worldState.peer.actorID, uint16(0)
	if peer != nil {
		second = peer.actorID
	}
	notice := protocol.DirectTradeFinishNotice(first, second)
	_ = client.output.send(0, protocol.NotiDirectTradeFinish, notice)
	if peer != nil {
		_ = peer.send(0, protocol.NotiDirectTradeFinish, notice)
	}
	packet, err := mailBagPacket(localState)
	if err == nil {
		client.sendPlan([]outboundPacket{packet}, client.logWorldResponseBody)
	}
	if peer != nil {
		role, err := client.worldState.store.AdminCharacter(context.Background(), peer.roleID)
		if err == nil {
			packet, err = mailBagPacket(role.State)
			if err == nil {
				prepared, err := preparePackets(client.keys, []outboundPacket{packet})
				if err == nil {
					_ = client.output.writePrepared(prepared, func(preparedPacket) {})
				}
			}
		}
	}
}

func (client *gameConnection) directTradeStateNotices(self, peer *lanPeer, state byte) {
	if self != nil {
		_ = self.send(0, protocol.NotiDirectTradeState, protocol.DirectTradeStateNotice(selfActor(peer), state))
	}
	if peer != nil {
		_ = peer.send(0, protocol.NotiDirectTradeState, protocol.DirectTradeStateNotice(selfActor(self), state))
	}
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
	}
	if peer != nil {
		_ = peer.send(0, protocol.NotiDirectTradeCancel, notice)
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
