package main

import (
	"context"
	"dfolan/internal/character"
	"dfolan/internal/game/protocol"
	"dfolan/internal/workflow"
	"encoding/json"
	"fmt"
	"time"
)

// useAirshipItem implements the explicitly source-backed ordinary quest
// policy. It emits the proven world notifications, never a guessed CMD507 ACK.
func (w *worldSession) useAirshipItem(p []byte, send func(byte, uint16, []byte) error, event func(map[string]any)) error {
	received := time.Now()
	if w == nil || w.quests == nil || w.service == nil || w.role.ID == 0 || w.activeDungeon != nil || w.selectingDungeon {
		return fmt.Errorf("airship item requires an owned town session")
	}
	r, err := protocol.DecodeAirshipAction(p)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := (&workflow.QuestService{Store: w.store, Quest: w.quests}).UseAirshipItem(ctx, w.role, r, w.state, received, w.service)
	if err != nil {
		return err
	}
	result.Character.WireID = w.role.WireID
	w.role, w.state = result.Character, result.World
	var state character.State
	if err = json.Unmarshal(w.role.State, &state); err != nil {
		return err
	}
	w.level = state.Level
	userArea, err := w.userAreaPayload()
	if err != nil {
		return err
	}
	if err = send(0, 23, userArea); err != nil {
		return err
	}
	w.enterArea()
	if err = w.introducePeers(send); err != nil {
		return err
	}
	area, err := w.areaPayload()
	if err != nil {
		return err
	}
	if err = send(0, 24, area); err != nil {
		return err
	}
	if err = w.announceSelf(event); err != nil {
		return err
	}
	active, err := w.quests.Active(ctx, w.role)
	if err != nil {
		return err
	}
	triggers, err := protocol.QuestTriggers(active)
	if err != nil {
		return err
	}
	if err = send(0, 291, triggers); err != nil {
		return err
	}
	available, err := w.availableQuestPayload(ctx)
	if err != nil {
		return err
	}
	if err = send(0, 21, available); err != nil {
		return err
	}
	event(map[string]any{"kind": "ordinary_airship_item_use_committed", "character_id": w.role.ID, "quest": 12122, "template": 10312154, "action": 206, "applied": result.Applied, "position": w.state.Position, "revision": w.state.Revision, "policy": "source-backed server design", "client_acceptance": "pending"})
	return nil
}
