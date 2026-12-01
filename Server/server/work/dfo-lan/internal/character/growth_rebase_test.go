package character

import (
	"dfolan/internal/catalog"
	"dfolan/internal/savecontract"
	"encoding/json"
	"math"
	"math/big"
	"reflect"
	"testing"
)

func rebaseFixture(t *testing.T, level byte, total uint64, basis *GrowthExperienceBasis) (*ProgressionService, Character) {
	t.Helper()
	c := catalog.Progression{SkillPoints: map[uint16]uint16{}}
	for l := 2; l <= 100; l++ {
		c.Thresholds = append(c.Thresholds, uint64(l-1)*100)
		c.SkillPoints[uint16(l)] = 3
	}
	s := &ProgressionService{Catalog: c, Rules: GrowthRules{LevelCap: 100}, Professions: catalog.Characters{Professions: map[byte]catalog.Profession{0: {BaseGrowth: map[string]float32{"[hp max]": 1}}}}}
	state := State{Level: level, Experience: total, ExperienceBasis: basis, Attributes: map[string]float32{"[hp max]": 100, "[mp max]": 100}, SkillPoints: [2]uint16{7, 9}, SourcePath: "old.chr", SourceSHA256: "historical"}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	fields["inventory"] = json.RawMessage(`{"gold":123}`)
	fields["future"] = json.RawMessage(`{"keep":true}`)
	raw, _ = json.Marshal(fields)
	return s, Character{WireID: 10, State: raw}
}

