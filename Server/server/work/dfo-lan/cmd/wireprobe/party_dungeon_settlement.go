package main

import (
	"context"
	"fmt"
	"time"

	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
)

// preparePartyDungeonSettlement executes the leader's own, character-owned
// settlement first, then freezes the action for the members of that exact run.
// Each member still performs its own card/reward transaction when it consumes
// the event.
func (client *gameConnection) preparePartyDungeonSettlement(body []byte) (*dungeon.Session, []outboundPacket, *partyDungeonSettlement, error) {
	w := client.worldState
	old := w.currentPartyCombat()
	pending, plan, err := w.settlementExit(body)
	if err != nil {
		return nil, nil, nil, err
	}
	request, err := protocol.DecodeSettlementExit(body)
	if err != nil {
		return nil, nil, nil, err
	}
	if old == nil || request.State != 1 || (request.Option != 0 && request.Option != 1 && request.Option != 2 && request.Option != protocol.SettlementExitSeamless) {
		return pending, plan, nil, nil
	}
	group, _ := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || group.ID != old.selection.group.ID || len(group.Members) < 2 ||
		group.Leader != client.partyLease.Actor || old.selection.members[client.partyLease.Actor] != client.partyLease {
		return pending, plan, nil, nil
	}
	group, leases := client.partyHub.NetworkGroup(client.partyLease)
	selection, err := client.refreshedPartyDungeonSelection(old.selection, group, leases)
	if err != nil {
		return pending, plan, nil, nil
	}
	event := &partyDungeonSettlement{old: old, selection: selection, request: request}
	if pending != nil {
		next := &partyDungeonRun{
			selection: selection,
			request:   old.request,
			maze:      pending.Maze,
			seed:      w.lastDungeonEntrySeed,
			entities:  dungeon.NewSharedEntities(pending),
		}
		pending.SharedEntities = next.entities
		event.next = next
		plan, err = partyDungeonEntryPackets(client.hub, next, client.partyLease.Actor, plan, true)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	return pending, plan, event, nil
}

func (client *gameConnection) publishPartyDungeonSettlement(event *partyDungeonSettlement) error {
	if event == nil || event.old == nil || event.selection == nil {
		return nil
	}
	group, _ := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || group.ID != event.old.selection.group.ID || group.Leader != client.partyLease.Actor {
		return fmt.Errorf("party settlement authority changed before publication")
	}
	if event.selection.leader != client.partyLease || !client.partyMembershipCurrent(event.selection) {
		return fmt.Errorf("party settlement leader lease is no longer current")
	}
	return event.selection.publishExcept(client.partyLease.Actor, partyDungeonMessage{
		selection:  event.selection,
		settlement: event,
	})
}

// processPendingPartySettlement waits until this connection has committed its
// own result. It then reuses settlementExit so card claiming, fatigue, and the
// native entry/return packet sequences remain character-local.
func (client *gameConnection) processPendingPartySettlement() error {
	event := client.pendingPartySettlement
	w := client.worldState
	if event == nil || w == nil || w.activeDungeon == nil || event.old == nil ||
		w.partyCombatRun != event.old || w.activeDungeon.SharedEntities != event.old.entities {
		return nil
	}
	selection := event.selection
	if selection == nil {
		selection = event.old.selection
	}
	if !client.partyMembershipCurrent(selection) {
		client.pendingPartySettlement = nil
		return nil
	}
	for {
		cursor := w.partyCombatCursor
		if err := client.applyPartyDungeonCombat(); err != nil {
			return fmt.Errorf("finish queued party combat before settlement: %w", err)
		}
		if cursor == w.partyCombatCursor {
			break
		}
	}
	if w.cardsReady() != nil && event.request.Option != protocol.SettlementExitSeamless {
		return nil
	}
	if event.next != nil {
		w.partyEntry = event.next
	}
	body := []byte{event.request.State, event.request.Option, 1}
	pending, plan, err := w.settlementExit(body)
	w.partyEntry = nil
	if err != nil {
		return fmt.Errorf("apply shared settlement option %d: %w", event.request.Option, err)
	}
	if pending != nil && event.next != nil {
		pending.SharedEntities = event.next.entities
		plan, err = partyDungeonEntryPackets(client.hub, event.next, client.partyLease.Actor, plan, false)
		if err != nil {
			return err
		}
	}
	if err := client.sendPlan(plan, client.logWorldResponseBody); err != nil {
		return err
	}
	loyaltyCtx, loyaltyCancel := context.WithTimeout(context.Background(), 5*time.Second)
	loyaltyPackets, loyaltyErr := w.refreshCreatureLoyalty(loyaltyCtx, time.Now(), pending != nil)
	loyaltyCancel()
	if loyaltyErr != nil {
		client.event(map[string]any{"kind": "creature_loyalty_error", "character_id": client.selectedCharacterID, "error": loyaltyErr.Error()})
	} else if client.sendPlan(loyaltyPackets, nil) != nil {
		return fmt.Errorf("write party settlement loyalty refresh")
	}

	w.storyContinuation = nil
	if pending != nil && event.next != nil {
		w.activeDungeon = pending
		w.partyCombatRun = event.next
		w.partyCombatCursor, w.partyRoomRevision = 0, 0
		w.deathSent = map[uint16]bool{}
		w.drops = nil
		w.resetCards()
		w.completionSent, w.completionErr, w.resultSent = false, nil, false
		w.selectingDungeon = false
		w.approvedDungeonGate = 0
		client.partyDungeonSelection = nil
		w.leaveScene()
		client.event(map[string]any{"kind": "party_dungeon_retried", "party_id": selection.group.ID, "dungeon": pending.Definition.ID, "character_id": w.role.ID})
	} else {
		w.activeDungeon = nil
		w.partyCombatRun = nil
		w.partyCombatCursor, w.partyRoomRevision = 0, 0
		w.drops = nil
		w.deathSent = nil
		w.completionSent, w.completionErr, w.resultSent = false, nil, false
		w.resetCards()
		client.partyDungeonSelection = nil
		if w.selectingDungeon {
			client.partyDungeonSelection = selection
			w.enterArea()
		} else if err := w.announceSelf(client.event); err != nil {
			client.event(map[string]any{"kind": "area_presence_error", "character_id": w.role.ID, "error": err.Error()})
		}
		client.event(map[string]any{"kind": "party_dungeon_settled", "party_id": selection.group.ID, "option": event.request.Option, "character_id": w.role.ID})
	}
	client.pendingPartySettlement = nil
	if returnedToTown(plan) {
		w.deliverMaxLevelRewardAtTown()
		refresh, err := w.graduateOdysseyAtTown()
		if err != nil {
			return fmt.Errorf("party town settlement follow-up: %w", err)
		}
		if client.sendPlan(refresh, client.logCharacterResponse) != nil {
			return fmt.Errorf("write party town settlement refresh")
		}
		if len(refresh) > 0 {
			if err := w.announceSelf(client.event); err != nil {
				return err
			}
		}
	}
	return nil
}
