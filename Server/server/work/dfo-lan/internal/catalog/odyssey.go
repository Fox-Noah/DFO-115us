package catalog

import (
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"fmt"
	"os"
)

// OdysseySource records the current archive for consumers sharing this runtime.
// It is provenance, not the stable save schema identity or a historical content gate.
var OdysseySource = "7ef2db59331f7e5b18b2f250b8b907526bf2c94b17a7312036cf599644d88e80"

// SetOdysseySource 把奥德赛源身份切到当次实际内层 checksum。
// Only valid digest metadata updates this runtime provenance.
func SetOdysseySource(checksum string) {
	if len(checksum) != 64 {
		return
	}
	for i := 0; i < len(checksum); i++ {
		c := checksum[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return
		}
	}
	OdysseySource = checksum
}

// OdysseyGraduateRewardTemplate identifies the historical fixture only.
// Runtime rewards are read from [complete reward info] [reward].
const OdysseyGraduateRewardTemplate uint32 = 10420561

type OdysseyGrowth struct {
	Creation     *OdysseyCreateRewards   `json:"-"`
	LevelActions map[byte][]string       `json:"-"`
	Source       string                  `json:"source"`
	Definition   ScriptRecord            `json:"definition"`
	Items        map[uint32]ScriptRecord `json:"items"`
	ClearLevels  map[uint32]byte         `json:"-"`
	EntryLevels  map[uint32]byte         `json:"-"`
	Gifts        map[byte]uint32         `json:"-"`
	// Quests mirrors the [quest clear]/[remove clear quest]/[show quest]/
	// [branch quest] tables of the same .etc file (graduation mainline plan).
	Quests *OdysseyQuests `json:"-"`
	// GraduateReward is the [complete reward info] [reward] template: the
	// booster box granted once a character graduates (P3 subitem 8).
	GraduateReward uint32 `json:"-"`
}

func LoadOdysseyGrowth(path string) (*OdysseyGrowth, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var r OdysseyGrowth
	if e = json.Unmarshal(b, &r); e != nil {
		return nil, e
	}
	return NewOdysseyGrowth(r)
}

// NewOdysseyGrowth shares validation and runtime index construction across native and JSON sources.
func NewOdysseyGrowth(r OdysseyGrowth) (*OdysseyGrowth, error) {
	r.ClearLevels = map[uint32]byte{}
	r.EntryLevels = map[uint32]byte{}
	r.Gifts = map[byte]uint32{}
	for _, name := range []string{"[grow up level on dungeon clear]", "[dungeon list by level]", "[reward info]"} {
		c := sectionCells(r.Definition.Cells, name)
		if len(c)%2 != 0 || (len(c) == 0 && (name != "[reward info]" || !hasToken(r.Definition.Cells, name))) {
			return nil, fmt.Errorf("invalid Odyssey table %s", name)
		}
		for i := 0; i < len(c); i += 2 {
			a, b := c[i], c[i+1]
			if a.Type != 0 || b.Type != 0 || a.Value <= 0 || b.Value <= 0 {
				return nil, fmt.Errorf("invalid Odyssey pair")
			}
			if name == "[grow up level on dungeon clear]" {
				if b.Value > 255 || r.ClearLevels[uint32(a.Value)] != 0 {
					return nil, fmt.Errorf("invalid clear level")
				}
				r.ClearLevels[uint32(a.Value)] = byte(b.Value)
			} else {
				if a.Value > 255 {
					return nil, fmt.Errorf("invalid reward/entry level")
				}
				if name == "[reward info]" {
					if r.Gifts[byte(a.Value)] != 0 {
						return nil, fmt.Errorf("duplicate gift level")
					}
					r.Gifts[byte(a.Value)] = uint32(b.Value)
				} else {
					if r.EntryLevels[uint32(b.Value)] != 0 {
						return nil, fmt.Errorf("duplicate dungeon")
					}
					r.EntryLevels[uint32(b.Value)] = byte(a.Value)
				}
			}
		}
	}
	if len(r.ClearLevels) != len(r.EntryLevels) {
		return nil, fmt.Errorf("incomplete Odyssey tables")
	}
	for id, target := range r.ClearLevels {
		if r.EntryLevels[id] == 0 || target <= r.EntryLevels[id] {
			return nil, fmt.Errorf("invalid Odyssey level progression")
		}
	}
	for _, id := range r.Gifts {
		if _, ok := r.Items[id]; !ok {
			return nil, fmt.Errorf("missing Odyssey gift script")
		}
	}
	// Graduation reward: the [complete reward info] [reward] template must be
	// a currently indexed reward script; inventory consumers validate actual kind.
	graduate, e := sectionRewardTemplate(r.Definition.Cells, "[complete reward info]")
	if e != nil {
		return nil, e
	}
	r.GraduateReward = graduate
	_, ok := r.Items[graduate]
	if !ok {
		return nil, fmt.Errorf("missing Odyssey graduation reward script %d", graduate)
	}

	// Quest tables retain the current declared graduation plan.
	r.Quests, e = loadOdysseyQuests(r.Definition.Cells)
	if e != nil {
		return nil, e
	}
	r.LevelActions, e = ParseOdysseyLevelActions(r.Definition.Cells)
	if e != nil {
		return nil, e
	}
	return &r, nil
}

// sectionRewardTemplate extracts the template id that follows the [reward]
// tag inside the named section.
func sectionRewardTemplate(cells []pvf.Token, name string) (uint32, error) {
	start, end, ok := findSectionBounds(cells, name)
	if !ok {
		return 0, fmt.Errorf("missing Odyssey section %s", name)
	}
	for i := start + 1; i < end; i++ {
		if cells[i].Type == 3 && cells[i].Text == "[reward]" {
			if i+1 >= end || cells[i+1].Type != 0 || cells[i+1].Value <= 0 {
				return 0, fmt.Errorf("invalid [reward] inside %s", name)
			}
			return uint32(cells[i+1].Value), nil
		}
	}
	return 0, fmt.Errorf("missing [reward] inside %s", name)
}

func hasToken(cells []pvf.Token, text string) bool {
	for _, c := range cells {
		if c.Type == 3 && c.Text == text {
			return true
		}
	}
	return false
}

func validOdysseyDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}
