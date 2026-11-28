package main

import (
	"context"
	"dfolan/internal/character"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"
)

// Hidden-step settlement publishes saved inventories and the completed-child
// bitmap; the native subtype-2 selector reads that bitmap to choose the next
// source child. No unsolicited terminal CMD34 ACK touches a live quest object.
func (w *worldSession) sequenceRewardRefresh(ctx context.Context) ([]outboundPacket, error) {
	results, err := (&workflow.QuestService{Store: w.store, Quest: w.quests}).AdvanceSequences(ctx, w.role)
	if err != nil || len(results) == 0 {
		return nil, err
	}
	role := results[len(results)-1].Role
	role.WireID = w.role.WireID
	role, materials, err := sweepAccountMaterials(ctx, w.store, role)
	if err != nil {
		return nil, err
	}
	materialBody, err := accountMaterialSnapshot(materials)
	if err != nil {
		return nil, err
	}
	bag, err := inventory.ReadBag(role.State)
	if err != nil {
		return nil, err
	}
	bagBody, err := protocol.InventoryRestore(bag.Rows(), bag.Expansion)
	if err != nil {
		return nil, err
	}
	experience, err := character.ExperiencePayload(role)
	if err != nil {
		return nil, err
	}
	plan := []outboundPacket{
		{"sequence_account_materials_committed", 0, 13, materialBody},
		{"sequence_inventory_committed", 0, 13, bagBody},
		{"sequence_experience_committed", 0, 37, experience},
	}
	var actorChanged, skillsChanged bool
	for _, result := range results {
		actorChanged = actorChanged || result.Receipt.UnlockedEquipment != 0 || result.Receipt.Awakening != 0
		skillsChanged = skillsChanged || result.Receipt.Awakening != 0
	}
	if actorChanged {
		refresh, err := w.unlockRefresh(role)
		if err != nil {
			return nil, err
		}
		plan = append(plan, refresh...)
	}
	if skillsChanged && w.characters != nil {
		body, err := w.characters.EntrySkills(role)
		if err != nil {
			return nil, err
		}
		plan = append(plan, outboundPacket{"sequence_skills_committed", 0, 19, body})
		plan, err = appendSkillVariationRestore(plan, w.characters, role, "sequence_skill_variations_restored")
		if err != nil {
			return nil, err
		}
	}
	w.role, w.level = role, experience[0]
	return plan, nil
}
