package legion

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"dfolan/internal/catalog"
)

// ApocalypseFlipGearPolicy contains operator choices, not exported equipment
// attributes or a frozen PVF directory. The level cap is supplied by the
// currently loaded growth rules.
type ApocalypseFlipGearPolicy struct {
	Version                 int                      `json:"version"`
	LevelSelection          string                   `json:"level_selection"`
	Tiers                   []ApocalypseFlipGearTier `json:"tiers"`
	EquipmentTypes          []string                 `json:"equipment_types"`
	AttachTypes             []string                 `json:"attach_types"`
	DurabilityOptionalTypes []string                 `json:"durability_optional_types"`
	ExcludedEquipmentIDs    []uint32                 `json:"excluded_equipment_ids"`
}

// ApocalypseFlipEquipment is the read-only equipment view this reward domain
// consumes. Inventory owns source decoding, wear eligibility and grade growth;
// the composition root supplies that projection through the resolver.
type ApocalypseFlipEquipment struct {
	Grade         float64
	Rarity        int32
	EquipmentType string
	AttachType    string
	HasDurability bool
}

type ApocalypseFlipEquipmentResolver func(template uint32, level byte) (ApocalypseFlipEquipment, bool, error)

func ReadApocalypseFlipGearPolicy(path string) (ApocalypseFlipGearPolicy, error) {
	var p ApocalypseFlipGearPolicy
	raw, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, err
	}
	return p, p.Validate()
}

func (p ApocalypseFlipGearPolicy) Validate() error {
	if p.Version != 1 || p.LevelSelection != "highest_wearable_grade_at_cap" || len(p.Tiers) == 0 || len(p.EquipmentTypes) == 0 || len(p.AttachTypes) == 0 {
		return fmt.Errorf("invalid Apocalypse native flip gear policy")
	}
	seen := map[int]bool{}
	for _, tier := range p.Tiers {
		if tier.Rarity < 0 || tier.Rarity > 8 || tier.Weight <= 0 || seen[tier.Rarity] || len(tier.Templates) != 0 {
			return fmt.Errorf("invalid Apocalypse flip tier %d", tier.Rarity)
		}
		seen[tier.Rarity] = true
	}
	for _, list := range [][]string{p.EquipmentTypes, p.AttachTypes, p.DurabilityOptionalTypes} {
		seen := map[string]bool{}
		for _, v := range list {
			if v == "" || seen[v] {
				return fmt.Errorf("invalid/duplicate Apocalypse equipment filter %q", v)
			}
			seen[v] = true
		}
	}
	denied := map[uint32]bool{}
	for _, id := range p.ExcludedEquipmentIDs {
		if id == 0 || denied[id] {
			return fmt.Errorf("invalid/duplicate Apocalypse excluded ID %d", id)
		}
		denied[id] = true
	}
	return nil
}

// BuildApocalypseFlipGearPool selects only the highest current equipment grade
// that can be worn at the formal local cap. Lower tiers do not become terminal
// rewards merely because they are below that cap. The existing weighted roll
// and within-run deduplication remain unchanged.
func BuildApocalypseFlipGearPool(index catalog.ItemIndex, resolve ApocalypseFlipEquipmentResolver, policy ApocalypseFlipGearPolicy, levelCap byte) (ApocalypseFlipGearPool, error) {
	var pool ApocalypseFlipGearPool
	if err := policy.Validate(); err != nil {
		return pool, err
	}
	if resolve == nil || levelCap == 0 {
		return pool, fmt.Errorf("Apocalypse native flip gear needs current equipment and growth rules")
	}
	pool.Level = int(levelCap)
	pool.Source.Format = string(index.Source.Format)
	pool.Source.Checksum = index.Source.Checksum
	pool.Tiers = append([]ApocalypseFlipGearTier(nil), policy.Tiers...)
	rarityTier := map[int32]int{}
	for i, tier := range pool.Tiers {
		rarityTier[int32(tier.Rarity)] = i
	}
	contains := func(list []string, value string) bool {
		for _, v := range list {
			if v == value {
				return true
			}
		}
		return false
	}
	denied := map[uint32]bool{}
	for _, id := range policy.ExcludedEquipmentIDs {
		denied[id] = true
	}
	var ids []uint32
	for id, entry := range index.Items {
		if entry.Kind == "equipment" && !denied[id] {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var highest float64
	for _, id := range ids {
		d, eligible, err := resolve(id, levelCap)
		if err != nil {
			return pool, fmt.Errorf("Apocalypse flip equipment %d: %w", id, err)
		}
		if !eligible {
			continue
		}
		tier, wanted := rarityTier[d.Rarity]
		if !wanted || !contains(policy.EquipmentTypes, d.EquipmentType) || !contains(policy.AttachTypes, d.AttachType) {
			continue
		}
		if !d.HasDurability && !contains(policy.DurabilityOptionalTypes, d.EquipmentType) {
			continue
		}
		effective := d.Grade
		if effective < highest {
			continue
		}
		if effective > highest {
			highest = effective
			for i := range pool.Tiers {
				pool.Tiers[i].Templates = nil
			}
		}
		pool.Tiers[tier].Templates = append(pool.Tiers[tier].Templates, id)
	}
	pool.Source.Origin = fmt.Sprintf("current native equipment; %s; level cap %d; effective grade %g", policy.LevelSelection, levelCap, highest)
	return pool, nil
}

// ApocalypseFlipGearConfigured is false for a legitimate empty current pool.
// A reward request can report that business condition before committing awards.
func ApocalypseFlipGearConfigured(pool ApocalypseFlipGearPool) bool {
	for _, tier := range pool.Tiers {
		if tier.Weight > 0 && len(tier.Templates) > 0 {
			return true
		}
	}
	return false
}
