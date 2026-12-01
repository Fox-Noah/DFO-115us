package character

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"

	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTalentV3PreservesExtraSPBothPresetsAndRefundsOnlyPaidRanks(t *testing.T) {
	for job := byte(0); job < 17; job++ {
		s, adv := revisionFixture(job)
		st := State{Level: 19, Advancement: adv, Awakening: 3, TalentSkillVersion: 2,
			InitialSkills: []int32{1, 1, 1}, SkillPoints: [2]uint16{7, 9},
			LearnedSkills: [2]map[uint16]byte{{2: 3, 3: 2, 5: 1}, {2: 2, 3: 1}},
			SkillSlots:    [2]map[uint16]uint16{{2: 6, 3: 7}, {2: 8}}, TechniquePoints: [2]uint16{4, 3}}
		raw, _ := json.Marshal(st)
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(raw, &fields)
		fields["unrelated_inventory"] = json.RawMessage(`{"preserve":123}`)
		raw, _ = json.Marshal(fields)
		role := Character{Profession: job, State: raw}
		next, changed, err := s.CompactSkillState(role)
		if err != nil || !changed {
			t.Fatalf("job%d: %v", job, err)
		}
		var out State
		_ = json.Unmarshal(next, &out)
		// Both gain 36 earned points. Tree0 refunds two paid ranks of the
		// native skill and two excess-cost points; tree1 refunds one each.
		if out.SkillPoints != [2]uint16{47, 47} || out.TalentSkillVersion != 3 ||
			out.LearnedSkills[0][2] != 0 || out.LearnedSkills[1][2] != 0 ||
			out.LearnedSkills[0][3] != 2 || out.LearnedSkills[1][3] != 1 || out.LearnedSkills[0][5] != 1 {
			t.Fatalf("job%d: wrong points or retained allocation: %+v", job, out)
		}
		if !reflect.DeepEqual(st.SkillSlots, out.SkillSlots) || st.TechniquePoints != out.TechniquePoints ||
			!reflect.DeepEqual(st.InitialSkills, out.InitialSkills) || st.Awakening != out.Awakening {
			t.Fatal("shortcut/native floor or other progression changed")
		}
		var after map[string]json.RawMessage
		_ = json.Unmarshal(next, &after)
		if string(after["unrelated_inventory"]) != string(fields["unrelated_inventory"]) {
			t.Fatal("unrelated state changed")
		}
		role.State = next
		again, repeated, err := s.CompactSkillState(role)
		if err != nil || repeated || string(again) != string(next) {
			t.Fatal("v3 migration repeated")
		}
	}
}

func TestTalentV1CanMigrateThroughNativeFloorAndV3Once(t *testing.T) {
	s, adv := revisionFixture(0)
	st := State{Level: 19, Advancement: adv, TalentSkillVersion: 1, InitialSkills: []int32{1, 1, 1},
		SkillPoints: [2]uint16{7, 9}, LearnedSkills: [2]map[uint16]byte{{2: 3}, {2: 1}},
		SkillSlots: [2]map[uint16]uint16{{2: 6}, {2: 8}}}
	raw, _ := json.Marshal(st)
	next, changed, err := s.CompactSkillState(Character{Profession: 0, State: raw})
	if err != nil || !changed {
		t.Fatal(err)
	}
	var out State
	_ = json.Unmarshal(next, &out)
	// Old skill2 charges were [2,1,1] / [2], all now part of a free one-rank
	// native grant. Neither page's shortcut nor unrelated balance is reset.
	if out.SkillPoints != [2]uint16{47, 47} || len(out.LearnedSkills[0]) != 0 || len(out.LearnedSkills[1]) != 0 ||
		!reflect.DeepEqual(out.SkillSlots, st.SkillSlots) || out.TalentSkillVersion != 3 {
		t.Fatalf("wrong chained migration: %+v", out)
	}
}

