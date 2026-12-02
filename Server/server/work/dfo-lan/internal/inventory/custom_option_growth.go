package inventory

import (
	"bytes"
	"dfolan/internal/catalog/pvf"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
)

// The 115US record stores one u64 at +140 (native instance +252).
// Four-slot equipment keeps its four u16 within-level progresses. Authored
// six-slot epics use six normalized 10-bit display progresses plus a 4-bit tag.
// Cumulative XP stays exact in CustomOptionExperience; this is display-only.
const CustomOptionExperienceOffset = 140

const customOptionGrowthVersion = 3

type missingCustomOptionGrowthLevel uint16

func (id missingCustomOptionGrowthLevel) Error() string {
	return fmt.Sprintf("custom option %d has no growth level", uint16(id))
}

var legacyCustomOptionThresholds = [...]uint16{0, 100, 250, 450, 700, 1000, 1400, 1900, 2500, 3200, 4000, 5000, 6200, 7600, 9200}

type CustomOptionGrowth struct {
	EquipmentSlots                        map[uint32]int
	Thresholds                            []uint16
	ByFamily                              map[string][]uint16
	LevelByID                             map[uint16]int
	ClearExperience, DifficultyExperience uint32
	LegacyAliases                         map[uint16]uint16
	SoulExperience                        map[uint32]uint32
}

func (c *CustomOptionCatalog) importGrowth(sections map[string][][]pvf.Token) error {
	rows := sections["custom growth thresholds"]
	if len(rows) == 0 {
		return nil
	}
	// The live schedule carries 25 thresholds (levels 1..25). A 15-entry
	// schedule is still accepted so an older COS load keeps working.
	if len(rows) != 1 || (len(rows[0]) != 25 && len(rows[0]) != 15) {
		return fmt.Errorf("custom growth needs 25 thresholds")
	}
	g := &CustomOptionGrowth{ByFamily: map[string][]uint16{}, LevelByID: map[uint16]int{}, LegacyAliases: map[uint16]uint16{}, SoulExperience: map[uint32]uint32{}}
	g.EquipmentSlots = c.EquipmentSlots
	for i, t := range rows[0] {
		if t.Type != 0 || t.Value < 0 || t.Value > 65535 || i == 0 && t.Value != 0 ||
			i > 0 && t.Value <= int32(g.Thresholds[i-1]) {
			return fmt.Errorf("invalid custom growth threshold")
		}
		g.Thresholds = append(g.Thresholds, uint16(t.Value))
	}
	// One family row is the family name plus its per-level option ids. Different
	// COS files may carry fewer levels than the shared schedule (the buff-swap
	// table stops at 15), so the width is checked against the row itself rather
	// than the global level count.
	for _, row := range sections["option growth family"] {
		if len(row) < 2 || len(row) > len(g.Thresholds)+1 || row[0].Type != 6 {
			return fmt.Errorf("invalid custom growth family")
		}
		family := row[0].Text
		if g.ByFamily[family] != nil {
			return fmt.Errorf("duplicate custom growth family")
		}
		canonical := uint16(row[1].Value)
		p, ok := c.Policies[canonical]
		if !ok || p.Family != family {
			return fmt.Errorf("custom growth has no family policy")
		}
		for i, t := range row[1:] {
			if t.Type != 0 || t.Value <= 0 || t.Value > 65535 || g.LevelByID[uint16(t.Value)] != 0 {
				return fmt.Errorf("invalid custom growth variant")
			}
			id := uint16(t.Value)
			g.ByFamily[family] = append(g.ByFamily[family], id)
			g.LevelByID[id] = i + 1
			c.Policies[id] = p
		}
	}
	award := sections["custom growth clear experience"]
	if len(award) != 1 || len(award[0]) != 2 || award[0][0].Type != 0 || award[0][1].Type != 0 ||
		award[0][0].Value <= 0 || award[0][1].Value < 0 {
		return fmt.Errorf("invalid custom growth clear experience")
	}
	g.ClearExperience = uint32(award[0][0].Value)
	g.DifficultyExperience = uint32(award[0][1].Value)
	if old := c.Growth; old != nil {
		if len(old.Thresholds) != len(g.Thresholds) || old.ClearExperience != g.ClearExperience || old.DifficultyExperience != g.DifficultyExperience {
			return fmt.Errorf("incompatible custom growth schedule")
		}
		for i, threshold := range old.Thresholds {
			if threshold != g.Thresholds[i] {
				return fmt.Errorf("incompatible custom growth thresholds")
			}
		}
		for family, ids := range old.ByFamily {
			if g.ByFamily[family] != nil {
				return fmt.Errorf("duplicate merged custom growth family %s", family)
			}
			g.ByFamily[family] = ids
		}
		for id, level := range old.LevelByID {
			if g.LevelByID[id] != 0 {
				return fmt.Errorf("duplicate merged custom growth option %d", id)
			}
			g.LevelByID[id] = level
		}
		for id, replacement := range old.LegacyAliases {
			g.LegacyAliases[id] = replacement
		}
		for id, amount := range old.SoulExperience {
			g.SoulExperience[id] = amount
		}
	}
	for _, row := range sections["custom growth legacy alias"] {
		if len(row) != 2 || row[0].Type != 0 || row[1].Type != 0 || row[0].Value <= 0 || row[0].Value > 65535 || row[1].Value <= 0 || row[1].Value > 65535 {
			return fmt.Errorf("invalid custom growth legacy alias")
		}
		from, to := uint16(row[0].Value), uint16(row[1].Value)
		if g.LevelByID[from] != 0 || g.LevelByID[to] == 0 {
			return fmt.Errorf("custom growth legacy alias conflicts with live identity")
		}
		g.LegacyAliases[from] = to
	}
	for _, row := range sections["custom growth soul experience"] {
		if len(row) != 2 || row[0].Type != 0 || row[1].Type != 0 || row[0].Value <= 0 || row[1].Value <= 0 || row[1].Value > 65535 {
			return fmt.Errorf("invalid custom growth soul experience")
		}
		g.SoulExperience[CanonicalMaterialTemplate(uint32(row[0].Value))] = uint32(row[1].Value)
	}
	c.Growth = g
	return nil
}

