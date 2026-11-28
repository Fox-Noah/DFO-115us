package loot

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"os"
	"testing"
)

func TestBleedingMineCurrentCTPSourceShape(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("local archive not configured")
	}
	a, err := catalog.OpenTestArchiveCached(path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rules, err := a.CTP("contents/2025/bleedingmine/etc/bleedingmine.ctp")
	if err != nil {
		t.Fatal(err)
	}
	rewards, err := a.CTP("contents/2025/bleedingmine/etc/bleedingminerewardscript.ctp")
	if err != nil {
		t.Fatal(err)
	}
	groups, preset, revive, err := importMineGroups(rules, rewards)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) == 0 || len(groups) > MineGroupCapacity {
		t.Fatal("native group capacity lost")
	}
	for _, group := range groups {
		if len(group.Dungeons) == 0 || len(group.Dungeons) > MineStageCapacity || len(group.Fame) != len(group.Dungeons) || len(group.StageBoxes) != len(group.Dungeons) {
			t.Fatal("native typed slot closure lost")
		}
	}
	indices := mineChildren(rules, rules.RecordsOf("[bleeding mine dungeon preset data]")[0].Index, "[index]")[0].Floats()
	if len(indices) != 1 || float64(preset) != indices[0] || float64(revive) != rules.RecordsOf("[revival use second]")[0].Floats()[0] {
		t.Fatal("preset/revive differs from current source declaration")
	}
}

func mineCTPFixture(groups, stages int) (*pvf.CTPTable, *pvf.CTPTable) {
	rules, rewards := &pvf.CTPTable{}, &pvf.CTPTable{}
	add := func(table *pvf.CTPTable, parent int, name string, cells ...pvf.CTPCell) int {
		index := len(table.Records)
		table.Records = append(table.Records, pvf.CTPRecord{Index: index, Parent: parent, Name: name, Cells: cells})
		return index
	}
	number := func(value uint32) pvf.CTPCell { return pvf.CTPCell{Kind: "float", Float: float64(value)} }
	text := func(value string) pvf.CTPCell { return pvf.CTPCell{Kind: "name", Name: value} }
	root := add(rules, -1, "[bleeding mine dungeon slot info]")
	preset := add(rules, -1, "[bleeding mine dungeon preset data]")
	add(rules, preset, "[index]", number(12))
	add(rules, -1, "[revival use second]", number(17))
	var boxes, chances []pvf.CTPCell
	groupBoxRow := add(rules, -1, "[monster piece by difficulty]")
	for group := 0; group < groups; group++ {
		names := []string{"easy", "medium", "hard", "unknown"}
		name := names[group]
		slot := add(rules, root, "[dungeon slot info]")
		add(rules, slot, "[difficulty]", text(name))
		for stage := 0; stage < stages; stage++ {
			info := add(rules, slot, "[info]")
			add(rules, info, "[fame]", number(uint32(10+group*10+stage)))
			data := add(rules, preset, "[data]")
			add(rules, data, "[difficulty]", text(name))
			add(rules, data, "[sequence]", number(uint32(stage)))
			add(rules, data, "[dungeon index]", number(uint32(100+group*10+stage)))
			boxes = append(boxes, number(uint32(group*MineStageCapacity+stage)), number(uint32(80+group*10+stage)))
		}
		rules.Records[groupBoxRow].Cells = append(rules.Records[groupBoxRow].Cells, text(name), number(uint32(200+group)))
		chances = append(chances, number(uint32(group)), number(uint32(2+group*3)))
	}
	add(rewards, -1, "[dungeon clear reward]", boxes...)
	add(rewards, -1, "[give bind chance]", chances...)
	add(rewards, -1, "[max bind chance]", number(7))
	return rules, rewards
}

