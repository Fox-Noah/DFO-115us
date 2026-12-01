package main

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"
	"fmt"
	"time"
)

// expertExtraction answers CMD408 (ENUM_CMDPACKET_EXPERT_EXTRACTION), the
// enchanter's extraction machine. Capture gf115_20261006-175258 shows seven
// back-to-back single-slot requests, each answered by a 32-byte reply that
// echoes the source slot and lists the yielded stacks with their destination
// bag slots. The server consumes the item, grants magic-power solvent plus
// the rarity-mapped elemental crystal through the shared reward placement,
// sweeps account-pinned materials into storage list 35, and republishes both
// snapshots exactly like the disassembly flow does.
func (w *worldSession) expertExtraction(p []byte) ([]outboundPacket, string, error) {
	if w == nil || w.role.ID == 0 || w.items == nil {
		return nil, "", fmt.Errorf("extraction service unavailable")
	}
	r, e := protocol.DecodeExpertExtraction(p)
	if e != nil {
		return nil, "", e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, materials, receipt, applied, e := (&workflow.ItemService{Store: w.store, Items: w.items}).Extract(ctx, w.role, r.Slot)
	if e != nil {
		return nil, "", e
	}
	if !applied {
		return nil, "", fmt.Errorf("duplicate extraction request")
	}
	// Item removal, rewards and receipt were committed together.
	w.role = saved
	entries := make([]protocol.DisjointRewardEntry, 0, len(receipt.Rewards))
	for _, rw := range receipt.Rewards {
		entries = append(entries, protocol.DisjointRewardEntry{
			Slot:     storageDestinationSlot(rw.Template, rw.Slot),
			Template: inventory.CanonicalMaterialTemplate(rw.Template),
			Count:    rw.Count,
		})
	}
	ack, e := protocol.ExpertExtractionSuccess(r.Slot, entries)
	if e != nil {
		return nil, receipt.EventKey, e
	}
	refresh, e := accountMaterialRefreshPackets(materials, saved, w.activeDungeon != nil)
	if e != nil {
		return nil, receipt.EventKey, e
	}
	plan := []outboundPacket{{"expert_extraction_ack", 1, 408, ack}}
	for _, p := range refresh {
		p.Name = "expert_extraction_" + p.Name
		plan = append(plan, p)
	}
	return plan, receipt.EventKey, nil
}
