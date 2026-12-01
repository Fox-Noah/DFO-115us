package main

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"fmt"
	"time"
)

func (w *worldSession) buyItem(p []byte) ([]outboundPacket, error) {
	if w == nil || w.role.ID == 0 || w.shop == nil {
		return nil, fmt.Errorf("buy item before character selection")
	}
	r, e := protocol.DecodeBuyItem(p)
	if e != nil {
		return nil, e
	}
	// The client skips the quantity selector for this creature egg and
	// sends zero. Settle it as one item; the shop still validates the offer.
	if r.Count == 0 && inventory.IsMonsterCompanionEgg(r.Template) {
		r.Count = 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	before, e := inventory.ReadBag(w.role.State)
	if e != nil {
		return nil, e
	}
	saved, receipt, applied, e := w.shop.Buy(ctx, w.role, r)
	if e != nil {
		return nil, e
	}
	if !applied {
		// 幂等命中 = 服务端没有发货。绝不能拿旧 receipt 回"成功 + 那个 slot"，那会
		// 让客户端画出一个存档里并不存在的物品（实机复现的"幽灵盒子/库存已满"）。
		return nil, fmt.Errorf("duplicate shop purchase request")
	}
	b, e := inventory.ReadBag(saved.State)
	if e != nil {
		return nil, e
	}
	if inventory.IsMonsterCompanionEgg(r.Template) {
		for _, item := range b.Special[7] {
			if item.Slot != receipt.Slot || item.Template != r.Template {
				continue
			}
			ack, err := protocol.BuyItemSuccess(r, inventory.EquipmentRow(item), b.Gold, receipt.Cera, item.Slot)
			if err != nil {
				return nil, err
			}
			update, err := inventory.EquipmentPayload(7, []inventory.BagEquipment{item}, false)
			if err != nil {
				return nil, err
			}
			w.role = saved
			return []outboundPacket{
				{"shop_buy_ack", 1, 21, ack},
				{"shop_buy_creature_updated", 0, 14, update},
			}, nil
		}
		return nil, fmt.Errorf("purchased egg missing at slot %d", receipt.Slot)
	}
	if r.Template == inventory.CreatureRenameCard {
		for _, item := range b.PetItems {
			if item.Slot != receipt.Slot || item.Template != r.Template {
				continue
			}
			record := protocol.OrdinaryItem(item.Slot, item.Template, item.Amount, item.ExpireTime)
			ack, err := protocol.BuyItemSuccess(r, record, b.Gold, receipt.Cera, item.Slot)
			if err != nil {
				return nil, err
			}
			update, err := inventory.PetContainerBody(b, true)
			if err != nil {
				return nil, err
			}
			w.role = saved
			return []outboundPacket{{"shop_buy_ack", 1, 21, ack}, {"shop_buy_pet_item", 0, 13, update}}, nil
		}
		return nil, fmt.Errorf("purchased rename card missing at slot %d", receipt.Slot)
	}

	// Use the authoritative stack total for this slot so client batch purchases display correctly
	stackTotal := receipt.Count
	if receipt.Slot == 1 {
		// 复活币买进的是**钱包**（slot 1 / inventory.coin），不占背包行。
		//
		// 这一行的数量是**本次买到的枚数**，不是钱包总数：客户端把这一行当增量累加进
		// 自己的复币计数。实机 2026-10-18：进游戏时 HUD=2，买 1 枚、回包写总数 3 →
		// HUD 变 5（2+3），再买变 9、14，而存档只 +1/次（落库 2→5 是对的）。
		// 10-13 改成"写总数"的依据是"否则只画出本次买到的 1 枚"，该前提未实机验证。
		stackTotal = r.Count
	} else {
		for _, it := range b.Items {
			if it.Slot == receipt.Slot {
				stackTotal = it.Amount
				break
			}
		}
	}
	record := protocol.OrdinaryItem(receipt.Slot, inventory.CanonicalMaterialTemplate(r.Template), stackTotal)
	for _, item := range b.Equipment {
		if item.Slot == receipt.Slot && item.Template == r.Template {
			record = inventory.EquipmentRow(item)
			break
		}
	}
	ack, e := protocol.BuyItemSuccess(r, record, b.Gold, receipt.Cera, receipt.Slot)
	if e != nil {
		return nil, e
	}
	update, e := protocol.InventoryUpdate(inventory.WithoutWalletRows(inventory.ChangedItemRows(before, b)))
	if e != nil {
		return nil, e
	}
	w.role = saved
	plan := []outboundPacket{
		{"shop_buy_ack", 1, 21, ack},
		{"shop_buy_inventory_updated", 0, 14, update},
	}
	// ★ 材料支付可能扣的是**账号材料仓库**（space 35）里的共享晶块（3033..3037 等），
	// 它们不在角色背包里 —— 补发 list35 面板，否则客户端晶块数量不会减少。
	if raw, e := w.shop.Store.AccountMaterials(ctx, w.role.AccountID); e == nil {
		if m, e := inventory.ReadAccountMaterials(raw); e == nil {
			if body, e := protocol.InventoryRestoreSpace(inventory.AccountMaterialSpace, m.Rows(inventory.AccountMaterialSpace)); e == nil {
				plan = append(plan, outboundPacket{"shop_buy_account_materials", 0, 13, body})
			}
		}
	}
	return plan, nil
}

func (w *worldSession) sellItem(p []byte) ([]outboundPacket, inventory.SellReceipt, error) {
	if w == nil || w.role.ID == 0 || w.shop == nil {
		return nil, inventory.SellReceipt{}, fmt.Errorf("sell item before character selection")
	}
	r, e := protocol.DecodeSellItem(p)
	if e != nil {
		return nil, inventory.SellReceipt{}, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	before, e := inventory.ReadBag(w.role.State)
	if e != nil {
		return nil, inventory.SellReceipt{}, e
	}
	saved, receipt, applied, e := w.shop.Sell(ctx, w.role, r)
	if e != nil {
		return nil, receipt, e
	}
	if !applied {
		return nil, receipt, fmt.Errorf("duplicate shop sale request")
	}
	sold := make([]protocol.SoldItem, 0, len(receipt.Rows))
	for _, row := range receipt.Rows {
		sold = append(sold, protocol.SoldItem{List: row.List, Slot: row.Slot, Count: row.Count})
	}
	ack, e := protocol.SellItemSuccess(receipt.NewGold, sold)
	if e != nil {
		return nil, receipt, e
	}
	b, e := inventory.ReadBag(saved.State)
	if e != nil {
		return nil, receipt, e
	}
	update, e := protocol.InventoryUpdate(inventory.WithoutGoldRow(inventory.ChangedItemRows(before, b)))
	if e != nil {
		return nil, receipt, e
	}
	w.role = saved
	// The gold notice rides before the ACK so the wallet manager applies the
	// gain first and the ACK lands on the committed balance either way.
	// Proceeds above the u16 announcement range skip NOTI544 — the ACK
	// balance still syncs the wallet.
	plan := make([]outboundPacket, 0, 3)
	if gain := receipt.GoldGained; gain > 0 && gain <= 0x7fff {
		notice, e := protocol.GoldGainNotice(gain)
		if e != nil {
			return nil, receipt, e
		}
		plan = append(plan, outboundPacket{"shop_sell_gold_gain", 0, 544, notice})
	}
	return append(plan,
		outboundPacket{"shop_sell_ack", 1, 22, ack},
		outboundPacket{"shop_sell_inventory_updated", 0, 14, update},
	), receipt, nil
}
