package loot

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
)

// The native profile has three team records, four members/elapsed slots each.
// These are wire capacities, not required counts of current PVF content.
const MineGroupCapacity = 3
const MineStageCapacity = 4

type BleedingMineGroup struct {
	WireGroup     uint32   `json:"wire_group"`
	Difficulty    string   `json:"difficulty"`
	Fame          []uint32 `json:"fame"`
	Dungeons      []uint32 `json:"dungeons"`
	StageBoxes    []uint32 `json:"stage_boxes"`
	GroupBox      uint32   `json:"group_box"`
	CombineChance uint32   `json:"combine_chance"`
}

func mineChildren(table *pvf.CTPTable, parent int, name string) []pvf.CTPRecord {
	var rows []pvf.CTPRecord
	for _, row := range table.Records {
		if row.Parent == parent && row.Name == name {
			rows = append(rows, row)
		}
	}
	return rows
}

func mineChildNumber(table *pvf.CTPTable, parent int, name string) (uint32, error) {
	rows := mineChildren(table, parent, name)
	if len(rows) != 1 {
		return 0, fmt.Errorf("ambiguous mine child %s", name)
	}
	values, err := mineNumbers(rows[0].Cells)
	if err != nil || len(values) != 1 {
		return 0, fmt.Errorf("invalid mine child %s", name)
	}
	return values[0], nil
}

func mineChildText(table *pvf.CTPTable, parent int, name string) (string, error) {
	rows := mineChildren(table, parent, name)
	if len(rows) != 1 || len(rows[0].Cells) != 1 || len(rows[0].Texts()) != 1 || rows[0].Texts()[0] == "" {
		return "", fmt.Errorf("invalid mine child %s", name)
	}
	return rows[0].Texts()[0], nil
}

