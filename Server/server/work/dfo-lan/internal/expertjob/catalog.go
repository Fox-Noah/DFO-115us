// Package expertjob owns the expert-job (副职业) domain: the generated
// PVF catalog (enchanter.exj + enchant scrolls + monster cards), the
// per-character expert-job state subtree, and the enchant transaction that
// consumes a monster card plus recipe materials to write an enchant onto
// one bag equipment slot.
package expertjob

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
)

// Model tags configs/expertjob.generated.json, produced by the task-dir
// generator from character/expertjob/enchanter.exj, the six [enchant]
// recipe scrolls under stackable/10015*/10159*, and every card stackable
// referenced by the rarity base-result tables.
const Model = "expertjob-enchanter-v1"

// Recipe is one enchant-scroll stackable ([stackable type] [recipe],
// [string data] [enchant]). Inputs are the consumed materials
// ([input item] pairs); Outputs is empty for the observed mode-2 use
// (the enchant lands on the equipment, not on a produced item).
type Recipe struct {
	Inputs         map[uint32]uint32
	Outputs        map[uint32]uint32
	NeedSkill      [2]uint32 // [skill id, required level]
	ExpertJobLevel uint32    // [expertjob only] enchanter N
	SubType        uint32
	IntData        uint32 // request mode byte must match ([int data] 2)
	BeadItem       [2]uint32
}

// Rarity binds one scroll to the card whitelist of its rarity section:
// [rarity recipe] → [recipe] + [expert job level] + [base result] pairs
// (card → bead template).
type Rarity struct {
	Recipe         uint32
	ExpertJobLevel uint32
	Cards          map[uint32]uint32
}

// Card is one enchantable monster card: its rarity, the equipment part
// tags it may target ([string data] "[shoes]" etc.) and the bead it
// produces through the card→bead recipe chain.
type Card struct {
	Rarity uint32
	Parts  []string
	Bead   uint32
}

// Catalog is the validated enchanter data surface.
type Catalog struct {
	SourceChecksum   string
	Skill            uint32
	EnduranceInitial uint32
	EnduranceReduce  [2]uint32
	LimitStoreCharge uint32
	// ExpertnessExp are cumulative thresholds; level = count(threshold <= exp).
	ExpertnessExp []uint32
	// MonsterCardExp[level] is the per-card-rarity gain row plus two
	// trailing columns of unproven meaning.
	MonsterCardExp map[int][]uint32
	Recipes        map[uint32]Recipe
	Rarities       map[uint32]Rarity
	Cards          map[uint32]Card
}

type catalogJSON struct {
	Model  string `json:"model"`
	Source struct {
		Files map[string]string `json:"files"`
	} `json:"source"`
	Job struct {
		Name             string              `json:"name"`
		Skill            uint32              `json:"skill"`
		EnduranceInitial uint32              `json:"endurance_initial"`
		EnduranceReduce  [2]uint32           `json:"endurance_reduce"`
		LimitStoreCharge uint32              `json:"limit_store_charge"`
		ExpertnessExp    []uint32            `json:"expertness_exp"`
		MonsterCardExp   map[string][]uint32 `json:"monstercard_exp"`
		Recipes          map[string]struct {
			Inputs         map[string]uint32 `json:"inputs"`
			Outputs        map[string]uint32 `json:"outputs"`
			NeedSkill      []uint32          `json:"need_skill"`
			ExpertJobLevel uint32            `json:"expertjob_level"`
			SubType        uint32            `json:"sub_type"`
			IntData        uint32            `json:"int_data"`
			BeadItem       []uint32          `json:"bead_item"`
		} `json:"recipes"`
		Rarities map[string]struct {
			Recipe         uint32            `json:"recipe"`
			ExpertJobLevel uint32            `json:"expert_job_level"`
			Cards          map[string]uint32 `json:"cards"`
		} `json:"rarities"`
		Cards map[string]struct {
			Rarity uint32   `json:"rarity"`
			Parts  []string `json:"parts"`
			Bead   uint32   `json:"bead"`
		} `json:"cards"`
	} `json:"job"`
}

func atoi(s string) (uint32, error) {
	n, e := strconv.ParseUint(s, 10, 32)
	return uint32(n), e
}

func mapKeys(m map[string]uint32) (map[uint32]uint32, error) {
	out := make(map[uint32]uint32, len(m))
	for k, v := range m {
		id, e := atoi(k)
		if e != nil {
			return nil, fmt.Errorf("bad catalog key %q", k)
		}
		out[id] = v
	}
	return out, nil
}

