package main

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"
	"time"
)

// feedCustomOptionSouls spends quality souls on one equipment's custom-option
// growth. The gain applies to every existing option on that equipment.
func (s *equipmentSession) feedCustomOptionSouls(service *workflow.WearService, w *worldSession, p, raw []byte, event func(map[string]any)) ([]outboundPacket, error) {
	if service == nil || w == nil || w.role.ID == 0 || w.activeDungeon != nil {
		return nil, inventory.Refuse(inventory.RefusalItems, "词条成长需要位于城镇")
	}
	r, err := protocol.DecodeCustomOptionFeed(p)
	if err != nil {
		return nil, err
	}
	key, err := s.requestKey(raw)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, materials, costs, err := service.FeedCustomOptionSouls(ctx, w.role, "custom-option-feed:"+key, r)
	if err != nil {
		return nil, err
	}
	bag, err := inventory.ReadBag(saved.State)
	if err != nil {
		return nil, err
	}
	rows := equipmentRows(bag, r.Space, r.Slot)
	plan, err := appendEquipmentUpdates(nil, saved.State, rows, r.Space, "custom_option_feed_inventory", "custom_option_feed_equipment")
	if err != nil {
		return nil, err
	}
	body, err := accountMaterialSnapshot(materials)
	if err != nil {
		return nil, err
	}
	plan = append(plan, outboundPacket{"custom_option_feed_materials", 0, 13, body}, outboundPacket{"custom_option_feed_ack", 1, protocol.CustomOptionFeedOpcode, protocol.CustomOptionGrowthSuccess()})
	w.role = saved
	event(map[string]any{"kind": "custom_option_feed_committed", "character_id": saved.ID, "space": r.Space, "slot": r.Slot, "souls": costs})
	return w.appendFameUpdate(plan, event), nil
}
