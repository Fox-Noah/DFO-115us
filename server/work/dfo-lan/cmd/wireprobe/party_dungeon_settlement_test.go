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
