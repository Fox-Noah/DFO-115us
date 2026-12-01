package main

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"
	"fmt"
	"time"
)

func (s *equipmentSession) rerollCustomOptions(service *workflow.WearService, w *worldSession, p, raw []byte, event func(map[string]any)) ([]outboundPacket, error) {
	if service == nil || w == nil || w.role.ID == 0 || w.activeDungeon != nil {
		return nil, inventory.Refuse(inventory.RefusalItems, "词条重置需要位于城镇")
	}
	r, err := protocol.DecodeCustomOptionReroll(p)
	if err != nil {
		return nil, err
	}
	key, err := s.requestKey(raw)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, materials, costs, err := service.RerollCustomOptions(ctx, w.role, "custom-option-reroll:"+key, r)
	if err != nil {
		return nil, err
	}
	bag, err := inventory.ReadBag(saved.State)
	if err != nil {
		return nil, err
	}
	// Like the reinforcement path, update the account material's fixed list0
	// slot without rebuilding the bag while the window holds an item reference.
	// Keep the template even at zero; the list35 snapshot follows below.
	rows := make([][protocol.CurrentItemRecordSize]byte, 0, len(costs)+1)
	for _, cost := range costs {
		_, slot, ok := inventory.AccountMaterialTarget(cost.Template)
		if !ok {
			return nil, fmt.Errorf("custom option material has no account storage slot")
		}
		rows = append(rows, protocol.OrdinaryItem(slot, cost.Template, materials.Count(cost.Template)))
	}
	rows = append(rows, equipmentRows(bag, r.Space, r.Slot)...)
	plan, err := appendEquipmentUpdates(nil, saved.State, rows, r.Space, "custom_option_reroll_inventory", "custom_option_reroll_equipment")
	if err != nil {
		return nil, err
	}
	body, err := accountMaterialSnapshot(materials)
	if err != nil {
		return nil, err
	}
	plan = append(plan, outboundPacket{"custom_option_reroll_materials", 0, 13, body}, outboundPacket{"custom_option_reroll_ack", 1, protocol.CustomOptionRerollOpcode, protocol.UnsealSuccess()})
	w.role = saved
	event(map[string]any{"kind": "custom_option_reroll_committed", "character_id": saved.ID, "template": r.Template, "space": r.Space, "slot": r.Slot, "locked": r.Locked, "refreshed_materials": costs})
	return w.appendFameUpdate(plan, event), nil
}
