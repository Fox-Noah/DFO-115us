package inventory

import (
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"fmt"
	"math"
)

type BuyReceipt struct {
	NpcID    uint32 `json:"npc_id"`
	Template uint32 `json:"template"`
	Count    uint32 `json:"count"`
	Slot     uint16 `json:"slot"`
	Cost     uint32 `json:"cost"`
	NewGold  uint32 `json:"new_gold"`
	// Cera 是本次购买后的账号点券余额；CMD21 原生应答读取器消费 +13，
	// 与商城 NOTI53 维护的保护余额14EF2CA08一致。
	Cera   uint32 `json:"cera"`
	Source string `json:"source"`
	Seq    uint64 `json:"seq"`
}

// SoldRowReceipt records one row of a completed sale.
type SoldRowReceipt struct {
	List      byte   `json:"list"`
	Slot      uint16 `json:"slot"`
	Template  uint32 `json:"template"`
	Count     uint32 `json:"count"`
	UnitPrice uint32 `json:"unit_price"`
}

type SellReceipt struct {
	NpcID      uint32           `json:"npc_id"`
	Rows       []SoldRowReceipt `json:"rows"`
	GoldGained uint32           `json:"gold_gained"`
	NewGold    uint32           `json:"new_gold"`
	Source     string           `json:"source"`
	Seq        uint64           `json:"seq"`
	// EventKey 是本次出售的持久化事件键（含 boot 戳），由 workflow 层在提交
	// 成功后回填；跨域事件（回归任务等）用它做 dedup，旧回执没有该字段。
	EventKey string `json:"event_key,omitempty"`
}

// ShopService owns NPC shop price, payment, and bag rules.
type ShopService struct {
	Catalog       catalog.LootCatalog
	ItemIndex     *catalog.ItemIndex
	Equipment     *EquipmentCatalog
	EventModel    string
	BagRules      BagRules
	ItemShops     *catalog.ItemShops
	Prices        *catalog.ShopPrices
	ItemMaterials *catalog.ItemMaterials
}

func (s *ShopService) shopPrice(template uint32) (catalog.ShopPrice, error) {
	if s.Prices != nil {
		if price, ok := s.Prices.Items[template]; ok {
			return price, nil
		}
	}
	return catalog.ShopPrice{}, fmt.Errorf("missing current-source shop price for item %d", template)
}

// ShopBuyPlan resolves the shop identity and payment before settlement.
type ShopBuyPlan struct {
	ShopID        uint32
	Materials     []MaterialCost
	Cost          uint32
	StackableType string
	Equipment     bool
}

// QuoteBuy gives shop materials priority over item materials, then source gold price.
func (s *ShopService) QuoteBuy(r protocol.BuyItemRequest) (ShopBuyPlan, error) {
	if r.Count == 0 {
		return ShopBuyPlan{}, fmt.Errorf("buy item requires non-zero count")
	}
	if s.ItemMaterials == nil {
		return ShopBuyPlan{}, fmt.Errorf("shop purchases require the native PVF materials catalog")
	}
	shopID := r.NpcID
	if id, ok := s.ItemShops.ResolveShop(r.NpcID, r.ActorID); ok {
		shopID = id
		if !s.ItemShops.Listed(shopID, r.Template) {
			return ShopBuyPlan{}, fmt.Errorf("shop %d does not currently offer template %d", shopID, r.Template)
		}
	}
	if IsMonsterCompanionEgg(r.Template) && (shopID != 22 || !s.ItemShops.Listed(shopID, r.Template) || r.Count != 1) {
		return ShopBuyPlan{}, fmt.Errorf("buy one mysterious egg from Oran's shop")
	}
	shopMats, _, shopPaid := s.ItemShops.Materials(shopID, r.Template)
	itemMats, itemPaid := s.ItemMaterials.Materials(r.Template)
	var mats []MaterialCost
	switch {
	case shopPaid:
		for _, m := range shopMats {
			mats = append(mats, MaterialCost{Template: m.Template, Count: m.Count})
		}
	case itemPaid:
		for _, m := range itemMats {
			mats = append(mats, MaterialCost{Template: m.Template, Count: m.Count})
		}
	}
	var cost uint32
	if len(mats) == 0 {
		p, err := s.shopPrice(r.Template)
		if err != nil {
			return ShopBuyPlan{}, err
		}
		buy := p.Buy
		if buy == nil {
			fallback := p.Sell * 5
			buy = &fallback
		}
		if uint64(*buy)*uint64(r.Count) > math.MaxUint32 {
			return ShopBuyPlan{}, fmt.Errorf("missing or overflowing source purchase price")
		}
		cost = *buy * r.Count
	}

	plan := ShopBuyPlan{
		ShopID: shopID, Materials: mats, Cost: cost,
		StackableType: s.Catalog.Items[r.Template].StackableType,
	}
	if s.ItemIndex != nil && s.ItemIndex.Items[r.Template].Kind == "equipment" {
		kind, err := s.Equipment.EquipmentKind(r.Template)
		if err != nil {
			return ShopBuyPlan{}, err
		}
		plan.Equipment = EquipmentBagSpace(kind) == 0
	}
	return plan, nil
}

