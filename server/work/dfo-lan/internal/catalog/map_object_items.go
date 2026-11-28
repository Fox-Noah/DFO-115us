package catalog

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
	"reflect"
)

type MapObjectItemChoice struct {
	Template uint32
	Rate     uint32
}

// The DGN sample defines group, level (-1 means dungeon level), candidate
// count, then (template, chance) pairs. Prefer the selected maze's declaration.
// Some current legacy DGN files omit the ordinary maze's copy while repeating
// an identical material group in story mazes. Only unanimous groups may supply
// that missing common declaration; conflicting quest groups never leak across.
func MapObjectItemPools(d DungeonDefinition, maze byte) (map[int32][]MapObjectItemChoice, error) {
	cells := d.Script.Cells
	var selected []pvf.Token
	ordinal := -1
	active := true
	for _, c := range cells {
		if c.Type == 3 && c.Text == "[maze info]" {
			ordinal++
			active = ordinal == int(maze)
		}
		if active {
			selected = append(selected, c)
		}
	}
	out := map[int32][]MapObjectItemChoice{}
	common := map[int32][]MapObjectItemChoice{}
	ambiguous := map[int32]bool{}
	declarations := map[int32]int{}
	for scope, c := range [][]pvf.Token{sectionCells(cells, "[special passive object item]"), sectionCells(selected, "[special passive object item]")} {
		for i := 0; i < len(c); {
			if i+3 > len(c) || c[i].Type != 0 || c[i+1].Type != 0 || c[i+2].Type != 0 || c[i].Value < 0 || c[i+1].Value < -1 || c[i+2].Value < 0 || c[i+2].Value > 65535 {
				return nil, fmt.Errorf("%s: invalid special object item group at %d", d.Script.Path, i)
			}
			id, count := int32(c[i].Value), int(c[i+2].Value)
			i += 3
			if i+2*count > len(c) {
				return nil, fmt.Errorf("%s: truncated object item group", d.Script.Path)
			}
			var choices []MapObjectItemChoice
			for j := 0; j < count; j++ {
				if c[i].Type != 0 || c[i+1].Type != 0 || c[i].Value <= 0 || c[i+1].Value < 0 {
					return nil, fmt.Errorf("%s: invalid object item choice", d.Script.Path)
				}
				choices = append(choices, MapObjectItemChoice{uint32(c[i].Value), uint32(c[i+1].Value)})
				i += 2
			}
			if scope == 0 {
				declarations[id]++
			}
			if scope == 1 {
				out[id] = choices
			} else if prior, exists := common[id]; !exists {
				common[id] = choices
			} else if !reflect.DeepEqual(prior, choices) {
				ambiguous[id] = true
			}
		}
	}
	for id, choices := range common {
		if _, exists := out[id]; !exists && !ambiguous[id] && declarations[id] >= 2 {
			out[id] = choices
		}
	}
	return out, nil
}

type MapObjectItemSource struct {
	Index        byte
	Group, Rolls int32
}

// Native1471D3B4E assigns an item index once per placed object containing
// an [item] payload, independent of monsters, traps and unsuccessful rolls.
func ParseMapObjectItems(s ScriptRecord) ([]MapObjectItemSource, error) {
	c := sectionCells(s.Cells, "[special passive object]")
	hasItemPayload := false
	for _, cell := range c {
		hasItemPayload = hasItemPayload || cell.Type == 6 && cell.Text == "[item]"
	}
	if !hasItemPayload {
		return nil, nil
	}
	var out []MapObjectItemSource
	index := 0
	for i := 0; i < len(c); {
		if i+5 > len(c) {
			return nil, fmt.Errorf("%s: truncated special object", s.Path)
		}
		for j := 0; j < 5; j++ {
			if c[i+j].Type != 0 {
				return nil, fmt.Errorf("%s: invalid special object header", s.Path)
			}
		}
		count := int(c[i+4].Value)
		if count < 0 || count > 65535 {
			return nil, fmt.Errorf("%s: invalid object payload count", s.Path)
		}
		i += 5
		hasItem := false
		for j := 0; j < count; j++ {
			if i >= len(c) || c[i].Type != 6 {
				return nil, fmt.Errorf("%s: missing object payload type", s.Path)
			}
			kind := c[i].Text
			i++
			if kind == "[hellparty]" {
				for i < len(c) && !(c[i].Type == 6 && c[i].Text == "[/hellparty]") {
					i++
				}
				if i == len(c) {
					return nil, fmt.Errorf("%s: unterminated Hell object", s.Path)
				}
				i++
				continue
			}
			if i+5 > len(c) {
				return nil, fmt.Errorf("%s: truncated object payload", s.Path)
			}
			for k := 0; k < 5; k++ {
				if c[i+k].Type != 0 {
					return nil, fmt.Errorf("%s: invalid object payload", s.Path)
				}
			}
			if kind == "[item]" {
				if index > 255 {
					return nil, fmt.Errorf("%s: object item index exceeds native u8", s.Path)
				}
				hasItem = true
				out = append(out, MapObjectItemSource{byte(index), int32(c[i].Value), int32(c[i+1].Value)})
			}
			i += 5
		}
		if hasItem {
			index++
		}
	}
	return out, nil
}