func TestBleedingMineCurrentDeclarationsReplaceStockCounts(t *testing.T) {
	rules, rewards := mineCTPFixture(2, 2)
	groups, preset, revive, err := importMineGroups(rules, rewards)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || len(groups[0].Dungeons) != 2 || preset != 12 || revive != 17 || groups[1].Fame[1] != 21 || groups[1].Dungeons[1] != 111 || groups[1].StageBoxes[1] != 91 || groups[1].CombineChance != 5 {
		t.Fatal("current CTP declaration was replaced with stock values")
	}
	r := BleedingMineRewards{Source: "1111111111111111111111111111111111111111111111111111111111111111", Groups: groups, Preset: preset, RevivalSeconds: revive, Boxes: map[uint32][]BleedingMineDraw{}, Items: map[uint32]catalog.LootItem{42: {ID: 42}}, BossBoxes: map[uint32]uint32{}}
	r.Combine.Maximum = 7
	for _, group := range groups {
		r.StageBoxes = append(r.StageBoxes, group.StageBoxes...)
		r.GroupBoxes = append(r.GroupBoxes, group.GroupBox)
		r.Combine.Chances = append(r.Combine.Chances, group.CombineChance)
		for stage, id := range group.Dungeons {
			r.BossBoxes[id] = group.StageBoxes[stage]
		}
	}
	for _, id := range append(append([]uint32{}, r.StageBoxes...), r.GroupBoxes...) {
		r.Items[id] = catalog.LootItem{ID: id}
		r.Boxes[id] = []BleedingMineDraw{{Draws: 1, Candidates: []BleedingMineChoice{{Template: 42, Weight: 1, Count: 1}}}}
	}
	validated, err := NewBleedingMineRewards(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := validated.EarnCombine(4, 1)
	if err != nil || got != 7 {
		t.Fatalf("source maximum7/chance5 ignored: %d %v", got, err)
	}
	validated.Combine.Maximum = 2
	got, err = validated.EarnCombine(7, 1)
	if err != nil || got != 7 {
		t.Fatal("lower current max erased earned saved progress")
	}
	if _, err = validated.Group(2); err == nil {
		t.Fatal("undeclared source group accepted")
	}
}

func TestBleedingMineRejectsUnrepresentableOrBrokenCurrentDeclarations(t *testing.T) {
	for _, shape := range [][2]int{{4, 2}, {2, 5}, {0, 2}, {2, 0}} {
		rules, rewards := mineCTPFixture(shape[0], shape[1])
		if _, _, _, err := importMineGroups(rules, rewards); err == nil {
			t.Fatalf("unrepresentable %v accepted", shape)
		}
	}
	for _, kind := range []string{"duplicate stage key", "missing stage", "unknown chance group", "duplicate chance group"} {
		rules, rewards := mineCTPFixture(2, 2)
		switch kind {
		case "duplicate stage key":
			rewards.Records[0].Cells[2].Float = 0
		case "missing stage":
			rewards.Records[0].Cells = rewards.Records[0].Cells[:6]
		case "unknown chance group":
			rewards.Records[1].Cells[2].Float = 2
		case "duplicate chance group":
			rewards.Records[1].Cells[2].Float = 0
		}
		if _, _, _, err := importMineGroups(rules, rewards); err == nil {
			t.Fatalf("%s accepted", kind)
		}
	}
}

func TestBleedingMineRemovedMiddleGroupKeepsNativeIdentity(t *testing.T) {
	rules, rewards := mineCTPFixture(2, 2)
	for i := range rules.Records {
		for n := range rules.Records[i].Cells {
			if rules.Records[i].Cells[n].Name == "medium" {
				rules.Records[i].Cells[n].Name = "hard"
			}
		}
	}
	rewards.Records[0].Cells[4].Float = 8
	rewards.Records[0].Cells[6].Float = 9
	rewards.Records[1].Cells[2].Float = 2
	groups, _, _, err := importMineGroups(rules, rewards)
	if err != nil {
		t.Fatal(err)
	}
	r := &BleedingMineRewards{Groups: groups}
	hard, err := r.Group(2)
	if err != nil || hard.Difficulty != "hard" || hard.StageBoxes[1] != 91 {
		t.Fatal("removed medium group shifted hard into wire group1")
	}
	if _, err = r.Group(1); err == nil {
		t.Fatal("removed group1 was silently reintroduced")
	}
}
