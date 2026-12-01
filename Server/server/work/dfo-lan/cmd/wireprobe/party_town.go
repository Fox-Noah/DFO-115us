package main

import (
	"context"
	"fmt"
	"time"

	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
)

const notiTownPartyInfo = 9

func (h *lanHub) partyPeer(self *lanPeer, actor uint16, sameArea bool) *lanPeer {
	h.mu.Lock()
	defer h.mu.Unlock()
	for peer := range h.peers {
		if peer.actorID == actor && peer.channel == self.channel && (!sameArea || visible(self, peer)) {
			return peer
		}
	}
	return nil
}

func (client *gameConnection) sendPartyRoster(group *party.Party) error {
	body, err := protocol.PartyRosterSeats115(group.ID, client.partyLease.Context, group.Seats, group.Leader, byte(group.Capacity()))
	if err != nil {
		return err
	}
	w := client.worldState
	if w.fatigue != nil && w.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var fatigue [][2]uint16
		now := time.Now()
		for _, actor := range group.Seats {
			if actor == 0 {
				continue
			}
			pair := [2]uint16{0, w.fatigue.Rules.DailyLimit}
			if peer := client.hub.partyPeer(w.peer, actor, false); peer != nil {
				role, err := w.store.AdminCharacter(ctx, peer.roleID)
				if err == nil {
					state, err := w.fatigue.State(ctx, role.AccountID, role.ID, now)
					if err == nil {
						pair = [2]uint16{state.Used, state.Limit}
					}
				}
			}
			fatigue = append(fatigue, pair)
		}
		body, err = protocol.OrdinaryPartyFatigue115(body, fatigue)
		if err != nil {
			return err
		}
	}
	vitals, err := protocol.PartyTownVitals115(group.Seats[:])
	if err != nil {
		return err
	}
	for _, member := range group.Members {
		if peer := client.hub.partyPeer(client.worldState.peer, member.WireID, false); peer != nil {
			if lease, ok := client.partyHub.LeaseOf(client.partyLease.Context, member.WireID); ok {
				endpoints, endpointErr := client.partyUDP.Plan(lease)
				if endpointErr == nil && len(endpoints) > 0 {
					if err := peer.send(0, 11, endpoints); err != nil {
						client.event(map[string]any{"kind": "party_endpoint_write_error", "actor": member.WireID, "error": err.Error()})
						continue
					}
				}
			}
			if err := peer.send(0, notiTownPartyInfo, body); err != nil {
				client.event(map[string]any{"kind": "party_roster_write_error", "actor": member.WireID, "error": err.Error()})
				continue
			}
			client.hub.mu.Lock()
			inTown := peer.placed && !peer.private
			client.hub.mu.Unlock()
			if inTown && len(group.Members) > 1 {
				if err := peer.send(0, 153, vitals); err != nil {
					client.event(map[string]any{"kind": "party_town_vitals_write_error", "actor": member.WireID, "error": err.Error()})
				}
			}
		}
	}
	return nil
}

func (client *gameConnection) dispatchPartyTown(request *clientRequest) dispatchAction {
	w := client.worldState
	if client.partyLease.Generation == 0 || !client.bootstrapped || request.frame.Type != 1 ||
		!request.verified || w == nil || w.peer == nil || w.activeDungeon != nil || w.selectingDungeon || w.inTutorial || w.channelWorldIsolated {
		return dispatchNext
	}
	if _, raid := protocol.RaidKindForChannel(w.channelType); raid {
		return dispatchNext
	}
	if _, conquest := protocol.ConquestPartyModeForChannel115(w.channelType); conquest {
		return dispatchNext
	}
	switch w.channelType {
	case 50, 73, 81, 82, 96, 99, 101, 119:
		return dispatchNext
	}

	p := request.plaintext
	var err error
	switch request.frame.ID {
	case 10:
		err = client.partyInviteOrMenu(p, time.Now())
	case 11:
		err = client.partyAccept(p, time.Now())
	case 13:
		if len(p) != 8 || protocol.DecodeOrdinaryPartyLeave115(p) != nil {
			return dispatchNext
		}
		err = client.leaveTownParty()
	case 14, 121:
		err = client.changeTownPartyMember(request.frame.ID, p)
	default:
		return dispatchNext
	}
	if err == nil {
		return dispatchHandled
	}
	client.event(map[string]any{"kind": "party_request_refused", "id": request.frame.ID, "error": err.Error()})
	if err := client.output.send(1, request.frame.ID, protocol.PartyPeerRefusal115()); err != nil {
		return dispatchClose
	}
	return dispatchHandled
}

func (client *gameConnection) changeTownPartyMember(opcode uint16, body []byte) error {
	decode := protocol.DecodeOrdinaryPartyKick115
	if opcode == 121 {
		decode = protocol.DecodeOrdinaryPartyChangeHost115
	}
	seat, err := decode(body)
	if err != nil {
		return err
	}
	group, ok := client.partyHub.Of(client.partyLease)
	if !ok || int(seat) >= len(group.Seats) {
		return fmt.Errorf("invalid party seat")
	}
	actor := group.Seats[seat]
	if actor == 0 || actor == client.partyLease.Actor {
		return fmt.Errorf("invalid party member")
	}
	var updated *party.Party
	if opcode == 14 {
		gone, err := protocol.OrdinaryPartyGone115(group.ID, client.partyLease.Context)
		if err != nil {
			return err
		}
		updated, err = client.partyHub.Kick(client.partyLease, actor)
		if err != nil {
			return err
		}
		if peer := client.hub.partyPeer(client.worldState.peer, actor, false); peer != nil {
			if err := peer.send(0, notiTownPartyInfo, gone); err != nil {
				client.event(map[string]any{"kind": "party_kick_delivery_error", "actor": actor, "error": err.Error()})
			}
		}
	} else {
		updated, err = client.partyHub.TransferLeader(client.partyLease, actor)
		if err != nil {
			return err
		}
	}
	if updated != nil {
		if err := client.sendPartyRoster(updated); err != nil {
			client.event(map[string]any{"kind": "party_roster_delivery_error", "error": err.Error()})
		}
	}
	return client.output.send(1, opcode, []byte{1})
}

