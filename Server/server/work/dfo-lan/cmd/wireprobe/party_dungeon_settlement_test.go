package main

import (
	"testing"

	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
)

func TestPartyDungeonSettlementFanoutUsesUpdatedLeaderLease(t *testing.T) {
	leaderInbox := make(chan partyDungeonMessage, 1)
	memberInbox := make(chan partyDungeonMessage, 1)
	selection := &partyDungeonSelection{
		group:  party.Party{ID: 7, Leader: 102, Seats: [4]uint16{101, 102}},
		leader: party.Lease{Actor: 102},
		peers: map[uint16]partyDungeonPeer{
			101: {inbox: leaderInbox},
			102: {inbox: memberInbox},
		},
	}
	event := &partyDungeonSettlement{selection: selection, request: protocol.SettlementExit{State: 1, Option: 2}}
	if err := selection.publishExcept(selection.leader.Actor, partyDungeonMessage{selection: selection, settlement: event}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-leaderInbox:
	default:
		t.Fatal("settlement was not delivered to the original leader after handoff")
	}
	select {
	case <-memberInbox:
		t.Fatal("settlement was echoed to its sender")
	default:
	}
}

func TestPartyDungeonEntryRegistersActorsBeforeHostEvent(t *testing.T) {
	const host, guest = 101, 102
	basic, err := protocol.UserInfoBasicProbe(protocol.EntryBasicProbe{
		ActorServerID: host, Character: protocol.CharacterRow{Name: "Host", Level: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	selection := &partyDungeonSelection{
		group: party.Party{Leader: host, Seats: [4]uint16{guest, 0, host}},
		peers: map[uint16]partyDungeonPeer{host: {peer: &lanPeer{actorID: host, info: basic}}},
	}
	client := &gameConnection{gatewayRuntime: &gatewayRuntime{hub: &lanHub{}}, partyLease: party.Lease{Actor: guest}}
	input := []outboundPacket{
		{"select_ack", 1, 16, []byte{1}},
		{"default_host", 0, protocol.NotiUdpHost, protocol.PartyUdpHost115(0)},
		{"dungeon_info", 0, 28, nil},
	}
	plan, err := client.partyDungeonEntryPackets(&partyDungeonRun{selection: selection}, input, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 5 || plan[0].Name != "party_dungeon_peer_basic" ||
		plan[1].ID != protocol.NotiUdpHost || plan[1].Payload[0] != 2 ||
		plan[2].ID != 3 || plan[3].ID != 3 || plan[4].ID != 28 {
		t.Fatalf("follower entry order: %+v", plan)
	}
	selection.peers[host].peer.info = nil
	if _, err := client.partyDungeonEntryPackets(&partyDungeonRun{selection: selection}, input, false); err == nil {
		t.Fatal("missing actor profile was accepted")
	}
}
