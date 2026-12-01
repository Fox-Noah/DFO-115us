package inventory

import (
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"fmt"
)

func (b Bag) FeedCustomOptionSouls(options *CustomOptionCatalog, r protocol.CustomOptionFeedRequest) (Bag, []MaterialCost, uint32, error) {
	if options == nil || options.Growth == nil {
		return b, nil, 0, fmt.Errorf("custom option growth unavailable")
	}
	item, err := b.customOptionRerollTarget(protocol.CustomOptionRerollRequest{Space: r.Space, Slot: r.Slot, Template: r.Template})
	if err != nil {
		return b, nil, 0, err
	}
	if item.CustomOptionsVersion == 0 {
		return b, nil, 0, fmt.Errorf("equipment has no authored custom options")
	}
	item, err = options.Growth.prepare(item, options.Policies)
	if err != nil {
		return b, nil, 0, err
	}
	row := EquipmentRow(item)
	var remaining uint32
	for slot, exp := range item.CustomOptionExperience {
		id := binary.LittleEndian.Uint16(row[CustomOptionOffset+slot*2:])
		if id == 0 {
			continue
		}
		maximum, e := options.Growth.familyMaximum(options.Policies[id].Family)
		if e != nil {
			return b, nil, 0, e
		}
		if delta := uint32(maximum - exp); delta > remaining {
			remaining = delta
		}
	}
	if remaining == 0 {
		return b, nil, 0, fmt.Errorf("equipment custom options are at maximum level")
	}
	var gain uint32
	costs := make([]MaterialCost, 0, len(r.Targets))
	for _, target := range r.Targets {
		per := options.Growth.SoulExperience[CanonicalMaterialTemplate(target.Template)]
		if per == 0 || target.Count == 0 {
			return b, nil, 0, fmt.Errorf("invalid quality soul")
		}
		if gain >= remaining {
			break
		}
		count := target.Count
		needed := (remaining - gain + per - 1) / per
		if count > needed {
			count = needed
		}
		costs = append(costs, MaterialCost{CanonicalMaterialTemplate(target.Template), count})
		amount := uint64(per) * uint64(count)
		if amount > uint64(remaining-gain) {
			amount = uint64(remaining - gain)
		}
		gain += uint32(amount)
	}
	item, _, err = options.Growth.Award(item, options.Policies, gain)
	if err != nil {
		return b, nil, 0, err
	}
	b = b.replaceCustomOptionEquipment(r.Space, r.Slot, item)
	return b, costs, gain, nil
}

func (b Bag) replaceCustomOptionEquipment(space byte, slot uint16, item BagEquipment) Bag {
	items := append([]BagEquipment(nil), b.Equipment...)
	if space == 3 {
		items = append([]BagEquipment(nil), b.Worn...)
	}
	for i := range items {
		if items[i].Slot == slot && items[i].Template == item.Template && items[i].Group == item.Group {
			items[i] = item
			break
		}
	}
	if space == 3 {
		b.Worn = items
	} else {
		b.Equipment = items
	}
	return b
}