func (client *gameConnection) visiblePartyTarget(actor uint16) (*lanPeer, party.Lease, error) {
	peer := client.hub.partyPeer(client.worldState.peer, actor, true)
	lease, ok := client.partyHub.LeaseOf(client.partyLease.Context, actor)
	if peer == nil || !ok {
		return nil, party.Lease{}, fmt.Errorf("party target is outside the current public area")
	}
	return peer, lease, nil
}

// partyNoticeFatigue 是 NOTI7 type0 档案里「疲劳值: %d」要画的剩余疲劳
// （上限−已用，与 N9 名册、NOTI36 同一本账）。客户端读者 0x14530F540 把
// NOTI7 [14:16] 直接写进角色 +0x24，弹窗 0x1469AF040 再显示它。
// 读账失败只丢这一格显示，不阻断邀请。
func (client *gameConnection) partyNoticeFatigue(now time.Time) uint16 {
	w := client.worldState
	if w == nil || w.fatigue == nil || w.fatigue.Store == nil || w.role.ID == 0 {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fp, err := w.fatigue.State(ctx, w.role.AccountID, w.role.ID, now)
	if err != nil || fp.Used >= fp.Limit {
		return 0
	}
	return fp.Limit - fp.Used
}

func (client *gameConnection) partyInviteOrMenu(p []byte, now time.Time) error {
	if len(p) >= 3 && p[2] == 15 {
		request, err := protocol.DecodePeerMenuRequest115(p)
		if err != nil {
			return err
		}
		_, target, err := client.visiblePartyTarget(request.Actor)
		if err != nil {
			return err
		}
		id := uint16(65535)
		if group, _ := client.partyHub.NetworkGroup(target); group != nil {
			id = group.ID
		}
		body, err := protocol.PeerMenuNoticeForRequest115(request, id, client.partyLease.Actor)
		if err != nil {
			return err
		}
		return client.output.send(0, 7, body)
	}

	request, err := protocol.DecodeOrdinaryPartyInvite115(p)
	if err != nil {
		return err
	}
	peer, target, err := client.visiblePartyTarget(request.Actor)
	if err != nil {
		return err
	}
	basic := client.hub.basicInfo(client.worldState.peer)
	body, err := protocol.PartyInviteNotice115(client.partyLease.Actor, client.partyLease.Context, basic, client.partyNoticeFatigue(now))
	if err != nil {
		return err
	}
	if group, _ := client.partyHub.NetworkGroup(target); group != nil {
		peer, target, err = client.visiblePartyTarget(group.Leader)
		if err != nil {
			return err
		}
		_, err = client.partyHub.RequestJoin(client.partyLease, target, now)
	} else {
		_, err = client.partyHub.Invite(client.partyLease, target, now)
	}
	if err != nil {
		return err
	}
	if err = peer.send(0, 2, basic); err != nil {
		return err
	}
	if err = peer.send(0, 7, body); err != nil {
		return err
	}
	return client.output.send(1, 10, protocol.PartyInviteAck115())
}

func (client *gameConnection) partyAccept(p []byte, now time.Time) error {
	reply, err := protocol.DecodePartyPeerReply115(p)
	if err != nil {
		return err
	}
	peer, _, err := client.visiblePartyTarget(reply.Inviter)
	if err != nil {
		return err
	}
	ack, err := protocol.PartyPeerReplyAck115(reply.Inviter)
	if err != nil {
		return err
	}
	notice, err := protocol.PartyAcceptedNotice115(client.partyLease.Actor)
	if err != nil {
		return err
	}
	group, err := client.partyHub.RespondFrom(client.partyLease, reply.Inviter, true, now)
	if err != nil {
		return err
	}
	if err = client.output.send(1, 11, ack); err != nil {
		return err
	}
	if err = peer.send(0, 2, client.hub.basicInfo(client.worldState.peer)); err != nil {
		return err
	}
	if err = peer.send(0, 8, notice); err != nil {
		return err
	}
	if group != nil {
		return client.sendPartyRoster(group)
	}
	return nil
}

func (client *gameConnection) leaveTownParty() error {
	group, ok := client.partyHub.Of(client.partyLease)
	if !ok {
		return nil
	}
	body, err := protocol.OrdinaryPartyGone115(group.ID, client.partyLease.Context)
	if err != nil {
		return err
	}
	_, remaining, err := client.partyHub.LeaveGroupSnapshot(client.partyLease, group.ID)
	if err != nil {
		return err
	}
	client.partyUDP.Detach(client.partyLease)
	if remaining != nil {
		if err := client.sendPartyRoster(remaining); err != nil {
			return err
		}
	}
	return client.output.send(0, notiTownPartyInfo, body)
}
