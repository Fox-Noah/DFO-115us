package catalog

import (
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"fmt"
)

const WorldEquipmentPath = "etc/localworldequipment.cos"

type WorldEquipment struct {
	ID     uint32 `json:"id"`
	Rarity int    `json:"rarity"`
	Level  int    `json:"level"`
	Kind   int    `json:"kind"`
	Themes uint32 `json:"themes"`
	Set    uint32 `json:"set"`
	Common bool   `json:"common"`
	Global bool   `json:"global"`
}
type WorldLootRegion struct {
	ID        uint32 `json:"id"`
	Name      string `json:"name"`
	Continent int    `json:"continent"`
	Theme     uint32 `json:"theme"`
	Kinds     []int  `json:"kinds"`
}
type WorldLootDungeon struct {
	ID        uint32   `json:"id"`
	Base      uint32   `json:"base"`
	Region    uint32   `json:"region"`
	Continent int      `json:"continent"`
	Theme     uint32   `json:"theme"`
	Focus     int      `json:"focus"`
	Items     []uint32 `json:"items"`
}
type WorldEquipmentPolicy struct {
	Version               int                `json:"version"`
	LevelCap              int                `json:"level_cap"`
	Weights               [][9]uint32        `json:"weights"`
	EquipmentChance       [4]uint32          `json:"equipment_chance"`
	CommonPercent         [4]uint32          `json:"common_equipment_percent"`
	CommonWeights         [2]uint32          `json:"common_weights"`
	DifficultyRarities    [5][]int           `json:"difficulty_rarities"`
	DifficultyRolls       [5]int             `json:"difficulty_rolls"`
	MonsterHighQualityBPS [9]uint32          `json:"monster_high_quality_bps"`
	AffinityBonus         [3]uint32          `json:"affinity_bonus"`
	Continents            [][]int            `json:"continents"`
	Regions               []WorldLootRegion  `json:"regions"`
	Dungeons              []WorldLootDungeon `json:"dungeons"`
	Equipment             []WorldEquipment   `json:"equipment"`
	GlobalPercent         uint32             `json:"global_percent"`
	ArchivedEquipmentIDs  []uint32           `json:"archived_equipment_ids,omitempty"`
	dungeonIndex          map[uint32]WorldLootDungeon
	regionIndex           map[uint32]WorldLootRegion
	featuredIndex         map[uint32]map[uint32]bool
	archivedIndex         map[uint32]bool
}

func ReadWorldEquipmentPolicy(a pvf.Reader) (*WorldEquipmentPolicy, error) {
	if _, ok := a.FindFile(WorldEquipmentPath); !ok {
		return nil, nil
	}
	script, err := ResolveScript(a, WorldEquipmentPath)
	if err != nil {
		return nil, err
	}
	cells := sectionCells(script.Cells, "[explain]")
	if len(cells) != 1 || cells[0].Type != 6 {
		return nil, fmt.Errorf("world equipment policy requires one JSON string")
	}
	var p WorldEquipmentPolicy
	if err = json.Unmarshal([]byte(cells[0].Text), &p); err != nil {
		return nil, fmt.Errorf("world equipment policy: %w", err)
	}
	return NewWorldEquipmentPolicy(p)
}
func NewWorldEquipmentPolicy(p WorldEquipmentPolicy) (*WorldEquipmentPolicy, error) {
	if p.Version != 3 || p.LevelCap < 1 || len(p.Weights) != p.LevelCap {
		return nil, fmt.Errorf("invalid world equipment levels")
	}
	for _, row := range p.Weights {
		var sum uint32
		for _, n := range row {
			sum += n
		}
		if sum != 10000 {
			return nil, fmt.Errorf("world equipment quality weights must total 10000")
		}
	}
	p.dungeonIndex = make(map[uint32]WorldLootDungeon, len(p.Dungeons))
	p.regionIndex = make(map[uint32]WorldLootRegion, len(p.Regions))
	p.featuredIndex = make(map[uint32]map[uint32]bool, len(p.Dungeons))
	p.archivedIndex = make(map[uint32]bool, len(p.ArchivedEquipmentIDs))
	for _, id := range p.ArchivedEquipmentIDs {
		p.archivedIndex[id] = true
	}
	for _, r := range p.Regions {
		p.regionIndex[r.ID] = r
	}
	for _, d := range p.Dungeons {
		if _, ok := p.regionIndex[d.Region]; !ok || d.Continent < 0 || d.Continent >= len(p.Continents) {
			return nil, fmt.Errorf("world dungeon %d missing region", d.ID)
		}
		p.dungeonIndex[d.ID] = d
		p.featuredIndex[d.ID] = make(map[uint32]bool, len(d.Items))
		for _, id := range d.Items {
			p.featuredIndex[d.ID][id] = true
		}
	}
	return &p, nil
}

