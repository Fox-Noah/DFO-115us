package inventory

import (
	"dfolan/internal/catalog"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"sync/atomic"
	"time"
)

// Disjoint item IDs
const (
	DarkCubeFragmentID  uint32 = 3033
	LightCubeFragmentID uint32 = 3034
	FireCubeFragmentID  uint32 = 3035
	WaterCubeFragmentID uint32 = 3036
	GoldCubeFragmentID  uint32 = 3262

	LowGradeElementalCrystalID  uint32 = 3166
	HighGradeElementalCrystalID uint32 = 3167

	CommonSoulID    uint32 = 10100115
	UncommonSoulID  uint32 = 10100116
	RareSoulID      uint32 = 10099773
	UniqueSoulID    uint32 = 10099774
	EpicSoulID      uint32 = 10158124
	LegendarySoulID uint32 = 10099775
	MythicSoulID    uint32 = 10358207

	Soul115RareID      uint32 = 10361512
	Soul115UniqueID    uint32 = 10361513
	Soul115LegendaryID uint32 = 10361514
	Soul115EpicID      uint32 = 10361515
	Soul115SacredID    uint32 = 10361516
)

type DisjointEquipmentInfo struct {
	Template     uint32
	Rarity       int32
	MinimumLevel int32
	Value        int32
	Durability   int32
	Impossible   bool
}

func ExtractDisjointEquipmentInfo(d EquipmentDefinition) DisjointEquipmentInfo {
	info := DisjointEquipmentInfo{
		Template:     d.ID,
		Rarity:       0,
		MinimumLevel: 1,
		Value:        0,
		Durability:   0,
		Impossible:   false,
	}
	if d.Fields == nil {
		return info
	}
	if _, ok := d.Fields["[impossible disjoint]"]; ok {
		info.Impossible = true
	}
	if toks, ok := d.Fields["[rarity]"]; ok && len(toks) > 0 && toks[0].Type == 0 {
		info.Rarity = toks[0].Value
	}
	if toks, ok := d.Fields["[minimum level]"]; ok && len(toks) > 0 && toks[0].Type == 0 {
		info.MinimumLevel = toks[0].Value
	} else if toks, ok := d.Fields["[grade]"]; ok && len(toks) > 0 && toks[0].Type == 0 {
		info.MinimumLevel = toks[0].Value
	}
	if toks, ok := d.Fields["[value]"]; ok && len(toks) > 0 && toks[0].Type == 0 && toks[0].Value > 0 {
		info.Value = toks[0].Value
	} else if toks, ok := d.Fields["[price]"]; ok && len(toks) > 0 && toks[0].Type == 0 && toks[0].Value > 0 {
		info.Value = toks[0].Value
	}
	if toks, ok := d.Fields["[durability]"]; ok && len(toks) > 0 && toks[0].Type == 0 {
		info.Durability = toks[0].Value
	}
	return info
}

type DisjointRewardItem struct {
	Template uint32
	Count    uint32
}

var activeDisjointRules atomic.Pointer[catalog.DisjointRules]

// InstallDisjointRules publishes the current source after startup resolves its
// item references. It never merges a previous source or embedded reward table.
func InstallDisjointRules(r *catalog.DisjointRules) error {
	if r == nil || r.Script.Path == "" {
		return fmt.Errorf("missing current disjoint rules")
	}
	// Own every slice/map so later preparation or refresh cannot mutate an
	// in-flight transaction's installed snapshot.
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	var owned catalog.DisjointRules
	if err = json.Unmarshal(b, &owned); err != nil {
		return err
	}
	activeDisjointRules.Store(&owned)
	return nil
}

func DisjointRulesLoaded() bool { return activeDisjointRules.Load() != nil }

func currentDisjointGroup(r *catalog.DisjointRules, level int32) *catalog.DisjointRuleGroup {
	if r == nil {
		return nil
	}
	for i := range r.Groups {
		g := &r.Groups[i]
		if level >= g.MinLevel && level < g.MaxLevel {
			return g
		}
	}
	return nil
}

func CalculateDisjointRewards(info DisjointEquipmentInfo, rng *rand.Rand) []DisjointRewardItem {
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	rules := activeDisjointRules.Load()
	if rules == nil {
		return nil
	}
	group := currentDisjointGroup(rules, info.MinimumLevel)
	rarity := int(info.Rarity)
	var rewards []DisjointRewardItem
	if group != nil && rarity >= 0 {
		if rarity < len(group.CubeRarityMultipliers) && group.CubeBase > 0 && rarity < len(rules.CubeTemplates) && group.CubeRarityMultipliers[rarity] > 0 {
			sellGold := max(int64(1), (int64(info.Value)*200)/1000)
			count := uint32(math.Max(1, math.Floor(float64(sellGold)*group.CubeRarityMultipliers[rarity]/group.CubeBase)))
			cube := rules.CubeTemplates[rarity]
			rewards = append(rewards, DisjointRewardItem{Template: cube, Count: count})
		}
		if rarity < len(group.AdditionalResult) && len(group.AdditionalResult[rarity]) > 0 {
			candidates := group.AdditionalResult[rarity]
			c := group.AdditionalConst[rarity]
			divisor := c.Divisor2
			if rng.Float64()*100 < c.Chance1 {
				divisor = c.Divisor1
			}
			count := uint32(math.Max(1, math.Trunc(float64(info.MinimumLevel)/divisor)))
			rewards = append(rewards, DisjointRewardItem{Template: candidates[rng.Intn(len(candidates))], Count: count})
		}
		expand := func(buckets [][]uint32, constants []catalog.DisjointExpandConst) {
			if rarity >= len(buckets) || len(buckets[rarity]) == 0 {
				return
			}
			c := constants[rarity]
			if rng.Float64()*100 >= c.NormalChance {
				return
			}
			exact := float64(max(1, info.MinimumLevel)) / c.Divisor
			floor := math.Floor(exact)
			count := uint32(floor)
			if rng.Float64() < exact-floor {
				count++
			}
			count = max(uint32(1), count)
			if rng.Float64()*100 < c.GreatChance {
				count++
			}
			row := buckets[rarity]
			rewards = append(rewards, DisjointRewardItem{Template: row[rng.Intn(len(row))], Count: count})
		}
		if !rules.ExcludeExpand[info.Template] {
			expand(group.ExpandResult, group.ExpandConst)
			expand(group.SubExpandResult, group.SubExpandConst)
		}
	}
	if event, ok := rules.Events[info.Template]; ok {
		rewards = append(rewards, DisjointRewardItem{Template: event.Template, Count: event.Count})
	}
	return rewards
}
