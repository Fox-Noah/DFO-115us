package inventory

import (
	"crypto/rand"
	"dfolan/internal/catalog/pvf"
	"encoding/binary"
	"fmt"
	"math/big"
	"sort"
)

// Dedicated pools bind to the item, including an item held by another job.
// Quality is drawn before axis and recipe so adding recipes cannot dilute it.
type BuffSwapEquipment struct {
	Group int32
	Count int
}
type BuffSwapOption struct {
	Target, Axis, Quality string
}
type BuffSwapCatalog struct {
	Equipment                   map[uint32]BuffSwapEquipment
	Options                     map[uint16]BuffSwapOption
	QualityWeights, AxisWeights map[string]uint32
}

func (c *CustomOptionCatalog) importBuffSwap(cells []pvf.Token) error {
	sections := optionSections(cells)
	b := &BuffSwapCatalog{Equipment: map[uint32]BuffSwapEquipment{}, Options: map[uint16]BuffSwapOption{}, QualityWeights: map[string]uint32{}, AxisWeights: map[string]uint32{}}
	for tag, dest := range map[string]map[string]uint32{"buff swap quality weight": b.QualityWeights, "buff swap axis weight": b.AxisWeights} {
		for _, row := range sections[tag] {
			if len(row) != 2 || row[0].Type != 6 || row[1].Type != 0 || row[1].Value <= 0 || dest[row[0].Text] != 0 {
				return fmt.Errorf("invalid %s", tag)
			}
			dest[row[0].Text] = uint32(row[1].Value)
		}
	}
	// An [option policy] row is id / job / growtypes / family and, in the
	// authored localcustomoptions.cos, a trailing category. The category is
	// optional here because the buff-swap COS omits it.
	for _, row := range sections["option policy"] {
		if (len(row) != 4 && len(row) != 5) || row[0].Type != 0 || row[0].Value <= 0 || row[0].Value > 65535 || row[1].Type != 6 || row[2].Type != 0 || row[3].Type != 6 {
			return fmt.Errorf("invalid buff swap family policy")
		}
		id := uint16(row[0].Value)
		if _, exists := c.Policies[id]; exists {
			// The authored tables list one policy row per family, and growth
			// rows repeat the same ids; a repeated id is only an error when the
			// payload disagrees with the entry already recorded.
			parsed := CustomOptionPolicy{Job: row[1].Text, Growtypes: uint32(row[2].Value), Family: row[3].Text}
			if c.Policies[id] == parsed {
				continue
			}
			return fmt.Errorf("duplicate buff swap policy %d", id)
		}
		c.Policies[id] = CustomOptionPolicy{Job: row[1].Text, Growtypes: uint32(row[2].Value), Family: row[3].Text}
	}
	if err := c.importGrowth(sections); err != nil {
		return err
	}
	for _, row := range sections["buff swap option"] {
		if len(row) != 4 || row[0].Type != 0 || row[0].Value <= 0 || row[0].Value > 65535 || row[1].Type != 6 || row[2].Type != 6 || row[3].Type != 6 {
			return fmt.Errorf("invalid buff swap option")
		}
		id := uint16(row[0].Value)
		option := BuffSwapOption{row[1].Text, row[2].Text, row[3].Text}
		if b.QualityWeights[option.Quality] == 0 || b.AxisWeights[option.Axis] == 0 {
			return fmt.Errorf("unknown buff swap axis/quality")
		}
		family := c.Policies[id].Family
		if family == "" || c.Growth.ByFamily[family] == nil {
			return fmt.Errorf("buff swap option missing family")
		}
		for _, variant := range c.Growth.ByFamily[family] {
			b.Options[variant] = option
		}
	}
	for _, row := range sections["buff swap equipment"] {
		if len(row) != 3 || row[0].Type != 0 || row[0].Value <= 0 || row[1].Type != 0 || row[2].Type != 0 || row[2].Value < 1 || row[2].Value > 4 {
			return fmt.Errorf("invalid buff swap equipment")
		}
		id := uint32(row[0].Value)
		if _, exists := b.Equipment[id]; exists {
			return fmt.Errorf("duplicate buff swap equipment %d", id)
		}
		group := row[1].Value
		if len(c.Groups[group]) == 0 {
			return fmt.Errorf("buff swap equipment missing group %d", group)
		}
		target := ""
		for _, choice := range c.Groups[group] {
			option, ok := b.Options[choice.ID]
			if !ok || target != "" && option.Target != target {
				return fmt.Errorf("buff swap group %d has wrong target", group)
			}
			target = option.Target
		}
		b.Equipment[id] = BuffSwapEquipment{group, int(row[2].Value)}
	}
	c.BuffSwap = b
	return nil
}