// AcquisitionArchived affects new awards only; equipment definitions and
// existing instances remain available to their ordinary readers.
func (p *WorldEquipmentPolicy) AcquisitionArchived(id uint32) bool {
	return p != nil && p.archivedIndex[id]
}

func (p *WorldEquipmentPolicy) Dungeon(id uint32) (WorldLootDungeon, bool) {
	if p == nil {
		return WorldLootDungeon{}, false
	}
	d, ok := p.dungeonIndex[id]
	return d, ok
}
func (p *WorldEquipmentPolicy) QualityWeights(level int, difficulty byte) [9]uint32 {
	if level > p.LevelCap {
		level = p.LevelCap
	}
	if level < 1 {
		level = 1
	}
	if difficulty > 4 {
		difficulty = 4
	}
	row := p.Weights[level-1]
	var out [9]uint32
	fallback := p.DifficultyRarities[difficulty][0]
	remaining := uint32(10000)
	for _, r := range p.DifficultyRarities[difficulty] {
		out[r] = row[r]
		remaining -= row[r]
		if r < fallback {
			fallback = r
		}
	}
	// Filtering a difficulty must not renormalize the surviving rare tiers.
	// Return locked tiers' budget to the lowest allowed quality instead.
	out[fallback] += remaining
	return out
}

// Monster rolls use the existing level unlocks with their own per-roll rates.
// Free cards continue to use QualityWeights directly.
func (p *WorldEquipmentPolicy) MonsterQualityWeights(quality [9]uint32) [9]uint32 {
	for _, rarity := range [...]int{4, 7, 8} {
		if quality[rarity] == 0 || p.MonsterHighQualityBPS[rarity] == 0 {
			continue
		}
		quality[2] += quality[rarity]
		quality[rarity] = p.MonsterHighQualityBPS[rarity]
		quality[2] -= quality[rarity]
	}
	return quality
}
func hasWorldKind(kinds []int, kind int) bool {
	for _, k := range kinds {
		if k == kind {
			return true
		}
	}
	return false
}
func (p *WorldEquipmentPolicy) Affinity(d WorldLootDungeon, item WorldEquipment) uint32 {
	if item.Common {
		return 1
	}
	r := p.regionIndex[d.Region]
	weight := uint32(1)
	if hasWorldKind(p.Continents[d.Continent], item.Kind) {
		weight += p.AffinityBonus[0]
	}
	if item.Themes&r.Theme != 0 || hasWorldKind(r.Kinds, item.Kind) {
		weight += p.AffinityBonus[1]
	}
	if item.Themes&d.Theme != 0 || item.Kind == d.Focus {
		weight += p.AffinityBonus[2]
	}
	return weight
}
func (p *WorldEquipmentPolicy) Featured(d WorldLootDungeon, id uint32) bool {
	return p.featuredIndex[d.ID][id]
}
func (p *WorldEquipmentPolicy) InPool(d WorldLootDungeon, item WorldEquipment) bool {
	return item.Global
}
func (p *WorldEquipmentPolicy) BindDungeons(c *DungeonCatalog) {
	if p == nil {
		return
	}
	for id := range p.dungeonIndex {
		if d, ok := c.Dungeons[id]; ok {
			d.WorldEquipment = true
			c.Dungeons[id] = d
		}
	}
}
