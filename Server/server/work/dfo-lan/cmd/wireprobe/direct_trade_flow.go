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
	client.directTradeInviteNotices(w.peer, target, invite.RequestData)
	return client.directTradeAck(protocol.CmdDirectTradeInvite)
}

// directTradeInviteNotices sends the mode-1 N7 invitation to BOTH clients.
// The native invite reader (0x14530ff50 / 0x145292ff0) is the only place that
// writes the peer actor into the client's trade state at [state+8] via
// 0x145afc710. The window-open check (0x145afc740) later looks up that actor
// before it can show the trade window, even when both N17 slots are 1.
// Sending the notice only to the invitee left the inviter's peer actor at
// 0xffff, which is why the acceptor saw a window and the inviter saw nothing.
func (client *gameConnection) directTradeInviteNotices(from, target *lanPeer, requestData uint32) {
	sides := []struct {
		name string
		self *lanPeer
		peer *lanPeer
	}{
		{"invitee", target, from},
		{"inviter", from, target},
	}
	for _, side := range sides {
		if side.self == nil || side.peer == nil {
			continue
		}
		notice := protocol.DirectTradeInviteNotice(side.peer.actorID, requestData, uint32(side.peer.roleID), 0)
		if err := side.self.send(0, protocol.NotiDirectTradeInvite, notice); err != nil {
			client.event(map[string]any{"kind": "direct_trade_invite_notice_error", "side": side.name, "error": err.Error()})
		}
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
		// 双向 N7 让邀请方也拿到对端 actor，但它同时弹出自己的应答窗并
		// 回一包 mode-1 C11（实机 0100017023010000）。会话已注册说明它是
		// 刚发出邀请的人：必须回原生 C11 ACK，否则客户端一直停在等 ACK
		// 的状态，N17 两个槽写满也不会打开交易窗。
		// 绝不能让这包落到组队链被拒绝（party_request_refused）。
		if session := client.directTrades.session(w.role.ID); session != nil {
			actor, mode, _, ackErr := protocol.DecodeDirectTradeAnswer(payload)
			if ackErr == nil {
				ackResult := client.directTradeAnswerAck(actor, mode)
				// 邀请方第一次收到 N17 早于它自己的 C11/ACK，客户端在等待
				// ACK 时可能没有消费。ACK 之后补一次广播，让两侧重新判定开窗。
				client.directTradeStateNotices(w.peer, client.tradePeer(session, w.role.ID), 1)
				return ackResult
			}
		}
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
	// N17 的 u16 是**状态变化方**的 actor：客户端拿它和自己的 actor 比较，
	// 相等写本地状态槽（[state+0xc]），不等写对方状态槽（[state+0x10]）。
	// 只有两个槽都为 1 才会真正打开交易窗。邀请者在本地没有"我点了同意"
	// 这一步，必须收到 actor=自己的 N17；被邀请者点同意时已置本地 1，
	// 再收 actor=邀请者的 N17 才补齐对方 1。
	// C11 ACK 必须先于 N17：客户端状态机在等 ACK 时会忽略先到的通知。
	ackResult := client.directTradeAnswerAck(actor, mode)
	client.directTradeStateNotices(invite.from, invite.target, 1)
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
	switch state {
	case 0:
		session.unconfirm(w.role.ID)
		client.directTradeStateNotices(w.peer, peer, 0)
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

// directTradeStateNotices broadcasts a state change to both sides. The native
// N17 reader (0x1452e8690) compares the packet actor with the recipient's own
// actor: equal writes the LOCAL slot ([state+0xc]), different writes the REMOTE
// slot ([state+0x10]). The window only opens when both slots are 1
// (0x145afc740). The invited side gets local=1 from clicking accept, but the
// inviting side has no local click — it needs its own actor echoed back.
// Sending only one actor (the old behaviour) left the inviter with just the
// remote slot and therefore no window. Emit one packet per actor so every
// recipient ends up with both slots set, regardless of prior local clicks.
func (client *gameConnection) directTradeStateNotices(origin, other *lanPeer, state byte) {
	actors := make([]uint16, 0, 2)
	if origin != nil {
		actors = append(actors, origin.actorID)
	}
	if other != nil && (origin == nil || other.actorID != origin.actorID) {
		actors = append(actors, other.actorID)
	}
	sides := []struct {
		name string
		peer *lanPeer
	}{{"origin", origin}, {"other", other}}
	for _, side := range sides {
		if side.peer == nil {
			continue
		}
		for _, actor := range actors {
			if err := side.peer.send(0, protocol.NotiDirectTradeState, protocol.DirectTradeStateNotice(actor, state)); err != nil {
				client.event(map[string]any{"kind": "direct_trade_state_notice_error", "side": side.name, "error": err.Error()})
			}
		}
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
