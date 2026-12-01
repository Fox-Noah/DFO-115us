package quest

import (
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/testfixture"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func normalPacingFixture() (NormalStoryPacing, catalog.QuestCatalog, catalog.Progression) {
	index, experience, body := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	q := catalog.QuestCatalog{Quests: map[uint32]catalog.QuestDefinition{}}
	q.Index.SHA256 = index
	for _, id := range []uint32{3145, 21018, 21019} {
		q.Quests[id] = catalog.QuestDefinition{ID: id, Script: catalog.ScriptRecord{Path: "test/" + strings.Repeat("q", int(id%3)+1) + ".qst", SHA256: body}}
	}
	xp := catalog.Progression{Scripts: map[string]catalog.ScriptRecord{"character/exptable.tbl": {SHA256: experience}}, Thresholds: make([]uint64, 99)}
	for i := range xp.Thresholds {
		xp.Thresholds[i] = uint64(i+1) * 1000
	}
	xp.Thresholds[98] = 5_000_000_000
	c := NormalStoryPacing{Model: NormalStoryPacingModel, IndexSHA256: index, ExperienceTableSHA256: experience,
		Combat: character.DefaultNormalCombatExperienceRules()}
	for _, item := range []struct {
		id          uint32
		reward, pol string
	}{{3145, "416", "fixed"}, {21018, "390328746", "fixed"}, {21019, "0", "none"}} {
		c.Entries = append(c.Entries, NormalStoryPacingEntry{Quest: item.id, Path: q.Quests[item.id].Script.Path,
			SHA256: body, RewardExperience: item.reward, AwardPolicy: item.pol})
	}
	return c, q, xp
}

func writeNormalPacingFixture(t *testing.T, config NormalStoryPacing) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "normal-story.json")
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNormalStoryPacingFixedRewardAndNoReplayFloor(t *testing.T) {
	config, quests, xp := normalPacingFixture()
	current := quests.Quests[3145]
	current.Script.Path, current.Script.SHA256 = "current/edited.qst", strings.Repeat("d", 64)
	quests.Quests[3145] = current
	quests.Index.SHA256 = strings.Repeat("e", 64)
	rules, err := LoadNormalStoryPacing(writeNormalPacingFixture(t, config), quests, xp)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		quest      uint32
		base, want uint32
	}{
		// A bound quest pays its authored reward verbatim, regardless of how
		// much experience the character already holds; none-policy pays 0;
		// unbound quests keep their computed base.
		{3145, 1200, 416}, {3145, 0, 416}, {21018, 77, 390328746},
		{21019, 123, 0}, {99, 321, 321},
	} {
		got, e := rules.ExperienceGain(tc.quest, tc.base)
		if e != nil || got != tc.want {
			t.Fatalf("quest %d: %d want %d err %v", tc.quest, got, tc.want, e)
		}
	}
	if !rules.WhitelistContains(3145) || rules.WhitelistContains(99) {
		t.Fatal("whitelist binding failed")
	}
	for _, completed := range [][]uint32{nil, {3145}, {3145, 21018, 21019}} {
		floor, e := rules.CompletedExperienceFloor(xp, completed)
		if e != nil || floor != 0 {
			t.Fatal("login/completed list must not create pacing XP", floor, e)
		}
	}
	var disabled *NormalStoryPacing
	if disabled.WhitelistContains(3145) {
		t.Fatal("disabled plan selected quest")
	}
	if got, e := disabled.ExperienceGain(3145, 1200); e != nil || got != 1200 {
		t.Fatal(got, e)
	}
}

