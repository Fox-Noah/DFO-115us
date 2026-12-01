package loot

import (
	"dfolan/internal/catalog"
	"fmt"
	"sort"
)

type worldEquipmentTicket struct{ ID, End uint32 }
type worldEquipmentPlan struct {
	policy   *catalog.WorldEquipmentPolicy
	quality  [9]uint32
	pools    [9][]worldEquipmentTicket
	featured [9][]worldEquipmentTicket
}

func makeWorldEquipmentPlan(p *catalog.WorldEquipmentPolicy, d catalog.WorldLootDungeon, level int, difficulty byte) (*worldEquipmentPlan, error) {
	plan := &worldEquipmentPlan{policy: p, quality: p.QualityWeights(level, difficulty)}
	for _, item := range p.Equipment {
		if p.AcquisitionArchived(item.ID) {
			continue
		}
		if item.Level > level || !p.InPool(d, item) {
			continue
		}
		pool := plan.pools[item.Rarity]
		end := uint32(1)
		if len(pool) > 0 {
			end += pool[len(pool)-1].End
		}
		plan.pools[item.Rarity] = append(pool, worldEquipmentTicket{item.ID, end})
		if p.Featured(d, item.ID) {
			focus := plan.featured[item.Rarity]
			end = p.Affinity(d, item)
			if len(focus) > 0 {
				end += focus[len(focus)-1].End
			}
			plan.featured[item.Rarity] = append(focus, worldEquipmentTicket{item.ID, end})
		}
	}
	for rarity, weight := range plan.quality {
		if weight > 0 && len(plan.pools[rarity]) == 0 {
			return nil, fmt.Errorf("world loot has no rarity %d candidates at level %d", rarity, level)
		}
	}
	return plan, nil
}
func (plan *worldEquipmentPlan) roll(seed uint32, rank, difficulty byte) (Outcome, error) {
	p := plan.policy
	out := Outcome{NextSeed: seed}
	rng := RNG{seed}
	// One rank gate for the entire kill, before any difficulty bonus draws.
	// All ranks then share the boss quality table: every tier and the expected
	// equipment count inherit exactly the same 1/25 or 1/5 relationship.
	if rng.Next(10000) >= p.EquipmentChance[rank] {
		out.NextSeed = rng.Seed
		return out, nil
	}
	rolls := p.DifficultyRolls[difficulty]
	qualityPerRoll := p.MonsterQualityWeights(plan.quality)
	if rolls > 1 && p.MonsterHighQualityBPS[4] == 0 {
		// Keep the epic budget per defeated monster when this difficulty
		// grants extra equipment draws. Reassign the rest to ordinary rares.
		const epic, rare = 4, 2
		epicPerRoll := qualityPerRoll[epic] / uint32(rolls)
		qualityPerRoll[rare] += qualityPerRoll[epic] - epicPerRoll
		qualityPerRoll[epic] = epicPerRoll
	}
	for n := 0; n < rolls; n++ {
		award, err := plan.choose(&rng, qualityPerRoll)
		if err != nil {
			return out, err
		}
		out.Awards = append(out.Awards, award)
	}
	out.NextSeed = rng.Seed
	return out, nil
}
func (plan *worldEquipmentPlan) choose(rng *RNG, quality [9]uint32) (Award, error) {
	var total uint32
	for _, w := range quality {
		total += w
	}
	ticket := rng.Next(total)
	rarity := 0
	for i, w := range quality {
		if ticket < w {
			rarity = i
			break
		}
		ticket -= w
	}
	pool := plan.pools[rarity]
	// Every eligible item stays in the global route, including targets of
	// other dungeons. The separate featured route concentrates this dungeon's
	// own targets without changing quality weights or equipment counts.
	if len(plan.featured[rarity]) > 0 && rng.Next(100) >= plan.policy.GlobalPercent {
		pool = plan.featured[rarity]
	}
	if len(pool) == 0 {
		return Award{}, fmt.Errorf("world loot missing rarity %d", rarity)
	}
	pick := rng.Next(pool[len(pool)-1].End)
	chosen := sort.Search(len(pool), func(i int) bool { return pool[i].End > pick })
	return Award{Template: pool[chosen].ID, Amount: 1}, nil
}
