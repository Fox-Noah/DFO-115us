package catalog

import (
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"fmt"
	"os"
)

const OdysseyGrowthPath = "contents/2026/aradodyssey/etc/aradodyssey.etc"

// ImportOdysseyGrowth follows gift and graduation references from the native
// definition. Creation rewards follow the same ETC and native item references.
func ImportOdysseyGrowth(a pvf.Reader, index ItemIndex) (*OdysseyGrowth, error) {
	if a == nil {
		return nil, fmt.Errorf("Odyssey growth source mismatch")
	}
	definition, err := ReadScript(a, OdysseyGrowthPath)
	if err != nil {
		return nil, err
	}
	c := OdysseyGrowth{Source: a.Snapshot().Checksum, Definition: definition, Items: map[uint32]ScriptRecord{}}
	ids := map[uint32]bool{}
	rewards := sectionCells(definition.Cells, "[reward info]")
	if !hasToken(definition.Cells, "[reward info]") || len(rewards)%2 != 0 {
		return nil, fmt.Errorf("invalid Odyssey reward references")
	}
	for i := 1; i < len(rewards); i += 2 {
		if rewards[i].Type != 0 || rewards[i].Value <= 0 {
			return nil, fmt.Errorf("invalid Odyssey gift reference")
		}
		ids[uint32(rewards[i].Value)] = true
	}
	graduate, err := sectionRewardTemplate(definition.Cells, "[complete reward info]")
	if err != nil {
		return nil, err
	}
	ids[graduate] = true
	for id := range ids {
		entry, ok := index.Items[id]
		if !ok || (entry.Kind != "stackable" && !(id == graduate && entry.Kind == "equipment")) {
			return nil, fmt.Errorf("missing or unsupported Odyssey reward binding %d", id)
		}
		script, err := ReadScript(a, entry.Path)
		if err != nil {
			return nil, err
		}
		c.Items[id] = script
	}
	c.Creation, err = ImportOdysseyCreateRewards(a, index, definition)
	if err != nil {
		return nil, err
	}
	growth, err := NewOdysseyGrowth(c)
	if err != nil {
		return nil, err
	}
	dungeons, err := odysseyNativeIDs(a, "list/dungeon.lst")
	if err != nil {
		return nil, err
	}
	for id := range growth.EntryLevels {
		if !dungeons[id] {
			return nil, fmt.Errorf("Odyssey growth missing dungeon reference %d", id)
		}
	}
	quests, err := odysseyNativeIDs(a, "list/quest.lst")
	if err != nil {
		return nil, err
	}
	if err = validateOdysseyActiveQuestBindings(growth.Quests, quests); err != nil {
		return nil, err
	}
	return growth, nil
}

type OdysseyWeaponChoices struct {
	Item       LootItem     `json:"-"`
	Definition ScriptRecord `json:"definition"`
	Source     string       `json:"source"`
	Template   uint32       `json:"template"`
	Categories []struct {
		Category [2]byte  `json:"category"`
		Items    []uint32 `json:"items"`
	} `json:"categories"`
}

func ValidateOdysseyWeaponChoices(c OdysseyWeaponChoices) (OdysseyWeaponChoices, error) {
	if c.Template == 0 || len(c.Categories) == 0 {
		return c, fmt.Errorf("invalid Odyssey weapon source")
	}
	seen := map[[2]byte]bool{}
	choices := 0
	for _, row := range c.Categories {
		if seen[row.Category] {
			return c, fmt.Errorf("invalid Odyssey weapon category")
		}
		seen[row.Category] = true
		ids := map[uint32]bool{}
		for _, id := range row.Items {
			if id == 0 || ids[id] {
				return c, fmt.Errorf("invalid Odyssey weapon choice")
			}
			ids[id] = true
			choices++
		}
	}
	if choices == 0 {
		return c, fmt.Errorf("empty Odyssey weapon choices")
	}
	return c, nil
}

func LoadOdysseyWeaponChoices(path string) (OdysseyWeaponChoices, error) {
	var c OdysseyWeaponChoices
	raw, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, err
	}
	return ValidateOdysseyWeaponChoices(c)
}

func ImportOdysseyWeaponChoices(a pvf.Reader, index ItemIndex) (OdysseyWeaponChoices, error) {
	var c OdysseyWeaponChoices
	if a == nil {
		return c, fmt.Errorf("Odyssey weapon source mismatch")
	}
	definition, err := ReadScript(a, OdysseyGrowthPath)
	if err != nil {
		return c, err
	}
	creation, err := ImportOdysseyCreateRewards(a, index, definition)
	if err != nil {
		return c, err
	}
	script := creation.Items.Items[creation.Weapon.Template].Script
	c.Source, c.Template, c.Definition = a.Snapshot().Checksum, creation.Weapon.Template, script
	c.Item = creation.Items.Items[c.Template]
	categories, fixed := ParseSelectionCells(script.Cells)
	if fixed {
		return c, fmt.Errorf("Odyssey creation box has fixed rewards")
	}
	for _, category := range categories {
		row := struct {
			Category [2]byte  `json:"category"`
			Items    []uint32 `json:"items"`
		}{Category: category.Category}
		for _, item := range category.Items {
			if item.Template == 0 || item.Count != 1 {
				return c, fmt.Errorf("invalid Odyssey weapon choice count")
			}
			definition, ok := index.Items[item.Template]
			if !ok || definition.Kind != "equipment" {
				return c, fmt.Errorf("Odyssey weapon choice %d missing equipment", item.Template)
			}
			row.Items = append(row.Items, item.Template)
		}
		c.Categories = append(c.Categories, row)
	}
	if len(c.Categories) == 0 {
		return c, fmt.Errorf("empty native Odyssey weapon choices")
	}
	return ValidateOdysseyWeaponChoices(c)
}

// ImportStackableItem projects a source template for a specific reward table.
// Weight remains zero: these templates do not enter the ordinary random pool.
func ImportStackableItem(a pvf.Reader, entry ItemIndexEntry) (LootItem, error) {
	var item LootItem
	if a == nil || entry.ID == 0 || entry.Kind != "stackable" {
		return item, fmt.Errorf("invalid reward stackable")
	}
	script, err := ReadScript(a, entry.Path)
	if err != nil {
		return item, err
	}
	grade, ok := lootInt(script.Cells, "[grade]")
	if !ok {
		return item, fmt.Errorf("missing reward grade %d", entry.ID)
	}
	rarity, ok := lootInt(script.Cells, "[rarity]")
	if !ok {
		return item, fmt.Errorf("missing reward rarity %d", entry.ID)
	}
	return LootItem{ID: entry.ID, Kind: entry.Kind, Grade: grade, Rarity: rarity, StackableType: entry.StackableType, StackLimit: entry.StackLimit, Script: script}, nil
}

// Clear/removal IDs and show hints remain source declarations, including
// inactive IDs. Only branch quests that must stay reachable require a current
// index binding; offering and accepting quests use current definitions.
func validateOdysseyActiveQuestBindings(q *OdysseyQuests, ids map[uint32]bool) error {
	if q == nil {
		return fmt.Errorf("missing Odyssey quest tables")
	}

	for _, row := range q.Branches {
		if !ids[row.Quest] {
			return fmt.Errorf("Odyssey branch quest %d missing current binding", row.Quest)
		}
	}
	return nil
}
