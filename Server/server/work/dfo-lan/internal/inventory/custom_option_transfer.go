package inventory

import (
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// CMD2014 replaces the selected destination option, consumes
// the source equipment and remembers the only slot eligible for later transfers.
// CMD2013 exchanges growth/crafting between the two retained equipments.
func (b Bag) TransferCustomOptionGrowth(c *CustomOptionCatalog, r protocol.CustomOptionTransferRequest) (Bag, error) {
	if c == nil || c.Growth == nil {
		return b, fmt.Errorf("custom growth unavailable")
	}
	target, err := b.customOptionRerollTarget(protocol.CustomOptionRerollRequest{Space: r.Space, Slot: r.Slot, Template: r.Template})
	if err != nil {
		return b, err
	}
	source, err := b.customOptionRerollTarget(protocol.CustomOptionRerollRequest{Space: r.SourceSpace, Slot: r.SourceSlot, Template: r.SourceTemplate})
	if err != nil {
		return b, err
	}
	if target.CustomOptionsVersion == 0 || source.CustomOptionsVersion == 0 {
		return b, fmt.Errorf("equipment has no authored custom options")
	}
	target, err = c.Growth.prepare(target, c.Policies)
	if err != nil {
		return b, err
	}
	source, err = c.Growth.prepare(source, c.Policies)
	if err != nil {
		return b, err
	}
	targetRow, sourceRow := EquipmentRow(target), EquipmentRow(source)
	count := len(target.CustomOptionExperience)
	if r.ExchangeGrowth {
		if len(source.CustomOptionExperience) < count {
			count = len(source.CustomOptionExperience)
		}
	} else if int(r.TargetOption) >= count || int(r.SourceOption) >= len(source.CustomOptionExperience) {
		return b, fmt.Errorf("selected custom option does not exist on this equipment")
	}
	if r.ExchangeGrowth {
		changed := false
		for i := 0; i < count; i++ {
			to := binary.LittleEndian.Uint16(targetRow[CustomOptionOffset+i*2:])
			from := binary.LittleEndian.Uint16(sourceRow[CustomOptionOffset+i*2:])
			if to == 0 || from == 0 {
				continue
			}
			if strings.HasPrefix(c.Policies[to].Family, "buffswap_") != strings.HasPrefix(c.Policies[from].Family, "buffswap_") {
				return b, fmt.Errorf("incompatible custom growth domains")
			}
			changed = changed || target.CustomOptionExperience[i] != source.CustomOptionExperience[i]
			target.CustomOptionExperience[i], source.CustomOptionExperience[i] = source.CustomOptionExperience[i], target.CustomOptionExperience[i]
		}
		oldTarget, oldSource := targetRow, sourceRow
		oldTargetItem, oldSourceItem := target, source
		copyCustomGrowthCraft(&target, &targetRow, oldSourceItem, oldSource)
		copyCustomGrowthCraft(&source, &sourceRow, oldTargetItem, oldTarget)
		changed = changed || targetRow != oldTarget || sourceRow != oldSource
		if !changed {
			return b, fmt.Errorf("equipment has identical growth and crafting")
		}
		target.Record = append([]byte(nil), targetRow[:]...)
		source.Record = append([]byte(nil), sourceRow[:]...)
		target, err = c.Growth.prepare(target, c.Policies)
		if err != nil {
			return b, err
		}
		source, err = c.Growth.prepare(source, c.Policies)
		if err != nil {
			return b, err
		}
		b = b.replaceCustomOptionEquipment(r.Space, r.Slot, target)
		b = b.replaceCustomOptionEquipment(r.SourceSpace, r.SourceSlot, source)
		return b, nil
	}
	to := binary.LittleEndian.Uint16(targetRow[CustomOptionOffset+int(r.TargetOption)*2:])
	from := binary.LittleEndian.Uint16(sourceRow[CustomOptionOffset+int(r.SourceOption)*2:])
	if to == 0 || from == 0 {
		return b, fmt.Errorf("missing selected custom option")
	}
	toPolicy, fromPolicy := c.Policies[to], c.Policies[from]
	if strings.HasPrefix(toPolicy.Family, "buffswap_") != strings.HasPrefix(fromPolicy.Family, "buffswap_") {
		return b, fmt.Errorf("incompatible custom growth domains")
	}
	if targetRow[139] != 0 && targetRow[139] != (1<<r.TargetOption) {
		return b, fmt.Errorf("only the previously transmitted option can be replaced")
	}
	families := map[string]bool{}
	for i := 0; i < count; i++ {
		id := binary.LittleEndian.Uint16(targetRow[CustomOptionOffset+i*2:])
		if id != 0 {
			families[c.Policies[id].Family] = true
		}
	}
	if !c.available(from, b.customOwner, families) {
		return b, fmt.Errorf("option family already exists or is incompatible with this owner")
	}
	maximum, err := c.Growth.familyMaximum(fromPolicy.Family)
	if err != nil {
		return b, err
	}
	xp := target.CustomOptionExperience[r.TargetOption]
	if source.CustomOptionExperience[r.SourceOption] > xp {
		xp = source.CustomOptionExperience[r.SourceOption]
	}
	if xp > maximum {
		xp = maximum
	}
	target.CustomOptionExperience[r.TargetOption] = xp
	binary.LittleEndian.PutUint16(targetRow[CustomOptionOffset+int(r.TargetOption)*2:], from)
	targetRow[139] = 1 << r.TargetOption
	if r.InheritCraft {
		copyCustomGrowthCraft(&target, &targetRow, source, sourceRow)
	}
	target.Record = append([]byte(nil), targetRow[:]...)
	target, err = c.Growth.prepare(target, c.Policies)
	if err != nil {
		return b, err
	}
	b = b.replaceCustomOptionEquipment(r.Space, r.Slot, target)
	kept := make([]BagEquipment, 0, len(b.Equipment)-1)
	for _, item := range b.Equipment {
		if item.Slot != r.SourceSlot {
			kept = append(kept, item)
		}
	}
	b.Equipment = kept
	return b, nil
}

// Reuse the established crafting cells from inherit.go. Identity, binding,
// durability, expiry, custom option IDs and other private bytes stay owned by
// their original equipment. Refine uses its existing authoritative accessor.
func copyCustomGrowthCraft(to *BagEquipment, row *[protocol.CurrentItemRecordSize]byte, from BagEquipment, source [protocol.CurrentItemRecordSize]byte) {
	row[amplifyReinforceOffset] = row[amplifyReinforceOffset]&^byte(reinforceLevelMask) | source[amplifyReinforceOffset]&byte(reinforceLevelMask)
	row[amplifyTypeOffset] = source[amplifyTypeOffset]
	row[amplifyValueOffset] = source[amplifyValueOffset]
	setEnchantCard(row[:], enchantCard(source[:]))
	setRefineLevel(to, row[:], refineLevel(from, source[:]))
}

// Fees stay in the existing raw native COS. Group and level come from the
// transaction-owned destination, not from a client-provided fee or level.
func (ec *EquipmentCatalog) CustomOptionTransferCost(b Bag, r protocol.CustomOptionTransferRequest) ([]MaterialCost, error) {
	item, err := b.customOptionRerollTarget(protocol.CustomOptionRerollRequest{Space: r.Space, Slot: r.Slot, Template: r.Template})
	if err != nil {
		return nil, err
	}
	d, err := ec.definitionResolved(item.Template, 0)
	if err != nil {
		return nil, err
	}
	group, _ := singleInt(d, "[item group]")
	level, _ := singleInt(d, "[minimum level]")
	source, err := b.customOptionRerollTarget(protocol.CustomOptionRerollRequest{Space: r.SourceSpace, Slot: r.SourceSlot, Template: r.SourceTemplate})
	if err != nil {
		return nil, err
	}
	sourceDefinition, err := ec.definitionResolved(source.Template, 0)
	if err != nil {
		return nil, err
	}
	if equipmentTypeKind(d) == "" || equipmentTypeKind(d) != equipmentTypeKind(sourceDefinition) {
		return nil, fmt.Errorf("custom transfer requires the same equipment part")
	}
	sourceLevel, _ := singleInt(sourceDefinition, "[minimum level]")
	text, err := ec.Full.archive.ReadText("etc/newrandomoption/newrandomoptiongrowthsystem.cos")
	if err != nil {
		return nil, err
	}
	tag := "transmit required materials"
	if r.ExchangeGrowth {
		tag = "exp transfer required materials"
	}
	active := false
	var fallback, specific []MaterialCost
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(strings.Trim(line, "\x00"))
		if line == "["+tag+"]" {
			active = true
			continue
		}
		if line == "[/"+tag+"]" {
			break
		}
		if !active || line == "" {
			continue
		}
		fields := strings.Fields(line)
		values := make([]uint32, len(fields))
		for i, t := range fields {
			n, e := strconv.ParseUint(t, 10, 32)
			if e != nil {
				return nil, fmt.Errorf("invalid native transfer fee")
			}
			values[i] = uint32(n)
		}
		if len(values) != 3 && !r.ExchangeGrowth || len(values) != 5 && r.ExchangeGrowth {
			return nil, fmt.Errorf("invalid native transfer fee row")
		}
		if values[0] != uint32(group) {
			continue
		}
		if r.ExchangeGrowth {
			cost := MaterialCost{values[3], values[4]}
			if values[1] == 0 && values[2] == 0 {
				fallback = append(fallback, cost)
			} else if uint32(level) == values[1] && uint32(sourceLevel) == values[2] {
				specific = append(specific, cost)
			}
		} else {
			fallback = append(fallback, MaterialCost{values[1], values[2]})
		}
	}
	if len(specific) > 0 {
		return specific, nil
	}
	if len(fallback) == 0 {
		return nil, fmt.Errorf("native custom growth transfer fee unavailable")
	}
	if r.InheritCraft {
		fallback = append(fallback, MaterialCost{0, 25000})
	}
	return fallback, nil
}