func TestNormalStoryPacingRejectsMalformedBusinessConfig(t *testing.T) {
	checks := []struct {
		name  string
		alter func(*NormalStoryPacing, *catalog.QuestCatalog, *catalog.Progression)
	}{
		{"model", func(c *NormalStoryPacing, q *catalog.QuestCatalog, x *catalog.Progression) { c.Model = "old-floor" }},
		{"duplicate-id", func(c *NormalStoryPacing, q *catalog.QuestCatalog, x *catalog.Progression) {
			c.Entries = append(c.Entries, c.Entries[0])
		}},
		{"not-uint64", func(c *NormalStoryPacing, q *catalog.QuestCatalog, x *catalog.Progression) {
			c.Entries[0].RewardExperience = "18446744073709551616"
		}},
		{"non-canonical", func(c *NormalStoryPacing, q *catalog.QuestCatalog, x *catalog.Progression) {
			c.Entries[0].RewardExperience = "0416"
		}},
		{"above-uint32", func(c *NormalStoryPacing, q *catalog.QuestCatalog, x *catalog.Progression) {
			c.Entries[0].RewardExperience = "4294967296"
		}},
		{"policy", func(c *NormalStoryPacing, q *catalog.QuestCatalog, x *catalog.Progression) {
			c.Entries[0].AwardPolicy = "replay-completed"
		}},
		{"none-with-reward", func(c *NormalStoryPacing, q *catalog.QuestCatalog, x *catalog.Progression) {
			c.Entries[2].RewardExperience = "1"
		}},
		{"missing-experience-rows", func(c *NormalStoryPacing, q *catalog.QuestCatalog, x *catalog.Progression) {
			x.Thresholds = x.Thresholds[:98]
		}},
		{"rate", func(c *NormalStoryPacing, q *catalog.QuestCatalog, x *catalog.Progression) {
			c.Combat.MonsterRateDenominator = 0
		}},
	}
	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			c, q, x := normalPacingFixture()
			tc.alter(&c, &q, &x)
			if _, e := LoadNormalStoryPacing(writeNormalPacingFixture(t, c), q, x); e == nil {
				t.Fatal("invalid source accepted")
			}
		})
	}
	for _, suffix := range []string{" {}", "\ntrue"} {
		c, q, x := normalPacingFixture()
		path := writeNormalPacingFixture(t, c)
		b, _ := os.ReadFile(path)
		os.WriteFile(path, append(b, []byte(suffix)...), 0600)
		if _, e := LoadNormalStoryPacing(path, q, x); e == nil {
			t.Fatal("trailing JSON accepted")
		}
	}
	c, q, x := normalPacingFixture()
	path := writeNormalPacingFixture(t, c)
	b, _ := os.ReadFile(path)
	b = append([]byte("{\"unexpected\":1,"), b[1:]...)
	os.WriteFile(path, b, 0600)
	if _, e := LoadNormalStoryPacing(path, q, x); e == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestNormalStoryPacingAdaptsToCurrentQuestMembership(t *testing.T) {
	c, q, xp := normalPacingFixture()
	delete(q.Quests, 3145)
	q.Quests[500] = catalog.QuestDefinition{ID: 500}
	r, err := LoadNormalStoryPacing(writeNormalPacingFixture(t, c), q, xp)
	if err != nil {
		t.Fatal(err)
	}
	if r.WhitelistContains(3145) || !r.WhitelistContains(21018) {
		t.Fatal("retired overrides must be inactive and current overrides retained")
	}
	if got, err := r.ExperienceGain(500, 1234); err != nil || got != 1234 {
		t.Fatal("new current quests must retain their own reward", got, err)
	}
	c.Entries = nil
	r, err = LoadNormalStoryPacing(writeNormalPacingFixture(t, c), q, xp)
	if err != nil || r.WhitelistContains(21018) {
		t.Fatal("empty local override policy must leave current rewards active", err)
	}
	if got, err := r.ExperienceGain(21018, 4321); err != nil || got != 4321 {
		t.Fatal(got, err)
	}
	// An inactive row still has to be valid authored policy.
	c, q, xp = normalPacingFixture()
	delete(q.Quests, 3145)
	c.Entries = append(c.Entries, c.Entries[0])
	if _, err := LoadNormalStoryPacing(writeNormalPacingFixture(t, c), q, xp); err == nil {
		t.Fatal("duplicate retired policy rows were accepted")
	}
}

func TestNormalStoryPacingUint32RewardBoundary(t *testing.T) {
	c, q, x := normalPacingFixture()
	c.Entries[0].RewardExperience = "4294967295"
	r, e := LoadNormalStoryPacing(writeNormalPacingFixture(t, c), q, x)
	if e != nil {
		t.Fatal(e)
	}
	if gain, e := r.ExperienceGain(3145, 0); e != nil || gain != math.MaxUint32 {
		t.Fatal(gain, e)
	}
}

func TestNormalStoryFormalAnchorsKeepCurrentOneToOneCombat(t *testing.T) {
	q, err := catalog.LoadQuests(testfixture.CatalogPath(t, "quests"))
	if err != nil {
		t.Fatal(err)
	}
	xp, err := catalog.LoadProgression(testfixture.ProgressionPath(t))
	if err != nil {
		t.Fatal(err)
	}
	rules, err := LoadNormalStoryPacing("../../configs/normal-story-pacing.json", q, xp)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules.Entries) != 771 {
		t.Fatalf("formal anchors changed: %d", len(rules.Entries))
	}
	if rules.Combat.MonsterRateNumerator != 1 || rules.Combat.MonsterRateDenominator != 1 || rules.Combat.ClearRateNumerator != 1 || rules.Combat.ClearRateDenominator != 1 {
		t.Fatal("current combat rate changed")
	}
	for id, want := range map[uint32]uint32{3145: 1000, 4873: 672, 3146: 363} {
		got, err := rules.ExperienceGain(id, 4294967295)
		if err != nil || got != want {
			t.Fatal(id, got, want, err)
		}
	}
}
