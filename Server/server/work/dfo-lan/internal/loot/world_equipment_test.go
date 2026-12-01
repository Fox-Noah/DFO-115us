package loot

import (
	"dfolan/internal/catalog"
	"testing"
)

func worldFixture(t *testing.T) *catalog.WorldEquipmentPolicy {
	t.Helper()
	p := catalog.WorldEquipmentPolicy{Version: 3, GlobalPercent: 10, LevelCap: 100, Weights: make([][9]uint32, 100), EquipmentChance: [4]uint32{800, 2000, 3500, 10000}, CommonPercent: [4]uint32{65, 45, 25, 0}, CommonWeights: [2]uint32{40, 60}, DifficultyRolls: [5]int{1, 1, 1, 2, 3}, DifficultyRarities: [5][]int{{3, 6}, {2, 3, 6}, {2, 3, 6, 4, 8, 7}, {2, 3, 6, 4, 8, 7}, {2, 3, 6, 4, 8, 7}}, Continents: [][]int{{0}}, AffinityBonus: [3]uint32{1, 3, 3}, Regions: []catalog.WorldLootRegion{{ID: 1, Continent: 0, Theme: 1, Kinds: []int{0}}}, Dungeons: []catalog.WorldLootDungeon{{ID: 1, Region: 1, Continent: 0, Theme: 1, Focus: 0}}}
	for i := range p.Weights {
		p.Weights[i] = [9]uint32{0, 0, 8000, 1500, 0, 0, 500, 0, 0}
	}
	p.Weights[99] = [9]uint32{0, 0, 3000, 3000, 1200, 0, 2500, 100, 200}
	for _, r := range []int{0, 1, 2, 3, 4, 6, 7, 8} {
		p.Equipment = append(p.Equipment, catalog.WorldEquipment{ID: uint32(100 + r), Rarity: r, Level: 1, Kind: 1, Common: r <= 2, Global: true})
	}
	p.Equipment = append(p.Equipment, catalog.WorldEquipment{ID: 200, Rarity: 4, Level: 1, Kind: 0, Themes: 1, Global: true})
	for _, g := range p.Equipment {
		if !g.Common {
			p.Dungeons[0].Items = append(p.Dungeons[0].Items, g.ID)
		}
	}
	out, err := catalog.NewWorldEquipmentPolicy(p)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func TestWorldBossQualityAndDifficultyCounts(t *testing.T) {
	p := worldFixture(t)
	d, _ := p.Dungeon(1)
	for diff := byte(1); diff <= 5; diff++ {
		plan, err := makeWorldEquipmentPlan(p, d, 100, diff)
		if err != nil {
			t.Fatal(err)
		}
		counts := map[int]int{}
		total := 0
		for i := uint32(1); i <= 100000; i++ {
			out, err := plan.roll(i*2654435761, 3, diff)
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Awards) != p.DifficultyRolls[diff-1] {
				t.Fatalf("diff %d count %d", diff, len(out.Awards))
			}
			for _, a := range out.Awards {
				r := int(a.Template) - 100
				if a.Template == 200 {
					r = 4
				}
				counts[r]++
				total++
			}
		}
		var weights uint32
		for _, v := range plan.quality {
			weights += v
		}
		for r, n := range counts {
			if r < 2 || plan.quality[r] == 0 {
				t.Fatalf("boss/difficulty leaked rarity %d", r)
			}
			expected := float64(plan.quality[r]) / float64(weights)
			got := float64(n) / float64(total)
			if got < expected-.006 || got > expected+.006 {
				t.Fatalf("diff %d rarity %d got %.4f expected %.4f", diff, r, got, expected)
			}
		}
	}
}
func TestWorldMobCommonsAndRegionalPreference(t *testing.T) {
	p := worldFixture(t)
	d, _ := p.Dungeon(1)
	plan, err := makeWorldEquipmentPlan(p, d, 100, 3)
	if err != nil {
		t.Fatal(err)
	}
	hits, common := 0, 0
	favored, neutral := 0, 0
	for i := uint32(1); i < 200001; i++ {
		out, err := plan.roll(i*2246822519, 0, 3)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range out.Awards {
			hits++
			if a.Template == 100 || a.Template == 101 {
				common++
			}
			if a.Template == 200 {
				favored++
			}
			if a.Template == 104 {
				neutral++
			}
		}
	}
	if hits < 15000 || hits > 17000 || common < hits*62/100 || common > hits*68/100 {
		t.Fatalf("mob rate/common mix %d/%d", common, hits)
	}
	if favored < neutral*5 {
		t.Fatalf("region preference did not affect real drops: %d/%d", favored, neutral)
	}
	// A lower-affinity assigned epic remains reachable in this dungeon.
	if neutral == 0 {
		t.Fatal("assigned epic excluded by regional preference")
	}
}
func TestWorldEarlyThresholdAndLevelCandidates(t *testing.T) {
	p := worldFixture(t)
	d, _ := p.Dungeon(1)
	for _, level := range []int{1, 14} {
		plan, err := makeWorldEquipmentPlan(p, d, level, 3)
		if err != nil {
			t.Fatal(err)
		}
		for i := uint32(1); i < 10000; i++ {
			out, _ := plan.roll(i*2654435761, 3, 3)
			for _, a := range out.Awards {
				if a.Template != 102 && a.Template != 103 && a.Template != 106 {
					t.Fatalf("early high rarity %d", a.Template)
				}
			}
		}
	}
	p.Equipment = append(p.Equipment, catalog.WorldEquipment{ID: 999, Level: 80, Rarity: 4, Global: true})
	p.Dungeons[0].Items = append(p.Dungeons[0].Items, 999)
	p, err := catalog.NewWorldEquipmentPolicy(*p)
	if err != nil {
		t.Fatal(err)
	}
	d, _ = p.Dungeon(1)
	plan, _ := makeWorldEquipmentPlan(p, d, 79, 3)
	for _, x := range plan.pools[4] {
		if x.ID == 999 {
			t.Fatal("level-gated equipment was previewable/droppable early")
		}
	}
	plan, _ = makeWorldEquipmentPlan(p, d, 80, 3)
	found := false
	for _, x := range plan.pools[4] {
		if x.ID == 999 {
			found = true
		}
	}
	if !found {
		t.Fatal("assigned equipment still absent at its required level")
	}
}

