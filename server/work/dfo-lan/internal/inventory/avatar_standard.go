package inventory

import (
	"bytes"
	"dfolan/internal/catalog/pvf"
	"encoding/binary"
	"fmt"
)

const AvatarStandardVersion uint8 = 1

// AvatarStandardizer reads only definitions for actually owned instances.
// Ability cases and emblem masks are the already imported PVF projections.
type AvatarStandardizer struct {
	Equipment    *EquipmentCatalog
	AbilityCases map[int32]map[uint16]string
	Emblems      *EmblemInlayRules
}

func avatarStandardInteger(fields map[string][]pvf.Token, key string, value int32) bool {
	cells := fields[key]
	return len(cells) == 1 && cells[0].Type == 0 && cells[0].Value == value
}

func avatarStandardKind(kind string) (ordinary, special bool) {
	switch kind {
	case "[hat avatar]", "[hair avatar]", "[face avatar]", "[breast avatar]", "[coat avatar]", "[pants avatar]", "[waist avatar]", "[shoes avatar]":
		return true, false
	case "[skin avatar]", "[weapon avatar]", "[aurora avatar]":
		return false, true
	}
	return false, false
}

// Normalize returns removed emblem templates as individual owned materials.
// Unknown/private instance fields, clone identity and all unrelated bytes stay.
func (s *AvatarStandardizer) Normalize(item BagEquipment) (BagEquipment, []uint32, bool, error) {
	if item.AvatarStandardVersion >= AvatarStandardVersion || s == nil || s.Equipment == nil || item.Template == 0 {
		return item, nil, false, nil
	}
	d, err := s.Equipment.Definition(item.Template)
	if err != nil {
		return item, nil, false, nil
	}
	kind := d.Fields["[equipment type]"]
	if len(kind) == 0 {
		return item, nil, false, nil
	}
	ordinary, special := avatarStandardKind(kind[0].Text)
	if !ordinary && !special || !avatarStandardInteger(d.Fields, "[grade]", 3) || !avatarStandardInteger(d.Fields, "[rarity]", 2) {
		return item, nil, false, nil
	}
	if ordinary && !avatarStandardInteger(d.Fields, "[part set index]", 3) {
		return item, nil, false, nil
	}
	if special && len(d.Fields["[part set index]"]) != 0 {
		return item, nil, false, nil
	}
	if err := item.ValidateRecord(); err != nil {
		return item, nil, false, err
	}
	if len(item.AvatarOptions) > avatarSocketOptionsSize || len(item.AvatarOptions)%6 != 0 {
		return item, nil, false, fmt.Errorf("avatar %d has malformed emblem records", item.Template)
	}
	next := item
	next.Record = append([]byte(nil), item.Record...)
	next.AvatarSockets = nil
	next.Period = 0
	next.AvatarStandardVersion = AvatarStandardVersion
	var refund []uint32
	if special {
		next.Durability = 0
		next.AvatarOptions = nil
		for off := 0; off+6 <= len(item.AvatarOptions); off += 6 {
			if id := binary.LittleEndian.Uint32(item.AvatarOptions[off+2:]); id != 0 {
				refund = append(refund, id)
			}
		}
	} else {
		options, err := AvatarAbilityOptions(d.Fields["[avatar select ability]"])
		if err != nil {
			return item, nil, false, err
		}
		if cells := d.Fields["[ability case index]"]; len(cells) > 0 {
			if len(cells) != 1 || cells[0].Type != 0 || len(s.AbilityCases[cells[0].Value]) == 0 {
				return item, nil, false, fmt.Errorf("avatar %d ability case unavailable", item.Template)
			}
			options = s.AbilityCases[cells[0].Value]
		}
		if _, ok := options[item.Durability]; !ok {
			next.Durability = 0
		}
		next.AvatarOptions = s.Equipment.DefaultAvatarSockets(item.Template)
		// Keep matching original positions first, then relocate remaining
		// compatible emblems into free rare sockets, refunding only overflow.
		var pending []uint32
		for off := 0; off+6 <= len(item.AvatarOptions); off += 6 {
			id := binary.LittleEndian.Uint32(item.AvatarOptions[off+2:])
			if id == 0 {
				continue
			}
			mask := uint16(0)
			if s.Emblems != nil {
				mask = s.Emblems.Masks[id]
			}
			if mask != 0 && binary.LittleEndian.Uint16(next.AvatarOptions[off:])&mask != 0 {
				binary.LittleEndian.PutUint32(next.AvatarOptions[off+2:], id)
			} else {
				pending = append(pending, id)
			}
		}
		for _, id := range pending {
			mask := uint16(0)
			if s.Emblems != nil {
				mask = s.Emblems.Masks[id]
			}
			placed := false
			for off := 0; off+6 <= len(next.AvatarOptions); off += 6 {
				if mask != 0 && binary.LittleEndian.Uint16(next.AvatarOptions[off:])&mask != 0 && binary.LittleEndian.Uint32(next.AvatarOptions[off+2:]) == 0 {
					binary.LittleEndian.PutUint32(next.AvatarOptions[off+2:], id)
					placed = true
					break
				}
			}
			if !placed {
				refund = append(refund, id)
			}
		}
	}
	if len(next.Record) > 0 {
		binary.LittleEndian.PutUint16(next.Record[11:], next.Durability)
		clear(next.Record[56:60])
	}
	changed := next.Period != item.Period || next.Durability != item.Durability || next.AvatarStandardVersion != item.AvatarStandardVersion || !bytes.Equal(next.Record, item.Record) || !bytes.Equal(next.AvatarOptions, item.AvatarOptions) || !bytes.Equal(next.AvatarSockets, item.AvatarSockets)
	return next, refund, changed, nil
}
