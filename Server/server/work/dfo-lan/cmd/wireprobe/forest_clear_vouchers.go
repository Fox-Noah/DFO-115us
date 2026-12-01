package main

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/legion"
	"dfolan/internal/loot"
	"dfolan/internal/workflow"
	"fmt"
	"time"
)

func (w *worldSession) freezeForestRewardList(basic, additional []legion.ForestRewardItem, gear []uint32) ([]legion.ForestRewardItem, []legion.ForestRewardItem, []uint32, []outboundPacket, error) {
	if w.loot == nil {
		return basic, additional, gear, nil, nil
	}
	if w.store == nil || w.activeDungeon == nil || w.activeDungeon.RunID == "" || w.forest == nil {
		return nil, nil, nil, nil, fmt.Errorf("forest settlement requires durable owned rewards")
	}
	var first, second []loot.Award
	gearAt := 0
	for _, item := range basic {
		if item.Template == 0 {
			if gearAt >= len(gear) || gear[gearAt] == 0 {
				return nil, nil, nil, nil, fmt.Errorf("forest frozen equipment roll missing")
			}
			item.Template, item.Amount = gear[gearAt], 1
			gearAt++
		}
		first = append(first, loot.Award{Template: item.Template, Amount: item.Amount})
	}
	for _, item := range additional {
		second = append(second, loot.Award{Template: item.Template, Amount: item.Amount})
	}
	content := "ForestOfAwakeningNormal"
	if w.forest.hard {
		content = "ForestOfAwakeningHard"
	}
	service := &workflow.LegionRewardService{Store: w.store, Awarder: &inventory.Awarder{Catalog: w.loot.Catalog, Rules: w.loot.BagRules, Equipment: w.loot.Equipment}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	before, err := inventory.ReadBag(w.role.State)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	saved, plan, err := service.FreezeFixed(ctx, w.role, content, w.activeDungeon.Definition.ID, "forest:"+w.activeDungeon.RunID, first, second)
	if saved.ID != 0 {
		w.role = saved
	}
	if err != nil {
		return nil, nil, nil, nil, err
	}
	saved, _, err = service.Claim(ctx, w.role, plan.Run)
	if saved.ID != 0 {
		w.role = saved
	}
	if err != nil {
		return nil, nil, nil, nil, err
	}
	project := func(items []loot.Award) []legion.ForestRewardItem {
		out := make([]legion.ForestRewardItem, 0, len(items))
		for _, item := range items {
			out = append(out, legion.ForestRewardItem{Template: item.Template, Amount: item.Amount})
		}
		return out
	}
	after, err := inventory.ReadBag(w.role.State)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	payload, err := protocol.InventoryUpdate(inventory.ChangedItemRows(before, after))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	packets := []outboundPacket{{"forest_flip_inventory_updated", 0, 14, payload}}
	balance, err := w.clearVoucherBalancePackets(ctx)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return project(plan.Basic), project(plan.Additional), nil, append(packets, balance...), nil
}