func TestWorldGlobalAndFeaturedRoutes(t *testing.T) {
	p := worldFixture(t)
	p.Equipment = append(p.Equipment, catalog.WorldEquipment{ID: 300, Rarity: 3, Level: 1, Common: true, Global: true}, catalog.WorldEquipment{ID: 301, Rarity: 3, Level: 1, Global: true})
	p.Dungeons = append(p.Dungeons, catalog.WorldLootDungeon{ID: 2, Region: 1, Continent: 0, Items: []uint32{106, 107, 108, 200, 301}})
	p, err := catalog.NewWorldEquipmentPolicy(*p)
	if err != nil {
		t.Fatal(err)
	}
	d1, _ := p.Dungeon(1)
	d2, _ := p.Dungeon(2)
	a, err := makeWorldEquipmentPlan(p, d1, 100, 3)
	if err != nil {
		t.Fatal(err)
	}
	b, err := makeWorldEquipmentPlan(p, d2, 100, 3)
	if err != nil {
		t.Fatal(err)
	}
	target, background, foreign := 0, 0, 0
	for i := uint32(1); i <= 100000; i++ {
		out, e := a.roll(i*2654435761, 3, 3)
		if e != nil {
			t.Fatal(e)
		}
		for _, award := range out.Awards {
			if award.Template == 103 {
				target++
			}
			if award.Template == 300 {
				background++
			}
		}
		out, e = b.roll(i*2654435761, 3, 3)
		if e != nil {
			t.Fatal(e)
		}
		for _, award := range out.Awards {
			if award.Template == 103 {
				foreign++
			}
		}
	}
	// Three global candidates; one target plus a common background are
	// compared below. Their normalized share is (90+10/3)/(90+20/3).
	share := float64(target) / float64(target+background)
	if share < .96 || share > .97 || background == 0 || foreign == 0 || target < foreign*10 {
		t.Fatalf("global/featured share %.4f target=%d background=%d other dungeon=%d", share, target, background, foreign)
	}
}