// Import the first configured preset (the existing policy), publishing its
// actual index to the client. Difficulty order comes from slot declarations.
func importMineGroups(rules, rewards *pvf.CTPTable) ([]BleedingMineGroup, uint32, uint32, error) {
	parents := rules.RecordsOf("[bleeding mine dungeon slot info]")
	if len(parents) != 1 {
		return nil, 0, 0, fmt.Errorf("mine slot declarations missing/ambiguous")
	}
	slots := mineChildren(rules, parents[0].Index, "[dungeon slot info]")
	if len(slots) == 0 || len(slots) > MineGroupCapacity {
		return nil, 0, 0, fmt.Errorf("mine group count exceeds native profile capacity")
	}
	groups := make([]BleedingMineGroup, len(slots))
	byName := map[string]int{}
	byWire := map[uint32]int{}
	for i, slot := range slots {
		name, err := mineChildText(rules, slot.Index, "[difficulty]")
		if err != nil {
			return nil, 0, 0, err
		}
		if _, duplicate := byName[name]; duplicate {
			return nil, 0, 0, fmt.Errorf("duplicate mine difficulty %s", name)
		}
		byName[name] = i
		// These names identify the native group enum, rather than assigning new
		// wire identities when a slot declaration is reordered or removed.
		wire := map[string]uint32{"easy": 0, "medium": 1, "hard": 2}
		wireGroup, known := wire[name]
		if !known {
			return nil, 0, 0, fmt.Errorf("mine difficulty %s has no native wire group", name)
		}
		groups[i].WireGroup = wireGroup
		byWire[wireGroup] = i
		groups[i].Difficulty = name
		infos := mineChildren(rules, slot.Index, "[info]")
		if len(infos) == 0 || len(infos) > MineStageCapacity {
			return nil, 0, 0, fmt.Errorf("mine stage declaration exceeds native four-member capacity")
		}
		for _, info := range infos {
			fame, err := mineChildNumber(rules, info.Index, "[fame]")
			if err != nil {
				return nil, 0, 0, err
			}
			groups[i].Fame = append(groups[i].Fame, fame)
		}
		groups[i].Dungeons = make([]uint32, len(infos))
		groups[i].StageBoxes = make([]uint32, len(infos))
	}
	presets := rules.RecordsOf("[bleeding mine dungeon preset data]")
	if len(presets) == 0 {
		return nil, 0, 0, fmt.Errorf("mine source has no dungeon preset")
	}
	preset, err := mineChildNumber(rules, presets[0].Index, "[index]")
	if err != nil {
		return nil, 0, 0, err
	}
	for _, row := range mineChildren(rules, presets[0].Index, "[data]") {
		name, err := mineChildText(rules, row.Index, "[difficulty]")
		if err != nil {
			return nil, 0, 0, err
		}
		group, ok := byName[name]
		if !ok {
			return nil, 0, 0, fmt.Errorf("mine preset refers to unknown difficulty %s", name)
		}
		stage, err := mineChildNumber(rules, row.Index, "[sequence]")
		if err != nil || int(stage) >= len(groups[group].Dungeons) {
			return nil, 0, 0, fmt.Errorf("mine preset sequence exceeds declared member slots")
		}
		dungeon, err := mineChildNumber(rules, row.Index, "[dungeon index]")
		if err != nil || dungeon == 0 || groups[group].Dungeons[stage] != 0 {
			return nil, 0, 0, fmt.Errorf("mine preset dungeon missing/duplicate")
		}
		groups[group].Dungeons[stage] = dungeon
	}
	stageRows, err := mineColumn(rewards, "[dungeon clear reward]")
	if err != nil || len(stageRows) == 0 || len(stageRows)%2 != 0 {
		return nil, 0, 0, fmt.Errorf("invalid mine stage reward pairs")
	}
	for i := 0; i < len(stageRows); i += 2 {
		// The reward key addresses the native group*four-member slot array.
		wireGroup, stage := stageRows[i]/MineStageCapacity, stageRows[i]%MineStageCapacity
		group, known := byWire[wireGroup]
		if !known || int(stage) >= len(groups[group].StageBoxes) || stageRows[i+1] == 0 || groups[group].StageBoxes[stage] != 0 {
			return nil, 0, 0, fmt.Errorf("mine reward key %d is missing/duplicate/outside declared slots", stageRows[i])
		}
		groups[group].StageBoxes[stage] = stageRows[i+1]
	}
	groupRows := rules.RecordsOf("[monster piece by difficulty]")
	if len(groupRows) != 1 || len(groupRows[0].Cells)%2 != 0 {
		return nil, 0, 0, fmt.Errorf("invalid mine difficulty rewards")
	}
	for i := 0; i < len(groupRows[0].Cells); i += 2 {
		cell := groupRows[0].Cells[i]
		group, ok := byName[cell.Name]
		values, err := mineNumbers(groupRows[0].Cells[i+1 : i+2])
		if (cell.Kind != "name" && cell.Kind != "name_indexed") || !ok || err != nil || values[0] == 0 || groups[group].GroupBox != 0 {
			return nil, 0, 0, fmt.Errorf("invalid mine difficulty reward reference")
		}
		groups[group].GroupBox = values[0]
	}
	chances, err := mineColumn(rewards, "[give bind chance]")
	if err != nil || len(chances) != len(groups)*2 {
		return nil, 0, 0, fmt.Errorf("invalid mine bind chance pairs")
	}
	seen := map[uint32]bool{}
	for i := 0; i < len(chances); i += 2 {
		wireGroup := chances[i]
		group, known := byWire[wireGroup]
		if !known || seen[wireGroup] {
			return nil, 0, 0, fmt.Errorf("mine bind chance group unknown/duplicate")
		}
		groups[group].CombineChance = chances[i+1]
		seen[wireGroup] = true
	}
	for _, group := range groups {
		if group.GroupBox == 0 {
			return nil, 0, 0, fmt.Errorf("mine difficulty %s has no reward", group.Difficulty)
		}
		for stage, id := range group.Dungeons {
			if id == 0 || group.StageBoxes[stage] == 0 {
				return nil, 0, 0, fmt.Errorf("mine difficulty %s slot %d lacks dungeon/reward", group.Difficulty, stage)
			}
		}
	}
	revive, err := mineColumn(rules, "[revival use second]")
	if err != nil || len(revive) != 1 {
		return nil, 0, 0, fmt.Errorf("invalid mine revival cost")
	}
	return groups, preset, revive[0], nil
}

func (r *BleedingMineRewards) Group(group uint32) (*BleedingMineGroup, error) {
	if r != nil {
		for i := range r.Groups {
			if r.Groups[i].WireGroup == group {
				return &r.Groups[i], nil
			}
		}
	}
	return nil, fmt.Errorf("mine group %d is not declared by current PVF", group)
}

func (r *BleedingMineRewards) EarnCombine(current, group uint32) (uint32, error) {
	g, err := r.Group(group)
	if err != nil {
		return 0, err
	}
	// A lower current limit cannot erase previously persisted earned chances.
	if current >= r.Combine.Maximum {
		return current, nil
	}
	// Use a wider sum before the source maximum clamp.
	return uint32(min(uint64(r.Combine.Maximum), uint64(current)+uint64(g.CombineChance))), nil
}
