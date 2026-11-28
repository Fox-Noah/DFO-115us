package inventory

import (
	"dfolan/internal/catalog"
	"testing"
)

type DisjointAdditionalConst = catalog.DisjointAdditionalConst

type DisjointExpandConst = catalog.DisjointExpandConst

type historicalDisjointRuleGroup struct {
	MinLevel              int32
	MaxLevel              int32
	CubeBase              float64
	CubeRarityMultipliers [9]float64
	AdditionalResult      [9][]uint32
	AdditionalConst       [9]DisjointAdditionalConst
	ExpandResult          [9][]uint32
	ExpandConst           [9]DisjointExpandConst
}

// DisjointRuleGroups 提取自 115 级客户端 Script.pvf / etc/disjoint.etc。
var historicalDisjointFixture = []historicalDisjointRuleGroup{
	// Group 0: Level 0..114
	{
		MinLevel: 0,
		MaxLevel: 115,
		CubeBase: 150.0,
		CubeRarityMultipliers: [9]float64{
			1.12, // 0: Common
			1.35, // 1: Uncommon
			0.07, // 2: Rare
			1.48, // 3: Unique
			1.80, // 4: Epic
			0.70, // 5: Chronicle
			1.53, // 6: Legendary
			1.80, // 7: 7
			1.80, // 8: Mythic
		},
		AdditionalResult: [9][]uint32{
			0: nil,
			1: {DarkCubeFragmentID, LightCubeFragmentID, FireCubeFragmentID, WaterCubeFragmentID},
			2: {LowGradeElementalCrystalID},
			3: {HighGradeElementalCrystalID},
			4: nil,
			5: {3229},
			6: {3332},
			7: nil,
			8: nil,
		},
		AdditionalConst: [9]DisjointAdditionalConst{
			0: {},
			1: {Divisor1: 1.2, Divisor2: 34.8, Chance1: 8.0},
			2: {Divisor1: 200.0, Divisor2: 200.0, Chance1: 8.0},
			3: {Divisor1: 0.38, Divisor2: 11.3, Chance1: 8.0},
			4: {},
			5: {Divisor1: 1.7, Divisor2: 7.3, Chance1: 6.0},
			6: {Divisor1: 0.25, Divisor2: 7.5, Chance1: 8.0},
			7: {},
			8: {},
		},
		ExpandResult: [9][]uint32{
			0: {CommonSoulID},
			1: {UncommonSoulID},
			2: {RareSoulID},
			3: {UniqueSoulID},
			4: {EpicSoulID},
			5: nil,
			6: {LegendarySoulID},
			7: {490023249},
			8: {MythicSoulID},
		},
		ExpandConst: [9]DisjointExpandConst{
			0: {Divisor: 25.0, GreatChance: 8.7, NormalChance: 100.0},
			1: {Divisor: 25.0, GreatChance: 8.7, NormalChance: 100.0},
			2: {Divisor: 20.0, GreatChance: 50.0, NormalChance: 100.0},
			3: {Divisor: 17.0, GreatChance: 0.19, NormalChance: 100.0},
			4: {Divisor: 9999.0, GreatChance: 0.19, NormalChance: 100.0},
			5: {},
			6: {Divisor: 16.0, GreatChance: 0.19, NormalChance: 100.0},
			7: {Divisor: 9999.0, GreatChance: 0.19, NormalChance: 100.0},
			8: {Divisor: 9999.0, GreatChance: 0.19, NormalChance: 100.0},
		},
	},
	// Group 1: Level 115..1000
	{
		MinLevel: 115,
		MaxLevel: 1000,
		CubeBase: 150.0,
		CubeRarityMultipliers: [9]float64{
			1.12, 1.08, 0.96, 1.18, 1.44, 0.56, 1.22, 1.44, 1.44,
		},
		AdditionalResult: [9][]uint32{
			0: nil,
			1: {DarkCubeFragmentID, LightCubeFragmentID, FireCubeFragmentID, WaterCubeFragmentID},
			2: {LowGradeElementalCrystalID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID, ClearCubeFragmentID},
			3: {HighGradeElementalCrystalID, DarkCubeFragmentID, LightCubeFragmentID, FireCubeFragmentID, WaterCubeFragmentID},
			4: nil,
			5: nil,
			6: nil,
			7: nil,
			8: nil,
		},
		AdditionalConst: [9]DisjointAdditionalConst{
			0: {},
			1: {Divisor1: 0.3, Divisor2: 8.7, Chance1: 8.0},
			2: {Divisor1: 999.0, Divisor2: 999.0, Chance1: 8.0},
			3: {Divisor1: 999.0, Divisor2: 999.0, Chance1: 8.0},
			4: {},
			5: {},
			6: {},
			7: {},
			8: {},
		},
		ExpandResult: [9][]uint32{
			0: nil,
			1: nil,
			2: {10362396, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID, Soul115RareID},
			3: {10362397, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID, Soul115UniqueID},
			4: {10362399, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID, Soul115EpicID},
			5: nil,
			6: {10362398, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID, Soul115LegendaryID},
			7: nil,
			8: {10362400, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID, Soul115SacredID},
		},
		ExpandConst: [9]DisjointExpandConst{
			0: {},
			1: {},
			2: {Divisor: 9999.0, GreatChance: 0.19, NormalChance: 100.0},
			3: {Divisor: 9999.0, GreatChance: 0.19, NormalChance: 100.0},
			4: {Divisor: 9999.0, GreatChance: 0.19, NormalChance: 100.0},
			5: {},
			6: {Divisor: 9999.0, GreatChance: 0.19, NormalChance: 100.0},
			7: {},
			8: {Divisor: 9999.0, GreatChance: 0.19, NormalChance: 100.0},
		},
	},
}

func installHistoricalDisjointFixture(t *testing.T) {
	t.Helper()
	previous := activeDisjointRules.Load()
	t.Cleanup(func() { activeDisjointRules.Store(previous) })
	rules := &catalog.DisjointRules{CubeTemplates: []uint32{ClearCubeFragmentID}, Events: map[uint32]catalog.DisjointEventReward{}, ExcludeExpand: map[uint32]bool{}}
	for len(rules.CubeTemplates) < 9 {
		rules.CubeTemplates = append(rules.CubeTemplates, ClearCubeFragmentID)
	}
	for _, old := range historicalDisjointFixture {
		g := catalog.DisjointRuleGroup{MinLevel: old.MinLevel, MaxLevel: old.MaxLevel, CubeBase: old.CubeBase, CubeRarityMultipliers: old.CubeRarityMultipliers[:], AdditionalResult: old.AdditionalResult[:], AdditionalConst: old.AdditionalConst[:], ExpandResult: old.ExpandResult[:], ExpandConst: old.ExpandConst[:]}
		rules.Groups = append(rules.Groups, g)
	}
	for id, v := range disjointOdysseyCoins {
		rules.Events[id] = catalog.DisjointEventReward{Template: v.Template, Count: v.Count}
	}
	activeDisjointRules.Store(rules)
}