func SpendCustomOptionCosts(b Bag, m AccountMaterials, costs []MaterialCost) (Bag, AccountMaterials, error) {
	b.Items = append([]BagItem(nil), b.Items...)
	for _, cost := range costs {
		if cost.Count == 0 {
			continue
		}
		if cost.Template == 0 {
			if b.Gold < cost.Count {
				return b, m, Refuse(RefusalItems, "金币不足")
			}
			b.Gold -= cost.Count
			continue
		}
		if _, _, ok := AccountMaterialTarget(cost.Template); ok {
			var err error
			m, _, err = m.Spend(cost.Template, cost.Count)
			if err != nil {
				return b, m, err
			}
			continue
		}
		remaining := cost.Count
		for i := range b.Items {
			if b.Items[i].Template != cost.Template {
				continue
			}
			spend := remaining
			if spend > b.Items[i].Amount {
				spend = b.Items[i].Amount
			}
			b.Items[i].Amount -= spend
			remaining -= spend
			if remaining == 0 {
				break
			}
		}
		if remaining != 0 {
			return b, m, Refuse(RefusalItems, "材料不足")
		}
	}
	kept := b.Items[:0]
	for _, item := range b.Items {
		if item.Amount != 0 {
			kept = append(kept, item)
		}
	}
	b.Items = kept
	return b, m, nil
}
