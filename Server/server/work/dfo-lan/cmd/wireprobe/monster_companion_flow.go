package main

import (
	"context"
	"dfolan/internal/character"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"fmt"
)

func companionGrowthPackets(role character.Character, award inventory.MonsterCompanionAward) ([]outboundPacket, error) {
	if award.Experience == 0 && award.EvolvedTo == 0 {
		return nil, nil
	}
	creatures, err := inventory.CreatureListPayload(role.State)
	if err != nil {
		return nil, err
	}
	growth, err := inventory.CreatureGrowthPayload(role.State)
	if err != nil {
		return nil, err
	}
	packets := []outboundPacket{{"monster_companion_list", 0, 105, creatures}, {"monster_companion_experience", 0, 102, growth}}
	if award.EvolvedTo != 0 {
		species := inventory.MonsterCompanionSpecies(award.EvolvedTo)
		if species == 0 {
			return nil, fmt.Errorf("missing creature species for evolved companion item %d", award.EvolvedTo)
		}
		bag, err := inventory.ReadBag(role.State)
		if err != nil {
			return nil, err
		}
		// Evolution changes the creature body, not the actor's avatars.
		// Re-sending Clone rows here discards their inherited appearance.
		var creature []inventory.BagEquipment
		for _, item := range bag.Worn {
			if item.Slot == 26 {
				creature = append(creature, item)
			}
		}
		worn, err := inventory.EquipmentPayload(3, creature, false)
		if err != nil {
			return nil, err
		}
		// NOTI106 passes the new CRE species to the active creature factory.
		body := binary.LittleEndian.AppendUint16(nil, species)
		body = binary.LittleEndian.AppendUint16(body, role.WireID)
		packets = append([]outboundPacket{
			{"monster_companion_name", 0, protocol.CreatureRenameNotification, protocol.CreatureRenameNotice(role.WireID, inventory.EquippedCreatureDisplayName(bag))},
			{"monster_companion_evolution", 0, 106, body},
			{"monster_companion_worn", 0, 14, worn},
		}, packets...)
	}
	return packets, nil
}

func (w *worldSession) recordMonsterCompanionRoom(ctx context.Context) ([]outboundPacket, error) {
	if w.progression == nil {
		return nil, nil
	}
	role, award, err := w.progression.MonsterCompanionRoom(ctx, w.role, w.activeDungeon)
	if err != nil {
		return nil, err
	}
	w.role = role
	return companionGrowthPackets(role, award)
}
