package inventory

import (
	"dfolan/internal/catalog"
	"fmt"
	"math"
)

// MagicPowerSolventID is 魔力溶解剂 (stackable/material/solvent_magicpower.stk),
// the [material expert job] output every observed expert extraction produced.
const MagicPowerSolventID uint32 = 3227

// CalculateExtractionRewards models the enchanter's extraction machine
// (CMD408) yield. The client PVF has no extraction recipe table - the
// official result rows live server-side - so the rule is anchored on the two
// facts capture gf115_20261006-175258 proves and the PVF-derived disjoint
// table already encodes:
//
//   - every extraction yields one 魔力溶解剂 (3227);
//   - six of seven extractions additionally yielded one 下级元素结晶 (3166),
//     exactly the rarity-2 entry of disjoint.etc's [additional result] table;
//     the seventh (solvent only) is consistent with a rarity whose
//     additional-result bucket is empty.
//
// The byproduct therefore reuses the same PVF-derived rarity buckets as
// CalculateDisjointRewards: rarity 2 -> 3166, rarity 3 -> 3167, rarity 5 ->
// 3229, rarity 6 -> 3332, buckets that are empty contribute nothing. Counts
// observed on the wire were always 1, which this preserves.
func CalculateExtractionRewards(info DisjointEquipmentInfo) []DisjointRewardItem {
	rules := activeDisjointRules.Load()
	group := currentDisjointGroup(rules, info.MinimumLevel)
	rarity := int(info.Rarity)
	rewards := []DisjointRewardItem{{Template: MagicPowerSolventID, Count: 1}}
	if group != nil && rarity >= 0 && rarity < len(group.AdditionalResult) {
		if candidates := group.AdditionalResult[rarity]; len(candidates) > 0 {
			rewards = append(rewards, DisjointRewardItem{Template: candidates[0], Count: 1})
		}
	}
	return rewards
}

// Extract consumes the equipment at slot and grants the extraction yields
// into the bag. The grant reuses Disjoint's placement rules, so the reported
// destination slots are where the stacks actually landed. All seven requests
// in the capture targeted equipment-bag slots - the machine takes gear, not
// stackables - so a slot that does not hold an equipment row is refused.
func (b Bag) Extract(
	c catalog.LootCatalog,
	r BagRules,
	eq *EquipmentCatalog,
	slot uint32,
) (Bag, DisjointResult, error) {
	var zeroResult DisjointResult
	if slot == 0 || slot > 0xFFFF {
		return b, zeroResult, fmt.Errorf("invalid extraction slot")
	}
	if eq == nil || !DisjointRulesLoaded() {
		return b, zeroResult, fmt.Errorf("current extraction equipment rules unavailable")
	}
	materialSlots, ok := r.Slots["[material]"]
	if !ok || materialSlots[0] == 0 || materialSlots[0] > materialSlots[1] {
		return b, zeroResult, fmt.Errorf("unmapped material slot range")
	}

	b.Equipment = append([]BagEquipment(nil), b.Equipment...)
	b.Items = append([]BagItem(nil), b.Items...)

	reqSlot := uint16(slot)
	var info DisjointEquipmentInfo
	consumed := false

	for i, eqItem := range b.Equipment {
		if eqItem.Slot != reqSlot {
			continue
		}
		if def, err := eq.Definition(eqItem.Template); err == nil {
			info = ExtractDisjointEquipmentInfo(def)
			if info.Impossible {
				return b, zeroResult, fmt.Errorf("item at slot %d cannot be extracted", reqSlot)
			}
		} else {
			return b, zeroResult, fmt.Errorf("current extraction equipment %d: %w", eqItem.Template, err)
		}
		b.Equipment = append(b.Equipment[:i], b.Equipment[i+1:]...)
		consumed = true
		break
	}
	if !consumed {
		return b, zeroResult, fmt.Errorf("no equipment at slot %d", reqSlot)
	}

	accumulated := map[uint32]uint32{}
	var order []uint32
	for _, rw := range CalculateExtractionRewards(info) {
		if rw.Count == 0 {
			continue
		}
		if uint64(accumulated[rw.Template])+uint64(rw.Count) > math.MaxUint32 {
			return b, zeroResult, fmt.Errorf("extraction reward overflow")
		}
		if accumulated[rw.Template] == 0 {
			order = append(order, rw.Template)
		}
		accumulated[rw.Template] += rw.Count
	}
	b, rewards, err := b.grantRewards(c, r, accumulated, order, materialSlots)
	if err != nil {
		return b, zeroResult, err
	}
	res := DisjointResult{
		DeletedSlots: []uint16{reqSlot},
		Rewards:      rewards,
	}
	return b, res, nil
}

