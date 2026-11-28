package main

import (
	"context"
	"crypto/sha256"
	"dfolan/internal/adventurecollection"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/quest"
	"encoding/json"
	"fmt"
)

// The account owns the registered set; the character owns the selected bag
// slot and its accepted objectives. CommitAdventureTx keeps their mutation
// together with the request receipt, using the same SQLite account owner.
func (w *worldSession) registerAdventureCollection(ctx context.Context, p, raw []byte, prefix string) ([]outboundPacket, error) {
	r, err := protocol.DecodeAdventureCollection(p)
	if err != nil {
		return nil, err
	}
	if w.characters == nil || w.store == nil || w.quests == nil || w.quests.Collection == nil || w.role.ID == 0 || w.role.AccountID != w.account {
		return nil, fmt.Errorf("adventure collection requires an owned character and native source catalog")
	}
	if r.Category != 1 {
		return nil, fmt.Errorf("monster-card registration has no consumer")
	}
	c := w.quests.Collection
	accountGuideOpen := false
	if quest.IsAdventureGuideQuest(c.OpenQuest) {
		accountGuideOpen, err = w.quests.AdventureGuideCompleted(ctx, w.role)
		if err != nil {
			return nil, err
		}
	}
	var objectives []database.AdventureCollectionObjective
	objectiveQuests := map[uint16]bool{}
	for id, d := range w.quests.Catalog.Quests {
		if template, ok := quest.AdventureCollectionObjective(d); ok && id > 0 && id < 65535 {
			if registered, allowed := c.RegisteredID(template); allowed {
				objectives = append(objectives, database.AdventureCollectionObjective{Quest: uint16(id), Item: registered})
				objectiveQuests[uint16(id)] = true
			}
		}
	}
	key := fmt.Sprintf("adventure-collection:%s:%x", prefix, sha256.Sum256(raw))
	saved, profile, receipt, err := w.store.CommitAdventureTx(ctx, w.account, w.role.ID, key,
		func(tx *database.Tx, role database.Character, profile *database.AccountAdventure) (json.RawMessage, json.RawMessage, error) {
			if !accountGuideOpen {
				opened, e := tx.AdventureCollectionQuestOpen(ctx, c.OpenQuest, c.OpenQuestState)
				if e != nil {
					return nil, nil, e
				}
				if !opened {
					return nil, nil, fmt.Errorf("collection opening quest requirement is not met")
				}
			}
			state, template, applied, e := adventurecollection.RegisterEquipment(role.State, c, uint16(r.Slot), profile.Data.CollectionEquipment)
			if e != nil {
				return nil, nil, e
			}
			if profile.Data.CollectionEquipment == nil {
				profile.Data.CollectionEquipment = map[uint32]bool{}
			}
			profile.Data.CollectionEquipment[template] = true
			if e = tx.CompleteAdventureCollectionObjectives(ctx, profile.Data.CollectionEquipment, objectives, quest.RegisterAdventureEquipment); e != nil {
				return nil, nil, e
			}
			receipt, e := json.Marshal(struct {
				Applied bool `json:"applied"`
			}{applied})
			return state, receipt, e
		})
	if err != nil {
		return nil, err
	}
	saved.WireID = w.role.WireID
	w.role = saved
	var outcome struct {
		Applied bool `json:"applied"`
	}
	if err = json.Unmarshal(receipt, &outcome); err != nil {
		return nil, err
	}
	packets := []outboundPacket{{"adventure_equipment_collection_updated", 0, 2425, protocol.AdventureCollectionGuide(profile.Data.CollectionEquipment)}}
	if outcome.Applied && c.DeleteMaterial {
		bag, err := inventory.ReadBag(saved.State)
		if err != nil {
			return nil, err
		}
		items, err := protocol.InventoryRestore(bag.Rows(), bag.Expansion)
		if err != nil {
			return nil, err
		}
		packets = append(packets, outboundPacket{"adventure_collection_inventory_consumed", 0, 13, items})
	}
	active, err := w.quests.Active(ctx, saved)
	if err != nil {
		return nil, err
	}
	// Update the real registration objectives individually. Rebuilding all
	// quests with NOTI291 can start unrelated pathfinding during this dialog.
	for _, q := range active {
		if !objectiveQuests[q.ID] {
			continue
		}
		progress, err := protocol.QuestTriggerUpdated(q)
		if err != nil {
			return nil, err
		}
		packets = append(packets, outboundPacket{"adventure_collection_quest_progress", 1, 33, progress})
	}
	return append(packets, outboundPacket{"adventure_collection_registration_reply", 1, 2139, protocol.AdventureCollectionResponse(true)}), nil
}