func buffSwapDraw(weights map[string]uint32) (string, error) {
	keys := make([]string, 0, len(weights))
	var total uint64
	for key, weight := range weights {
		if weight > 0 {
			keys = append(keys, key)
			total += uint64(weight)
		}
	}
	if total == 0 {
		return "", fmt.Errorf("empty buff swap draw")
	}
	sort.Strings(keys)
	r, err := rand.Int(rand.Reader, new(big.Int).SetUint64(total))
	if err != nil {
		return "", err
	}
	v := r.Uint64()
	for _, key := range keys {
		if v < uint64(weights[key]) {
			return key, nil
		}
		v -= uint64(weights[key])
	}
	return "", fmt.Errorf("buff swap draw failed")
}

func (c *CustomOptionCatalog) withBuffSwap(item BagEquipment, policy BuffSwapEquipment) (BagEquipment, error) {
	if err := item.ValidateRecord(); err != nil {
		return item, err
	}
	b := c.BuffSwap
	pool := c.Groups[policy.Group]
	allowed := map[string]bool{}
	for _, choice := range pool {
		allowed[c.Policies[choice.ID].Family] = true
	}
	row := EquipmentRow(item)
	var ids [6]uint16
	experiences := make([]uint16, 4)
	used := map[string]bool{}
	// Preserve only an exact target/axis family. Generic old instances migrate
	// once; existing valid dedicated families keep their strength and XP.
	for slot := 0; slot < policy.Count; slot++ {
		id := binary.LittleEndian.Uint16(row[CustomOptionOffset+slot*2:])
		option, ok := b.Options[id]
		if !ok || !allowed[c.Policies[id].Family] || used[option.Axis] {
			continue
		}
		ids[slot] = id
		used[option.Axis] = true
		if slot < len(item.CustomOptionExperience) {
			experiences[slot] = item.CustomOptionExperience[slot]
		} else {
			experiences[slot] = c.Growth.Thresholds[c.Growth.LevelByID[id]-1]
		}
	}
	for slot := 0; slot < policy.Count; slot++ {
		if ids[slot] != 0 {
			continue
		}
		quality, err := buffSwapDraw(b.QualityWeights)
		if err != nil {
			return item, err
		}
		axes := map[string]uint32{}
		for _, choice := range pool {
			o := b.Options[choice.ID]
			if o.Quality == quality && !used[o.Axis] {
				axes[o.Axis] = b.AxisWeights[o.Axis]
			}
		}
		axis, err := buffSwapDraw(axes)
		if err != nil {
			return item, err
		}
		var choices []CustomOptionChoice
		var total uint64
		for _, choice := range pool {
			o := b.Options[choice.ID]
			if o.Axis == axis && o.Quality == quality {
				choices = append(choices, choice)
				total += uint64(choice.Weight)
			}
		}
		r, err := rand.Int(rand.Reader, new(big.Int).SetUint64(total))
		if err != nil {
			return item, err
		}
		v := r.Uint64()
		for _, choice := range choices {
			if v < uint64(choice.Weight) {
				ids[slot] = choice.ID
				break
			}
			v -= uint64(choice.Weight)
		}
		used[axis] = true
	}
	for slot, id := range ids {
		binary.LittleEndian.PutUint16(row[CustomOptionOffset+slot*2:], id)
	}
	clear(row[CustomOptionExperienceOffset : CustomOptionExperienceOffset+8])
	item.Record = append([]byte(nil), row[:]...)
	item.CustomOptionsVersion = customOptionsVersion
	item.CustomOptionsTemplate = item.Template
	item.CustomOptionExperience = experiences
	return c.Growth.prepare(item, c.Policies)
}