// grantRewards places accumulated rewards into the bag following the same
// slot-range and stack-limit rules as Disjoint's placement, and returns the
// credit rows (where each granted amount actually landed). Shared by
// Bag.Extract; Disjoint keeps its inline copy because it must interleave
// per-item reward calculation with deletion.
func (b Bag) grantRewards(
	c catalog.LootCatalog,
	r BagRules,
	accumulatedRewards map[uint32]uint32,
	rewardOrder []uint32,
	materialSlots [2]uint16,
) (Bag, []DisjointReward, error) {
	occupied := map[uint16]bool{}
	for _, eqItem := range b.Equipment {
		occupied[eqItem.Slot] = true
	}
	for _, it := range b.Items {
		occupied[it.Slot] = true
	}

	var rewards []DisjointReward

	// 放置奖励
	for _, template := range rewardOrder {
		remaining := accumulatedRewards[template]
		accountSpace, fixedSlot, isAccount := AccountMaterialTarget(template)

		target := materialSlots
		limit := stackLimitFor(r, "", 0)
		if item, ok := c.Items[template]; ok {
			target = stackableSlotRange(r, item.StackableType)
			limit = stackLimitFor(r, item.StackableType, item.StackLimit)
		}
		if isAccount {
			target = materialSlots
		}

		// 1. 优先堆叠到现有堆中
		for i := range b.Items {
			it := &b.Items[i]
			// Match the current AddStack placement contract: the category
			// range or its existing quick-belt stack. Account storage's fixed
			// destination is swept by the transaction after this grant.
			allowed := extractionRewardSlot(target, it.Slot) || r.Quick(it.Slot) || isAccount && accountSpace == AccountMaterialSpace && it.Slot == fixedSlot
			if allowed && it.Template == template {
				if it.Amount < limit {
					space := limit - it.Amount
					toAdd := remaining
					if toAdd > space {
						toAdd = space
					}
					it.Amount += toAdd
					remaining -= toAdd
					rewards = append(rewards, DisjointReward{
						Slot:     it.Slot,
						Template: template,
						Count:    toAdd,
					})
					if remaining == 0 {
						break
					}
				}
			}
		}

		// 2. 剩余部分新建堆
		if remaining > 0 {
			if isAccount {
				var chosenSlot uint16
				for n := uint32(materialSlots[0]); n <= uint32(materialSlots[1]); n++ {
					slot := uint16(n)
					if extractionRewardSlot(materialSlots, slot) && !occupied[slot] {
						chosenSlot = slot
						occupied[slot] = true
						break
					}
				}
				if chosenSlot == 0 {
					if accountSpace != AccountMaterialSpace {
						return b, nil, fmt.Errorf("material inventory is full")
					}
					chosenSlot = fixedSlot
					occupied[chosenSlot] = true
				}
				toAdd := remaining
				b.Items = append(b.Items, BagItem{
					Slot:     chosenSlot,
					Template: template,
					Amount:   toAdd,
				})
				remaining = 0
				rewards = append(rewards, DisjointReward{
					Slot:     chosenSlot,
					Template: template,
					Count:    toAdd,
				})
			} else {
				for n := uint32(target[0]); n <= uint32(target[1]); n++ {
					slot := uint16(n)
					if extractionRewardSlot(target, slot) && !occupied[slot] {
						toAdd := remaining
						if toAdd > limit {
							toAdd = limit
						}
						b.Items = append(b.Items, BagItem{
							Slot:     slot,
							Template: template,
							Amount:   toAdd,
						})
						occupied[slot] = true
						remaining -= toAdd
						rewards = append(rewards, DisjointReward{
							Slot:     slot,
							Template: template,
							Count:    toAdd,
						})
						if remaining == 0 {
							break
						}
					}
				}
			}
		}

		if remaining > 0 {
			return b, nil, fmt.Errorf("material inventory is full")
		}
	}
	return b, rewards, nil
}

// The active BagRules own ordinary category destinations. This keeps extraction
// on the same physical ranges as AddStack and Disjoint after the upstream
// experimental expansion-capacity gate was removed.
func extractionRewardSlot(slots [2]uint16, slot uint16) bool {
	return slots[0] != 0 && slots[0] <= slots[1] && slot >= slots[0] && slot <= slots[1]
}