// LoadCatalog reads and validates the generated expert-job catalog.
func LoadCatalog(path string) (*Catalog, error) {
	raw, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var j catalogJSON
	if e = json.Unmarshal(raw, &j); e != nil {
		return nil, e
	}
	if j.Model != Model {
		return nil, fmt.Errorf("expertjob catalog model mismatch")
	}
	if j.Job.Name != "enchanter" || j.Job.Skill == 0 {
		return nil, fmt.Errorf("expertjob catalog is not enchanter")
	}
	if len(j.Job.ExpertnessExp) == 0 || j.Job.EnduranceInitial == 0 ||
		j.Job.EnduranceReduce[0] == 0 || j.Job.EnduranceReduce[1] < j.Job.EnduranceReduce[0] {
		return nil, fmt.Errorf("expertjob catalog progression malformed")
	}
	c := &Catalog{
		SourceChecksum:   j.Source.Files["character/expertjob/enchanter.exj"],
		Skill:            j.Job.Skill,
		EnduranceInitial: j.Job.EnduranceInitial,
		EnduranceReduce:  j.Job.EnduranceReduce,
		LimitStoreCharge: j.Job.LimitStoreCharge,
		ExpertnessExp:    append([]uint32(nil), j.Job.ExpertnessExp...),
		MonsterCardExp:   map[int][]uint32{},
		Recipes:          map[uint32]Recipe{},
		Rarities:         map[uint32]Rarity{},
		Cards:            map[uint32]Card{},
	}
	for i := 1; i < len(c.ExpertnessExp); i++ {
		if c.ExpertnessExp[i] <= c.ExpertnessExp[i-1] {
			return nil, fmt.Errorf("expertness thresholds not increasing")
		}
	}
	for k, row := range j.Job.MonsterCardExp {
		lvl, e := strconv.Atoi(k)
		if e != nil || lvl < 1 || len(row) < 8 {
			return nil, fmt.Errorf("monstercard exp row malformed")
		}
		c.MonsterCardExp[lvl] = append([]uint32(nil), row...)
	}
	for k, r := range j.Job.Recipes {
		id, e := atoi(k)
		if e != nil {
			return nil, e
		}
		var rec Recipe
		if rec.Inputs, e = mapKeys(r.Inputs); e != nil {
			return nil, e
		}
		if rec.Outputs, e = mapKeys(r.Outputs); e != nil {
			return nil, e
		}
		if len(r.NeedSkill) != 2 || len(r.BeadItem) != 2 {
			return nil, fmt.Errorf("recipe %d auxiliary fields malformed", id)
		}
		rec.NeedSkill = [2]uint32{r.NeedSkill[0], r.NeedSkill[1]}
		rec.ExpertJobLevel = r.ExpertJobLevel
		rec.SubType = r.SubType
		rec.IntData = r.IntData
		rec.BeadItem = [2]uint32{r.BeadItem[0], r.BeadItem[1]}
		if len(rec.Inputs) == 0 {
			return nil, fmt.Errorf("recipe %d has no inputs", id)
		}
		c.Recipes[id] = rec
	}
	for k, r := range j.Job.Rarities {
		rar, e := atoi(k)
		if e != nil {
			return nil, e
		}
		cards, e := mapKeys(r.Cards)
		if e != nil {
			return nil, e
		}
		if _, ok := c.Recipes[r.Recipe]; !ok {
			return nil, fmt.Errorf("rarity %d recipe %d absent from recipes", rar, r.Recipe)
		}
		if len(cards) == 0 {
			return nil, fmt.Errorf("rarity %d whitelist empty", rar)
		}
		c.Rarities[rar] = Rarity{Recipe: r.Recipe, ExpertJobLevel: r.ExpertJobLevel, Cards: cards}
	}
	for k, r := range j.Job.Cards {
		id, e := atoi(k)
		if e != nil {
			return nil, e
		}
		c.Cards[id] = Card{Rarity: r.Rarity, Parts: append([]string(nil), r.Parts...), Bead: r.Bead}
	}
	return c, nil
}

// RecipeSection resolves a scroll id to its recipe + rarity section.
func (c *Catalog) RecipeSection(recipe uint32) (Recipe, Rarity, bool) {
	for _, sec := range c.Rarities {
		if sec.Recipe == recipe {
			return c.Recipes[recipe], sec, true
		}
	}
	return Recipe{}, Rarity{}, false
}

// LevelForExp counts how many expertness thresholds the exp total has met.
// 0..19 → level 0 (pre-rank), 20..132 → 1, 133..245 → 2, ...
func (c *Catalog) LevelForExp(exp uint32) uint32 {
	var n uint32
	for _, t := range c.ExpertnessExp {
		if exp >= t {
			n++
		}
	}
	return n
}

// CardExp returns the enchanter experience granted for enchanting a card of
// the given rarity at the given current level ([monstercard exp] row).
func (c *Catalog) CardExp(level, rarity uint32) uint32 {
	if level < 1 {
		level = 1
	}
	row, ok := c.MonsterCardExp[int(level)]
	if !ok {
		// fall back to the highest defined level
		max := 0
		for k := range c.MonsterCardExp {
			if k > max {
				max = k
			}
		}
		row = c.MonsterCardExp[max]
	}
	if int(rarity) >= len(row) {
		return 0
	}
	return row[rarity]
}

// SortedCardRarityIDs lists whitelisted card ids of a section in order.
func (r Rarity) SortedCardRarityIDs() []uint32 {
	ids := make([]uint32, 0, len(r.Cards))
	for id := range r.Cards {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