// Optional source integration uses only the precise edited scripts, through
// the production text parser/learning-field reader. Ordinary CI needs no game
// archive or local project path.
func TestTalentV3CurrentRevisionSource(t *testing.T) {
	planPath, scriptRoot := os.Getenv("DFO_TALENT_REVISION_PLAN"), os.Getenv("DFO_SCRIPT_ROOT")
	if planPath == "" || scriptRoot == "" {
		t.Skip("current source paths not supplied")
	}
	var plan struct {
		Revisions []struct {
			Job     byte    `json:"job"`
			Skill   uint16  `json:"skill"`
			Path    string  `json:"path"`
			OldCap  int     `json:"old_cap"`
			NewCap  byte    `json:"new_cap"`
			OldCost []int32 `json:"old_cost"`
			NewCost []int32 `json:"new_cost"`
		} `json:"revisions"`
	}
	raw, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	read := func(path string) []pvf.Token {
		data, err := os.ReadFile(filepath.Join(scriptRoot, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		tokens, err := pvf.ParseScriptText(data)
		if err != nil {
			t.Fatal(err)
		}
		return tokens
	}
	policy, err := readTalentPolicy(talentPolicyReader{cells: read("etc/talentskillpolicy.etc")})
	if err != nil {
		t.Fatal(err)
	}
	sp := read("etc/sptable.etc")
	var points []int32
	for _, token := range sp {
		if token.Type == 0 {
			points = append(points, token.Value)
		}
	}
	if len(points) != 400 {
		t.Fatalf("SP source has %d integers", len(points))
	}
	for i := 0; i < len(points); i += 2 {
		if points[i] != int32(i/2+1) || points[i+1] != int32(policy.levelPoints()) {
			t.Fatal("SP table and talent policy disagree")
		}
	}
	s := &Service{Catalog: catalog.Characters{Professions: map[byte]catalog.Profession{}},
		Learning: &LearningCatalog{Talent: policy, index: map[byte]map[uint16]LearningDefinition{}}}
	states := map[byte]State{}
	want := map[byte][2]int{}
	for _, row := range plan.Revisions {
		if s.Learning.index[row.Job] == nil {
			s.Learning.index[row.Job] = map[uint16]LearningDefinition{}
			s.Catalog.Professions[row.Job] = catalog.Profession{}
			states[row.Job] = State{Level: 100, TalentSkillVersion: 2, SkillPoints: [2]uint16{700, 900},
				LearnedSkills: [2]map[uint16]byte{{65000: 2}, {65000: 2}},
				SkillSlots:    [2]map[uint16]uint16{{65000: 123}, {65000: 124}}}
			want[row.Job] = [2]int{898, 1098}
		}
		def := LearningDefinition{Job: row.Job, ID: row.Skill, Fields: LearnableSkillFields(read(row.Path))}
		actualCost := def.Ints("[purchase cost]")
		matches := len(actualCost) == len(row.NewCost)
		for i, cost := range actualCost {
			if i >= len(row.NewCost) || int32(cost) != row.NewCost[i] {
				matches = false
			}
		}
		if !matches {
			t.Fatalf("actual skill cost differs: job%d skill%d", row.Job, row.Skill)
		}
		revision, ok := policy.Revisions[row.Job][row.Skill]
		if !ok || revision.Cap != row.NewCap || !reflect.DeepEqual(revision.OldCosts, row.OldCost) {
			t.Fatalf("policy differs: job%d skill%d", row.Job, row.Skill)
		}
		s.Learning.index[row.Job][row.Skill] = def
		st, expected := states[row.Job], want[row.Job]
		for tree := 0; tree < 2; tree++ {
			rank := row.OldCap
			if rank > 3-tree {
				rank = 3 - tree
			}
			st.LearnedSkills[tree][row.Skill] = byte(rank)
			st.SkillSlots[tree][row.Skill] = row.Skill
			retained := rank
			if row.NewCap > 0 && retained > int(row.NewCap) {
				retained = int(row.NewCap)
			}
			oldPaid, newPaid := 0, 0
			for lv := 1; lv <= rank; lv++ {
				i := lv - 1
				if i >= len(row.OldCost) {
					i = len(row.OldCost) - 1
				}
				oldPaid += int(row.OldCost[i])
			}
			for lv := 1; lv <= retained; lv++ {
				i := lv - 1
				if i >= len(row.NewCost) {
					i = len(row.NewCost) - 1
				}
				newPaid += int(row.NewCost[i])
			}
			if oldPaid > newPaid {
				expected[tree] += oldPaid - newPaid
			}
		}
		states[row.Job], want[row.Job] = st, expected
	}
	for job, state := range states {
		raw, _ := json.Marshal(state)
		role := Character{Profession: job, State: raw}
		next, changed, err := s.CompactSkillState(role)
		if err != nil || !changed {
			t.Fatalf("job%d: %v", job, err)
		}
		var out State
		_ = json.Unmarshal(next, &out)
		expected := want[job]
		if policy.Version == 4 {
			if out.SkillPoints != [2]uint16{199, 199} || len(out.LearnedSkills[0]) != 0 || len(out.LearnedSkills[1]) != 0 ||
				len(out.SkillSlots[0]) != 0 || len(out.SkillSlots[1]) != 0 {
				t.Fatalf("job%d: current development reset mismatch: %+v", job, out)
			}
		} else {
			if out.SkillPoints != [2]uint16{uint16(expected[0]), uint16(expected[1])} ||
				!reflect.DeepEqual(out.SkillSlots, state.SkillSlots) || out.LearnedSkills[0][65000] != 2 || out.LearnedSkills[1][65000] != 2 {
				t.Fatalf("job%d: actual source refund/allocation mismatch: %+v", job, out)
			}
		}
		role.State = next
		if _, repeated, err := s.CompactSkillState(role); err != nil || repeated {
			t.Fatalf("job%d: current source migration repeated", job)
		}
	}
	t.Logf("current source: %d real revisions, %d professions, both presets, all 200 SP levels matched", len(plan.Revisions), len(states))
}

func TestTalentV4PolicyAndDevelopmentReset(t *testing.T) {
	tokens := []pvf.Token{
		{Type: 3, Text: "[version]"}, {Type: 0, Value: 4},
		{Type: 3, Text: "[initial skill points]"}, {Type: 0, Value: 1},
		{Type: 3, Text: "[skill points per level]"}, {Type: 0, Value: 2},
		{Type: 3, Text: "[managed skills]"}, {Type: 0, Value: 0}, {Type: 0, Value: 3},
	}
	p, err := readTalentPolicy(talentPolicyReader{cells: tokens})
	if err != nil || p.budget(20) != 39 || p.budget(100) != 199 {
		t.Fatalf("wrong v4 policy: %+v / %v", p, err)
	}
	for job := byte(0); job < 17; job++ {
		for previous := uint8(0); previous < 4; previous++ {
			s, adv := revisionFixture(job)
			s.Learning.Talent.Version, s.Learning.Talent.PerLevel = 4, 2
			st := State{Level: 20, Advancement: adv, Awakening: 3, TalentSkillVersion: previous,
				SkillPoints: [2]uint16{14, 58}, LearnedSkills: [2]map[uint16]byte{{2: 3, 3: 2, 65000: 1}, {3: 3}},
				SkillSlots: [2]map[uint16]uint16{{1: 0, 3: 1, 65000: 2}, {3: 3}}, TechniquePoints: [2]uint16{4, 3}}
			raw, _ := json.Marshal(st)
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(raw, &fields)
			fields["inventory"] = json.RawMessage(`{"keep":123}`)
			raw, _ = json.Marshal(fields)
			role := Character{Profession: job, State: raw}
			next, changed, err := s.CompactSkillState(role)
			if err != nil || !changed {
				t.Fatalf("job%d v%d: %v", job, previous, err)
			}
			var out State
			_ = json.Unmarshal(next, &out)
			if out.SkillPoints != [2]uint16{39, 39} || out.TalentSkillVersion != 4 ||
				len(out.LearnedSkills[0]) != 0 || len(out.LearnedSkills[1]) != 0 || out.TechniquePoints != st.TechniquePoints ||
				out.SkillSlots[0][3] != 0 || len(out.SkillSlots[1]) != 0 {
				t.Fatalf("job%d v%d: wrong reset: %+v", job, previous, out)
			}
			if !reflect.DeepEqual(out.InitialSkills, s.Catalog.Professions[job].InitialSkills) {
				t.Fatal("native initial skills changed")
			}
			var after map[string]json.RawMessage
			_ = json.Unmarshal(next, &after)
			if string(after["inventory"]) != string(fields["inventory"]) {
				t.Fatal("inventory changed")
			}
			role.State = next
			if again, repeated, err := s.CompactSkillState(role); err != nil || repeated || string(again) != string(next) {
				t.Fatal("v4 reset repeated")
			}
		}
	}
}