func rebaseDecoded(t *testing.T, role Character) State {
	t.Helper()
	var state State
	if err := json.Unmarshal(role.State, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestGrowthRebaseTableChangesPreserveLevelProgress(t *testing.T) {
	for _, tc := range []struct {
		name  string
		scale uint64
		want  uint64
	}{{"higher", 2, 300}, {"lower", 1, 75}} {
		t.Run(tc.name, func(t *testing.T) {
			s, role := rebaseFixture(t, 2, 150, &GrowthExperienceBasis{Level: 2, Floor: 100, Next: 200})
			for i := range s.Catalog.Thresholds {
				if tc.name == "higher" {
					s.Catalog.Thresholds[i] *= tc.scale
				} else {
					s.Catalog.Thresholds[i] /= 2
				}
			}
			before := append([]byte(nil), role.State...)
			next, result, err := s.ApplyGain(role, 0)
			if err != nil || result.Level != 2 || result.Experience != tc.want || result.SkillPointGain != 0 {
				t.Fatal(result, err)
			}
			state := rebaseDecoded(t, next)
			if state.ExperienceRebase == nil || state.ExperienceRebase.PreviousExperience != 150 || state.ExperienceRebase.PreviousBasis.Floor != 100 || state.AdventureEarnedExperience != 0 || state.Attributes["[hp max]"] != 100 || state.SkillPoints != [2]uint16{7, 9} {
				t.Fatal(state)
			}
			if string(before) != string(role.State) {
				t.Fatal("input mutated")
			}
			replayed, _, err := s.ApplyGain(next, 0)
			if err != nil || string(replayed.State) != string(next.State) {
				t.Fatal("rebase not idempotent", err)
			}
			up, crossed, err := s.ApplyGain(next, s.Catalog.Thresholds[1]-tc.want)
			if err != nil || crossed.Level != 3 || crossed.SkillPointGain != 3 {
				t.Fatal(crossed, err)
			}
			updated := rebaseDecoded(t, up)
			if updated.Attributes["[hp max]"] != 101 || updated.SkillPoints != [2]uint16{10, 12} || updated.AdventureEarnedExperience != s.Catalog.Thresholds[1]-tc.want || !reflect.DeepEqual(updated.ExperienceRebase, state.ExperienceRebase) {
				t.Fatal(updated)
			}
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(up.State, &fields)
			if string(fields["inventory"]) != `{"gold":123}` || string(fields["future"]) != `{"keep":true}` {
				t.Fatal("other fields lost")
			}
		})
	}
}

func TestGrowthRebaseLegacyBoundsAndGrandfatheredLevel(t *testing.T) {
	for _, tc := range []struct {
		level       byte
		total, want uint64
	}{{2, 5, 100}, {2, 3000, 199}, {100, 15000, 15000}, {115, 0, 0}} {
		s, role := rebaseFixture(t, tc.level, tc.total, nil)
		next, result, err := s.ApplyGain(role, 0)
		if err != nil || result.Level != tc.level || result.Experience != tc.want || result.SkillPointGain != 0 {
			t.Fatal(tc, result, err)
		}
		state := rebaseDecoded(t, next)
		if tc.total != tc.want && (state.ExperienceRebase == nil || state.ExperienceRebase.PreviousExperience != tc.total) {
			t.Fatal("legacy total not audited", state)
		}
		if state.Attributes["[hp max]"] != 100 || state.SkillPoints != [2]uint16{7, 9} {
			t.Fatal("adaptation awarded growth", state)
		}
		if tc.level >= 100 {
			_, got, err := s.ApplyGain(next, 100000)
			if err != nil || got.Level != tc.level || got.SkillPointGain != 0 || got.Experience != tc.want+100000 {
				t.Fatal("cap or grandfather ledger changed", got, err)
			}
		}
	}
	s, role := rebaseFixture(t, 1, 0, nil)
	_, result, err := s.ApplyGain(role, 100000)
	if err != nil || result.Level != 100 || result.SkillPointGain != 99*3 {
		t.Fatal("formal cap changed", result, err)
	}
}

func TestGrowthRebaseIntegerPrecisionAndOverflow(t *testing.T) {
	c := catalog.Progression{Thresholds: []uint64{math.MaxUint64 - 20, math.MaxUint64 - 1}}
	old := &GrowthExperienceBasis{Level: 1, Next: math.MaxUint64 - 100}
	got, _, _ := RebaseGrowthExperience(c, GrowthRules{LevelCap: 2}, 1, old.Next-1, old)
	want := new(big.Int).Mul(new(big.Int).SetUint64(old.Next-1), new(big.Int).SetUint64(c.Thresholds[0]))
	want.Div(want, new(big.Int).SetUint64(old.Next))
	if got != want.Uint64() || got >= c.Thresholds[0] {
		t.Fatal("wide integer ratio rounded across threshold", got)
	}
	c.Thresholds = []uint64{math.MaxUint64}
	if _, err := AddGrowthExperience(c, GrowthRules{LevelCap: 2}, 2, 0, 1); err == nil {
		t.Fatal("adapted total overflow accepted")
	}
}

func TestGrowthRebaseTargetGrantUsesAdaptedTotal(t *testing.T) {
	s, role := rebaseFixture(t, 2, 150, &GrowthExperienceBasis{Level: 2, Floor: 100, Next: 200})
	for i := range s.Catalog.Thresholds {
		s.Catalog.Thresholds[i] *= 2
	}
	next, err := s.AdminLevel(role, 3)
	if err != nil {
		t.Fatal(err)
	}
	state := rebaseDecoded(t, next)
	if state.Level != 3 || state.Experience != 400 || state.AdventureEarnedExperience != 100 {
		t.Fatal(state)
	}
	t.Setenv("DFO_ODYSSEY_MODE", "1")
	s.Odyssey = &catalog.OdysseyGrowth{}
	role.ConfigVersion = savecontract.Identity()
	next, err = s.ApplyOdysseyTarget(role, 3)
	if err != nil {
		t.Fatal(err)
	}
	state = rebaseDecoded(t, next)
	if state.Level != 3 || state.Experience != 400 || state.AdventureEarnedExperience != 100 {
		t.Fatal("Odyssey over-awarded the adapted target", state)
	}
}
