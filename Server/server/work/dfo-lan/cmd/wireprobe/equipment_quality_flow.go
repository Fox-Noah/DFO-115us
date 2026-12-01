package main

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/workflow"
	"fmt"
	"time"
)

type equipmentQualityCache struct {
	request protocol.EquipmentQualityRequest
	role    int64
	state   string
	at      time.Time
	plan    []outboundPacket
}

func (w *worldSession) changeEquipmentQuality(wear *workflow.WearService, p []byte) ([]outboundPacket, error) {
	if w == nil || w.role.ID == 0 || w.items == nil || wear == nil {
		return nil, fmt.Errorf("equipment quality before character selection")
	}
	r, err := protocol.DecodeEquipmentQuality(p)
	if err != nil {
		return nil, err
	}
	if last := w.equipmentQuality; last != nil && last.request == r && last.role == w.role.ID && last.state == string(w.role.State) && time.Since(last.at) < 250*time.Millisecond {
		return last.plan, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, receipt, err := (&workflow.ItemService{Store: w.store, Items: w.items}).ChangeEquipmentQuality(ctx, w.role, wear.Catalog, r)
	if err != nil {
		return nil, err
	}
	rows := [][protocol.CurrentItemRecordSize]byte{protocol.OrdinaryItem(r.BoxSlot, receipt.Box, receipt.Remaining)}
	if receipt.Remaining == 0 {
		rows[0] = protocol.OrdinaryItem(r.BoxSlot, 0, 0)
	}
	if r.Space == 0 {
		var target [protocol.CurrentItemRecordSize]byte
		copy(target[:], receipt.Record)
		rows = append(rows, target)
	}
	plan, err := appendEquipmentUpdates(nil, saved.State, rows, r.Space, "equipment_quality_inventory", "equipment_quality_worn")
	if err != nil {
		return nil, err
	}
	plan = append(plan, outboundPacket{"equipment_quality_completed", 1, 81, protocol.EquipmentQualitySuccess(r.BoxSlot, receipt.Remaining)})
	w.role = saved
	w.equipmentQuality = &equipmentQualityCache{r, saved.ID, string(saved.State), time.Now(), plan}
	return plan, nil
}