func (g *CustomOptionGrowth) Level(exp uint16) int {
	level := 1
	for level < len(g.Thresholds) && exp >= g.Thresholds[level] {
		level++
	}
	return level
}

func (g *CustomOptionGrowth) familyMaximum(family string) (uint16, error) {
	ids := g.ByFamily[family]
	if len(ids) == 0 || len(ids) > len(g.Thresholds) {
		return 0, fmt.Errorf("custom option family %s has no growth schedule", family)
	}
	return g.Thresholds[len(ids)-1], nil
}

func (g *CustomOptionGrowth) prepare(item BagEquipment, policies map[uint16]CustomOptionPolicy) (BagEquipment, error) {
	row := EquipmentRow(item)
	count := 4
	if g.EquipmentSlots[item.Template] == 6 {
		count = 6
	}
	experiences := make([]uint16, count)
	copy(experiences, item.CustomOptionExperience)
	migrate := item.CustomOptionGrowthVersion < customOptionGrowthVersion
	for slot := 0; slot < count; slot++ {
		id := binary.LittleEndian.Uint16(row[CustomOptionOffset+slot*2:])
		// A retired identity is replaced even on equipment already using v3 XP.
		// XP conversion remains governed by migrate below; aliases keep its level.
		if g.LegacyAliases[id] != 0 {
			id = g.LegacyAliases[id]
			binary.LittleEndian.PutUint16(row[CustomOptionOffset+slot*2:], id)
		}
		if id == 0 {
			experiences[slot] = 0
			continue
		}
		oldLevel := g.LevelByID[id]
		if oldLevel == 0 {
			return item, missingCustomOptionGrowthLevel(id)
		}
		family := policies[id].Family
		maximum, err := g.familyMaximum(family)
		if err != nil {
			return item, err
		}
		if len(item.CustomOptionExperience) <= slot {
			// The old ID is retained at its exact original strength anchor.
			experiences[slot] = g.Thresholds[oldLevel-1]
		} else if migrate && len(g.Thresholds) > len(legacyCustomOptionThresholds) && oldLevel <= len(legacyCustomOptionThresholds) {
			// Stable option IDs own the existing level. Preserve progress within
			// that level instead of interpreting old cumulative XP on the new curve.
			base := uint32(g.Thresholds[oldLevel-1])
			if oldLevel < len(g.ByFamily[family]) && oldLevel < len(legacyCustomOptionThresholds) {
				oldBase := uint32(legacyCustomOptionThresholds[oldLevel-1])
				oldWidth := uint32(legacyCustomOptionThresholds[oldLevel]) - oldBase
				progress := uint32(0)
				if uint32(experiences[slot]) > oldBase {
					progress = uint32(experiences[slot]) - oldBase
				}
				if progress >= oldWidth {
					progress = oldWidth - 1
				}
				base += progress * uint32(g.Thresholds[oldLevel]-g.Thresholds[oldLevel-1]) / oldWidth
			}
			experiences[slot] = uint16(base)
		}
		if experiences[slot] > maximum {
			experiences[slot] = maximum
		}
		level := g.Level(experiences[slot])
		binary.LittleEndian.PutUint16(row[CustomOptionOffset+slot*2:], g.ByFamily[family][level-1])
	}
	if count == 6 {
		packed := uint64(0xa) << 60
		for slot, exp := range experiences {
			level := g.Level(exp)
			if level == len(g.Thresholds) {
				continue
			}
			width := uint64(g.Thresholds[level] - g.Thresholds[level-1])
			progress := uint64(exp - g.Thresholds[level-1])
			fraction := (progress*1024 + width - 1) / width
			if fraction > 1023 {
				fraction = 1023
			}
			packed |= fraction << (slot * 10)
		}
		binary.LittleEndian.PutUint64(row[CustomOptionExperienceOffset:], packed)
	} else {
		for slot, exp := range experiences {
			progress := exp - g.Thresholds[g.Level(exp)-1]
			binary.LittleEndian.PutUint16(row[CustomOptionExperienceOffset+slot*2:], progress)
		}
	}
	item.Record = append([]byte(nil), row[:]...)
	item.CustomOptionExperience = experiences
	item.CustomOptionGrowthVersion = customOptionGrowthVersion
	return item, nil
}