func (s *ShopService) receivePurchase(b Bag, r protocol.BuyItemRequest, plan ShopBuyPlan) (Bag, uint16, error) {
	if plan.Equipment {
		next, slots, err := b.AddEquipment(s.Equipment, s.BagRules.EquipmentSlots, r.Template, r.Count)
		if err != nil {
			return b, 0, err
		}
		return next, slots[0], nil
	}
	return b.addStackable(s.BagRules, r.Template, r.Count, plan.StackableType)
}

func (s *ShopService) ApplyBuyMaterials(current Role, rawCounts json.RawMessage, r protocol.BuyItemRequest, plan ShopBuyPlan, seq uint64) (json.RawMessage, json.RawMessage, BuyReceipt, error) {
	b, e := ReadBag(current.State)
	if e != nil {
		return nil, nil, BuyReceipt{}, e
	}
	m, e := ReadAccountMaterials(rawCounts)
	if e != nil {
		return nil, nil, BuyReceipt{}, e
	}
	b, m, e = PayMaterialsWithStore(b, m, plan.Materials, r.Count)
	if e != nil {
		return nil, nil, BuyReceipt{}, e
	}
	b, slot, e := s.receivePurchase(b, r, plan)
	if e != nil {
		return nil, nil, BuyReceipt{}, e
	}
	state, e := SaveBag(current.State, b)
	if e != nil {
		return nil, nil, BuyReceipt{}, e
	}
	updated, e := m.Save()
	if e != nil {
		return nil, nil, BuyReceipt{}, e
	}
	out := BuyReceipt{
		NpcID: r.NpcID, Template: r.Template, Count: r.Count, Slot: slot,
		Cost: plan.Cost, NewGold: b.Gold, Source: s.Catalog.Source.SaveIdentity(), Seq: seq,
	}
	return state, updated, out, nil
}

func (s *ShopService) ApplyBuyGold(current Role, r protocol.BuyItemRequest, plan ShopBuyPlan, seq uint64) (json.RawMessage, BuyReceipt, error) {
	b, e := ReadBag(current.State)
	if e != nil {
		return nil, BuyReceipt{}, e
	}
	if b.Gold < plan.Cost {
		return nil, BuyReceipt{}, fmt.Errorf("insufficient gold: need %d, have %d", plan.Cost, b.Gold)
	}
	var slot uint16
	if IsMonsterCompanionEgg(r.Template) {
		b, slot, e = b.AddPetCreature(r.Template)
	} else if r.Template == CreatureRenameCard {
		b, slot, e = b.addPetStack(s.BagRules, r.Template, r.Count, 0, s.Catalog.Items[r.Template].StackLimit)
	} else {
		b, slot, e = s.receivePurchase(b, r, plan)
	}
	if e != nil {
		return nil, BuyReceipt{}, e
	}
	b.Gold -= plan.Cost
	updated, e := SaveBag(current.State, b)
	if e != nil {
		return nil, BuyReceipt{}, e
	}
	out := BuyReceipt{
		NpcID: r.NpcID, Template: r.Template, Count: r.Count, Slot: slot,
		Cost: plan.Cost, NewGold: b.Gold, Source: s.Catalog.Source.SaveIdentity(), Seq: seq,
	}
	return updated, out, nil
}

func (s *ShopService) ApplySell(current Role, r protocol.SellItemRequest, seq uint64) (json.RawMessage, SellReceipt, error) {
	b, e := ReadBag(current.State)
	if e != nil {
		return nil, SellReceipt{}, e
	}
	rows := make([]SoldRowReceipt, 0, len(r.Rows))
	var gained uint32
	for _, row := range r.Rows {
		// Resolve the identity from the transaction's current owned bag, never
		// from request metadata or a potentially stale session snapshot.
		_, template, _, e := b.Sell(s.BagRules, row.List, row.Slot, row.Count, 0)
		if e != nil {
			return nil, SellReceipt{}, e
		}
		price, e := s.shopPrice(template)
		if e != nil {
			return nil, SellReceipt{}, e
		}
		next, template, goldGained, e := b.Sell(s.BagRules, row.List, row.Slot, row.Count, price.Sell)
		if e != nil {
			return nil, SellReceipt{}, e
		}
		b = next
		gained += goldGained
		rows = append(rows, SoldRowReceipt{
			List:      row.List,
			Slot:      row.Slot,
			Template:  template,
			Count:     row.Count,
			UnitPrice: price.Sell,
		})
	}
	updated, e := SaveBag(current.State, b)
	if e != nil {
		return nil, SellReceipt{}, e
	}
	out := SellReceipt{
		NpcID:      r.NpcID,
		Rows:       rows,
		GoldGained: gained,
		NewGold:    b.Gold,
		Source:     s.Catalog.Source.SaveIdentity(),
		Seq:        seq,
	}
	return updated, out, nil
}

func (s *ShopService) ValidateBuy(role Role, r protocol.BuyItemRequest) error {

	if s.Catalog.HasRuntimeDetails() && s.Catalog.Items[r.Template].Kind == "stackable" {
		if _, err := s.Catalog.ItemScript(r.Template); err != nil {
			return err
		}
	}
	return nil
}

func (s *ShopService) ValidateSell(role Role, r protocol.SellItemRequest) error {

	if len(r.Rows) == 0 {
		return fmt.Errorf("sell requires at least one row")
	}
	return nil
}
