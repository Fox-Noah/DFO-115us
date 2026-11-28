package main

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"
	"fmt"
	"time"
)

type magicSealChangeCache struct {
	request protocol.MagicSealChangeRequest
	at      time.Time
	role    int64
	state   string
	packets []outboundPacket
}

func (w *worldSession) changeMagicSeal(s *workflow.UnsealService, p []byte) ([]outboundPacket, error) {
	if w == nil || w.role.ID == 0 || s == nil {
		return nil, fmt.Errorf("magic seal change before character selection")
	}
	r, err := protocol.DecodeMagicSealChange(p)
	if err != nil {
		return nil, err
	}
	if last := w.magicSealChange; last != nil && last.request == r && last.role == w.role.ID && last.state == string(w.role.State) && time.Since(last.at) < 250*time.Millisecond {
		return last.packets, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, receipt, _, err := s.ChangeMagicSeal(ctx, w.role, r)
	if err != nil {
		return nil, err
	}
	var row [protocol.CurrentItemRecordSize]byte
	copy(row[:], receipt.Record)
	gold, err := protocol.InventoryUpdate([][protocol.CurrentItemRecordSize]byte{protocol.OrdinaryItem(0, 0, receipt.NewGold)})
	if err != nil {
		return nil, err
	}
	var update []byte
	if r.Space == 0 {
		update, err = protocol.InventoryUpdate([][protocol.CurrentItemRecordSize]byte{row})
	} else {
		bag, e := inventory.ReadBag(saved.State)
		if e != nil {
			return nil, e
		}
		for _, item := range bag.Worn {
			if item.Slot == r.Slot {
				update, err = inventory.EquipmentPayload(3, []inventory.BagEquipment{item}, false)
				break
			}
		}
		if len(update) == 0 && err == nil {
			err = fmt.Errorf("changed worn magic seal item missing")
		}
	}
	if err != nil {
		return nil, err
	}
	// ACK145146BD0 rebuilds the property window from the existing item, so
	// publish the committed wallet and affix record before that callback.
	plan := []outboundPacket{{"magic_seal_change_gold", 0, 14, gold}, {"magic_seal_change_item", 0, 14, update}, {"magic_seal_change_ack", 1, 429, protocol.UnsealSuccess()}}
	w.role = saved
	w.magicSealChange = &magicSealChangeCache{r, time.Now(), w.role.ID, string(saved.State), plan}
	return plan, nil
}