// AwardEquippedCustomOptionExperience adds gain custom-option experience to every
// worn item that carries options. The caller derives gain from the dungeon
// (see DungeonClearGrowth) rather than a flat per-clear constant.
func AwardEquippedCustomOptionExperience(state json.RawMessage, gain uint32) (json.RawMessage, uint32, error) {
	if customGrowthSource == nil {
		return state, 0, nil
	}
	b, err := ReadBag(state)
	if err != nil {
		return nil, 0, err
	}
	var total uint32
	changed := false
	b.Worn = append([]BagEquipment(nil), b.Worn...)
	for i, item := range b.Worn {
		next, gained, err := customGrowthSource(item, gain)
		if err != nil {
			var missing missingCustomOptionGrowthLevel
			if !errors.As(err, &missing) {
				return nil, 0, err
			}
			// An old or unregistered option must not roll back the entire
			// dungeon clear. Keep this item intact for explicit save repair.
			log.Printf("dungeon clear skipped equipment option growth: template=%d slot=%d: %v", item.Template, item.Slot, missing)
			continue
		}
		b.Worn[i] = next
		total += gained
		changed = changed || item.CustomOptionGrowthVersion != next.CustomOptionGrowthVersion || !bytes.Equal(item.Record, next.Record)
	}
	if total == 0 && !changed {
		return state, 0, nil
	}
	state, err = SaveBag(state, b)
	return state, total, err
}

var customGrowthSource func(BagEquipment, uint32) (BagEquipment, uint32, error)

func SetCustomGrowthSource(c *CustomOptionCatalog) {
	if c == nil {
		customGrowthSource = nil
		return
	}
	customGrowthSource = func(item BagEquipment, gain uint32) (BagEquipment, uint32, error) {
		if c.Growth == nil || item.CustomOptionsVersion != customOptionsVersion {
			return item, 0, nil
		}
		return c.Growth.Award(item, c.Policies, gain)
	}
}

// DungeonClearGrowth is the 2026-10-31 formula: experience scales with the
// dungeon level square and the difficulty, so leveling naturally follows the
// player through the story instead of a flat per-clear constant.
//
//	gain = dungeonLevel^1.85 / 100 * difficultyFactor
//
// with difficulty factors 普通1.0 / 冒险1.15 / 勇士1.35 / 王者1.6 / 噩梦2.0.
func DungeonClearGrowth(dungeonLevel int, difficulty byte) uint32 {
	if dungeonLevel < 1 {
		dungeonLevel = 1
	}
	if dungeonLevel > 200 {
		dungeonLevel = 200
	}
	factor := [5]float64{1.0, 1.15, 1.35, 1.6, 2.0}
	f := 1.0
	if int(difficulty) < len(factor) {
		f = factor[difficulty]
	}
	gain := math.Pow(float64(dungeonLevel), 1.85) / 100.0 * f
	if gain < 1 {
		return 1
	}
	if gain > 60000 {
		return 60000
	}
	return uint32(math.Round(gain))
}

func (g *CustomOptionGrowth) Award(item BagEquipment, policies map[uint16]CustomOptionPolicy, gain uint32) (BagEquipment, uint32, error) {
	item, err := g.prepare(item, policies)
	if err != nil {
		return item, 0, err
	}
	var total uint32
	amounts := append([]uint16(nil), item.CustomOptionExperience...)
	row := EquipmentRow(item)
	for slot, exp := range amounts {
		id := binary.LittleEndian.Uint16(row[CustomOptionOffset+slot*2:])
		if id == 0 {
			continue
		}
		limit, err := g.familyMaximum(policies[id].Family)
		if err != nil {
			return item, 0, err
		}
		maximum := uint32(limit)
		next := uint32(exp) + gain
		if next > maximum {
			next = maximum
		}
		amounts[slot] = uint16(next)
		total += next - uint32(exp)
	}
	item.CustomOptionExperience = amounts
	item, err = g.prepare(item, policies)
	return item, total, err
}
