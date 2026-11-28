package inventory

import (
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

// CustomOptionRerollCost derives the cost from the owned equipment, never the
// request template alone. The caller must supply the transaction-locked bag.
func (ec *EquipmentCatalog) CustomOptionRerollCost(b Bag, r protocol.CustomOptionRerollRequest) ([]MaterialCost, error) {
	if ec == nil || ec.Full == nil || ec.Full.archive == nil {
		return nil, fmt.Errorf("custom option cost source unavailable")
	}
	item, err := b.customOptionRerollTarget(r)
	if err != nil {
		return nil, err
	}
	d, err := ec.definitionResolved(item.Template, 0)
	if err != nil {
		return nil, err
	}
	rarity, ok := singleInt(d, "[rarity]")
	if !ok {
		return nil, fmt.Errorf("custom option equipment rarity unavailable")
	}
	var group uint32
	switch rarity {
	case 2:
		group = 100
	case 3:
		group = 101
	case 6:
		group = 102
	case 4:
		group = 103
	default:
		return nil, fmt.Errorf("unsupported custom option equipment rarity %d", rarity)
	}
	// This COS is native raw UTF-16LE (PVF data type 3), not token script type 1.
	source, err := ec.Full.archive.ReadText("etc/newrandomoption/lotteryfornewrandomoption.cos")
	if err != nil {
		return nil, err
	}
	section := false
	for _, line := range strings.Split(source, "\n") {
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		if line == "[option random change required materials]" {
			section = true
			continue
		}
		if line == "[/option random change required materials]" {
			break
		}
		if !section || line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			return nil, fmt.Errorf("incomplete custom option material row")
		}
		values := make([]uint32, len(fields))
		for i, value := range fields {
			n, e := strconv.ParseUint(value, 10, 32)
			if e != nil {
				return nil, fmt.Errorf("invalid custom option material value: %w", e)
			}
			values[i] = uint32(n)
		}
		size := int(values[2])
		if size < 1 || size > (len(values)-3)/2 || len(values) != 3+size*2 {
			return nil, fmt.Errorf("invalid custom option material row")
		}
		if values[0] != group || values[1] != uint32(bits.OnesCount8(r.Locked)) {
			continue
		}
		costs := make([]MaterialCost, 0, size)
		for i := 0; i < size; i++ {
			template, amount := values[3+i*2], values[4+i*2]
			if template == 0 || amount == 0 {
				return nil, fmt.Errorf("invalid custom option payment")
			}
			costs = append(costs, MaterialCost{template, amount})
		}
		return costs, nil
	}
	return nil, fmt.Errorf("missing custom option material cost")
}

func (b Bag) customOptionRerollTarget(r protocol.CustomOptionRerollRequest) (BagEquipment, error) {
	var items []BagEquipment
	switch r.Space {
	case 0:
		items = b.Equipment
	case 3:
		items = b.Worn
	default:
		return BagEquipment{}, fmt.Errorf("invalid custom option equipment space")
	}
	for _, item := range items {
		if r.Space == 3 && item.Group != 0 {
			continue
		}
		if item.Slot == r.Slot {
			if item.Template != r.Template {
				return BagEquipment{}, fmt.Errorf("custom option equipment identity changed")
			}
			return item, nil
		}
	}
	return BagEquipment{}, fmt.Errorf("custom option equipment identity changed")
}

// RerollCustomOptions reuses the equipment's existing pool, owner filtering,
// family exclusion and dedicated buff-swap distribution. Slot growth remains
// attached to its equipment slot when its family changes.
func (b Bag) RerollCustomOptions(ec *EquipmentCatalog, r protocol.CustomOptionRerollRequest) (Bag, error) {
	if ec == nil || ec.Full == nil {
		return b, fmt.Errorf("custom option catalog unavailable")
	}
	_, err := b.customOptionRerollTarget(r)
	if err != nil {
		return b, err
	}
	items := b.Equipment
	if r.Space == 3 {
		items = b.Worn
	}
	index := 0
	for items[index].Slot != r.Slot {
		index++
	}
	full := ec.Full
	full.mu.Lock()
	if full.customOptions == nil {
		options, err := ImportCustomOptions(full.archive)
		if err != nil {
			full.mu.Unlock()
			return b, err
		}
		full.customOptions = options
	}
	options := full.customOptions
	full.mu.Unlock()
	item, err := ec.withCustomOptions(options, items[index], true, b.customOwner)
	if err != nil {
		return b, err
	}
	row := EquipmentRow(item)
	count := 0
	for count < 6 && binary.LittleEndian.Uint16(row[CustomOptionOffset+count*2:]) != 0 {
		count++
	}
	valid := byte((1 << count) - 1)
	if count == 0 || r.Locked&^valid != 0 || r.Locked == valid {
		return b, fmt.Errorf("no unlocked custom option to reroll")
	}
	for slot := 0; slot < count; slot++ {
		if r.Locked&(1<<slot) == 0 {
			binary.LittleEndian.PutUint16(row[CustomOptionOffset+slot*2:], 0)
		}
	}
	experience := append([]uint16(nil), item.CustomOptionExperience...)
	item.Record = append([]byte(nil), row[:]...)
	// Version one requests reconstruction while retaining valid locked IDs.
	item.CustomOptionsVersion = 1
	item, err = ec.withCustomOptions(options, item, true, b.customOwner)
	if err != nil {
		return b, err
	}
	updated := EquipmentRow(item)
	for slot := 0; slot < count; slot++ {
		id := binary.LittleEndian.Uint16(updated[CustomOptionOffset+slot*2:])
		if id == 0 || r.Locked&(1<<slot) != 0 && id != binary.LittleEndian.Uint16(row[CustomOptionOffset+slot*2:]) {
			return b, fmt.Errorf("custom option reroll could not preserve the requested slots")
		}
	}
	item.CustomOptionExperience = experience
	if options.Growth != nil {
		item, err = options.Growth.prepare(item, options.Policies)
		if err != nil {
			return b, err
		}
	}
	items = append([]BagEquipment(nil), items...)
	items[index] = item
	if r.Space == 3 {
		b.Worn = items
	} else {
		b.Equipment = items
	}
	return b, nil
}
