package main

import (
	"context"
	"crypto/sha256"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

func (w *worldSession) renameCreature(ctx context.Context, store characterEventStore, body, raw []byte) ([]outboundPacket, error) {
	if w.role.ID == 0 || w.role.WireID == 0 {
		return nil, fmt.Errorf("creature rename requires an active character")
	}
	slot, name, err := protocol.DecodeCreatureRename(body)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("creature-rename:%d:%x", w.role.ID, sha256.Sum256(raw))
	saved, _, err := store.CommitCharacterEvent(ctx, w.role.AccountID, w.role.ID, w.role.ConfigVersion, key, "creature-rename-v1",
		func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			bag, err := inventory.ReadBag(current.State)
			if err != nil {
				return nil, nil, err
			}
			if err := bag.RenameEquippedCreature(slot, name); err != nil {
				return nil, nil, err
			}
			state, err := inventory.SaveBag(current.State, bag)
			return state, json.RawMessage(`{}`), err
		})
	if err != nil {
		return nil, err
	}
	bag, err := inventory.ReadBag(saved.State)
	if err != nil {
		return nil, err
	}
	petItems, err := inventory.PetContainerBody(bag, true)
	if err != nil {
		return nil, err
	}
	names, err := inventory.CreatureListPayload(saved.State)
	if err != nil {
		return nil, err
	}
	saved.WireID = w.role.WireID
	w.role = saved
	return []outboundPacket{
		{"creature_rename_ack", 1, protocol.CreatureRenameCommand, []byte{1, 7}},
		{"creature_rename_inventory", 0, 13, petItems},
		{"creature_renamed", 0, protocol.CreatureRenameNotification, protocol.CreatureRenameNotice(saved.WireID, inventory.EquippedCreatureDisplayName(bag))},
		{"creature_names_updated", 0, 105, names},
	}, nil
}
