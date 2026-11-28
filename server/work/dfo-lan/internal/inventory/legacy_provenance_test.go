package inventory

import (
	"strings"
	"testing"

	"dfolan/internal/game/protocol"
)

func TestLegacyProvenanceKeepsOwnedWearAndShieldRules(t *testing.T) {
	t.Run("ordinary-wear", func(t *testing.T) {
		s, role := wearFixture(t)
		role.ConfigVersion = strings.Repeat("7", 64)
		request := protocol.ItemMoveRequest{SourceSlot: 9, SourceItem: 20002, DestinationList: 3, DestinationSlot: 19, Count: 1, Selection: 0xffffffff}
		updated, err := s.MoveOrdinary(role, request)
		if err != nil {
			t.Fatal(err)
		}
		bag, err := ReadBag(updated)
		if err != nil || len(bag.Worn) != 1 || bag.Worn[0].Template != 20002 || bag.Gold != 345 {
			t.Fatalf("legacy role wear damaged assets: bag=%+v err=%v", bag, err)
		}
		request.SourceItem = 24002
		if _, err := s.MoveOrdinary(role, request); err == nil {
			t.Fatal("provenance tolerance bypassed item ownership")
		}
		request.SourceItem, request.DestinationSlot = 20002, 20
		if _, err := s.MoveOrdinary(role, request); err == nil {
			t.Fatal("provenance tolerance bypassed the wearable slot")
		}
	})
	t.Run("knight-shield", func(t *testing.T) {
		s := knightDeckTestService(t)
		role := knightRole(t, s, [5]uint32{113370003, 113370008})
		role.ConfigVersion = "legacy-save-source"
		request := protocol.ItemMoveRequest{SourceList: 31, DestinationList: 31, SourceSlot: 1, DestinationSlot: 0, Selection: 0xffffffff}
		updated, err := s.MoveOrdinary(role, request)
		if err != nil {
			t.Fatal(err)
		}
		bag, err := ReadBag(updated)
		if err != nil || bag.KnightDeck()[0] != 113370008 {
			t.Fatalf("legacy role shield swap failed: bag=%+v err=%v", bag, err)
		}
		role.Profession = 0
		if _, err := s.MoveOrdinary(role, request); err == nil {
			t.Fatal("provenance tolerance bypassed the shield profession")
		}
	})
}
