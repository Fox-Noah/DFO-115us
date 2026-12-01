package main

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"
	"encoding/binary"
	"fmt"
	"time"
)

func (s *equipmentSession) transferCustomGrowth(service *workflow.WearService, w *worldSession, opcode uint16, p, raw []byte, event func(map[string]any)) ([]outboundPacket, error) {
	if service == nil || w == nil || w.role.ID == 0 || w.activeDungeon != nil {
		return nil, fmt.Errorf("growth transfer requires town")
	}
	r, err := protocol.DecodeCustomOptionTransfer(opcode, p)
	if err != nil {
		return nil, err
	}
	key, err := s.requestKey(raw)
	if err != nil {
		return nil, err
	}
	before, err := inventory.ReadBag(w.role.State)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, materials, costs, err := service.TransferCustomOptionGrowth(ctx, w.role, "custom-growth-transfer:"+key, r)
	if err != nil {
		return nil, err
	}
	bag, err := inventory.ReadBag(saved.State)
	if err != nil {
		return nil, err
	}
	// Clear the consumed source explicitly. Bag deltas are always list0;
	// worn removal and destination changes use the complete worn projection.
	rows := equipmentRows(bag, r.Space, r.Slot)
	if r.SourceSpace == 0 {
		rows = append(rows, bagRowOrEmpty(bag, r.SourceSlot))
	}
	rows = append(rows, bagRowOrEmpty(bag, 0))
	for _, old := range before.Items {
		if row, ok := bag.RowAt(old.Slot); !ok || binary.LittleEndian.Uint32(row[6:]) != old.Amount {
			rows = append(rows, bagRowOrEmpty(bag, old.Slot))
		}
	}
	space := r.Space
	if r.SourceSpace == 3 {
		space = 3
	}
	plan, err := appendEquipmentUpdates(nil, saved.State, rows, space, "custom_growth_transfer_inventory", "custom_growth_transfer_worn")
	if err != nil {
		return nil, err
	}
	body, err := accountMaterialSnapshot(materials)
	if err != nil {
		return nil, err
	}
	plan = append(plan, outboundPacket{"custom_growth_transfer_materials", 0, 13, body}, outboundPacket{"custom_growth_transfer_ack", 1, opcode, protocol.CustomOptionTransferSuccess(r.ExchangeGrowth)})
	w.role = saved
	event(map[string]any{"kind": "custom_growth_transfer_committed", "character_id": saved.ID, "opcode": opcode, "target_slot": r.Slot, "source_slot": r.SourceSlot, "costs": costs})
	return w.appendFameUpdate(plan, event), nil
}
