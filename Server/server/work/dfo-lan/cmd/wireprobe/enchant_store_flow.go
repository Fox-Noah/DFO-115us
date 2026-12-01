package main

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"fmt"
	"time"
)

// enchantStore answers CMD593 (ENUM_CMDPACKET_USE_ENCHANT_STORE), the
// enchanter's card-onto-equipment operation. Capture gf115_20261006-175258
// shows the official packet order for the observed run:
//
//	NOTI14 (equipment row) -> NOTI14 (card delete + material rows)
//	-> S2C593 -> NOTI2168 (counter 1100957 +1)
//
// The transaction consumes the card and the recipe's [input item] materials,
// writes the card id into the equipment record's enchant cell, wears the
// store device's endurance and credits enchanter experience - all inside
// one commit, then the wire emits the diff rows, the recipe reply and the
// achievement increment in the captured order.
func (w *worldSession) enchantStore(p []byte) ([]outboundPacket, string, error) {
	if w == nil || w.role.ID == 0 || w.expert == nil {
		return nil, "", fmt.Errorf("enchant service unavailable")
	}
	r, e := protocol.DecodeEnchantStoreRequest(p)
	if e != nil {
		return nil, "", e
	}
	before, e := inventory.ReadBag(w.role.State)
	if e != nil {
		return nil, "", e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, _, outcome, applied, e := w.expert.Enchant(ctx, w.role, r)
	if e != nil {
		return nil, "", e
	}
	if !applied {
		// Idempotent replay: the original commit already consumed and
		// rewarded; re-answer with the stored receipt only.
		ack, e := protocol.EnchantStoreSuccess(outcome.Receipt.CardID, outcome.Receipt.Endurance, outcome.Receipt.Level)
		if e != nil {
			return nil, outcome.Receipt.EventKey, e
		}
		return []outboundPacket{{"enchant_store_ack_replay", 1, 593, ack}}, outcome.Receipt.EventKey, nil
	}
	w.role = saved
	after, e := inventory.ReadBag(saved.State)
	if e != nil {
		return nil, outcome.Receipt.EventKey, e
	}
	rows := inventory.ChangedItemRows(before, after)
	// Mirror the capture split: the target equipment record update rides its
	// own NOTI14 ahead of the card delete and material decrement rows. The
	// transaction only mutates one equipment slot (the request target), so
	// the row's slot field identifies it.
	var equipRows, stackRows [][protocol.CurrentItemRecordSize]byte
	for _, row := range rows {
		slot := uint16(row[0]) | uint16(row[1])<<8
		if slot == r.TargetSlot {
			equipRows = append(equipRows, row)
			continue
		}
		stackRows = append(stackRows, row)
	}
	var plan []outboundPacket
	if len(equipRows) > 0 {
		body, e := protocol.InventoryUpdate(equipRows)
		if e != nil {
			return nil, outcome.Receipt.EventKey, e
		}
		plan = append(plan, outboundPacket{"enchant_equipment_updated", 0, 14, body})
	}
	if len(stackRows) > 0 {
		body, e := protocol.InventoryUpdate(stackRows)
		if e != nil {
			return nil, outcome.Receipt.EventKey, e
		}
		plan = append(plan, outboundPacket{"enchant_materials_updated", 0, 14, body})
	}
	ack, e := protocol.EnchantStoreSuccess(outcome.Receipt.CardID, outcome.Receipt.Endurance, outcome.Receipt.Level)
	if e != nil {
		return nil, outcome.Receipt.EventKey, e
	}
	plan = append(plan, outboundPacket{"enchant_store_ack", 1, 593, ack})
	return plan, outcome.Receipt.EventKey, nil
}
