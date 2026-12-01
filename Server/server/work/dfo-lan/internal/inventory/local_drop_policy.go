package inventory

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
)

// LocalDropPolicy is an ID selection policy, never a second equipment database.
// Its exclusions govern ordinary random gear only. Explicit rewards and Hell
// keep their own native source selections.
type LocalDropPolicy struct {
	Version                int      `json:"version"`
	SelectionIDs           []uint32 `json:"selection_ids"`
	ExcludedEquipmentIDs   []uint32 `json:"excluded_equipment_ids"`
	OrdinaryRarityFallback bool     `json:"ordinary_rarity_fallback"`
	OrdinaryLinearGrade    bool     `json:"ordinary_linear_grade"`
	Note                   string   `json:"note,omitempty"`
}

func ReadLocalDropPolicy(path string) (LocalDropPolicy, error) {
	var p LocalDropPolicy
	b, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	if err = p.Validate(); err != nil {
		return p, err
	}
	return p, nil
}

func (p LocalDropPolicy) Validate() error {
	if p.Version != 1 || len(p.SelectionIDs) == 0 {
		return fmt.Errorf("invalid local equipment selection policy")
	}
	for _, ids := range [][]uint32{p.SelectionIDs, p.ExcludedEquipmentIDs} {
		seen := map[uint32]bool{}
		for _, id := range ids {
			if id == 0 || seen[id] {
				return fmt.Errorf("invalid/duplicate local equipment ID %d", id)
			}
			seen[id] = true
		}
	}
	return nil
}

func localDropPool(c *EquipmentCatalog, p LocalDropPolicy) ([]EquipmentDrop, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	deny := map[uint32]bool{}
	for _, id := range p.ExcludedEquipmentIDs {
		deny[id] = true
	}
	pool := make([]EquipmentDrop, 0)
	for _, id := range p.SelectionIDs {
		if deny[id] {
			continue
		}
		d, err := c.Definition(id)
		// Removed IDs stay out of the ordinary pool. Current PVF content, not a
		// historical source hash or the old JSON attributes, owns eligibility.
		if err != nil {
			if c.Full != nil && c.Full.HasDefinition(id) {
				return nil, fmt.Errorf("local drop equipment %d: %w", id, err)
			}
			continue
		}
		attach, rarity := d.Fields["[attach type]"], d.Fields["[rarity]"]
		if len(attach) != 1 || attach[0].Text != "[free]" || len(rarity) != 1 || rarity[0].Type != 0 || rarity[0].Value < 0 || rarity[0].Value > 1 {
			continue
		}
		kind := d.Fields["[equipment type]"]
		if len(kind) == 0 || len(d.Fields["[durability]"]) == 0 && !poolJewelry[kind[0].Text] {
			continue
		}
		durability, err := c.Basic(id)
		grade := d.Fields["[grade]"]
		if err != nil || len(grade) != 1 || grade[0].Type != 0 || grade[0].Value <= 0 {
			continue
		}
		// Preserve the local Basic projection and its uniform within-window
		// selection. Native creation rates remain authoritative in Hell and
		// other source-defined pools, not this existing local ID policy.
		candidate := EquipmentDrop{ID: id, Grade: grade[0].Value, Rarity: rarity[0].Value, Durability: durability, Weight: 1}
		if p.OrdinaryLinearGrade {
			candidate.LocalLinearGrade = d.linearGrade
		}
		pool = append(pool, candidate)
	}
	sort.Slice(pool, func(i, j int) bool {
		if pool[i].Grade != pool[j].Grade {
			return pool[i].Grade < pool[j].Grade
		}
		return pool[i].ID < pool[j].ID
	})
	return pool, nil
}

// ApplyLocalDropPolicy binds both ordinary and deferred compatibility rolls to
// the same local IDs, while leaving the native HellPartyPool intact.
func ApplyLocalDropPolicy(c *EquipmentCatalog, p LocalDropPolicy) error {
	if c == nil {
		return fmt.Errorf("local equipment catalog unavailable")
	}
	pool, err := localDropPool(c, p)
	if err != nil {
		return err
	}
	if c.mu == nil {
		c.mu = &sync.RWMutex{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.OrdinaryPool = pool
	c.pool = pool
	return nil
}

func (c *EquipmentCatalog) OrdinaryDropPool() []EquipmentDrop {
	if c == nil {
		return nil
	}
	if c.mu != nil {
		c.mu.RLock()
		defer c.mu.RUnlock()
	}
	return c.OrdinaryPool
}
