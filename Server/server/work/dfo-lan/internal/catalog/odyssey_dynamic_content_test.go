package catalog

import (
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func dynamicOdysseyTokens(tag string, values ...int32) []pvf.Token {
	out := []pvf.Token{{Type: 3, Text: tag}}
	for _, v := range values {
		out = append(out, pvf.Token{Type: 0, Value: v})
	}
	return out
}
func dynamicOdysseyGrowth() OdysseyGrowth {
	var c []pvf.Token
	add := func(tag string, values ...int32) { c = append(c, dynamicOdysseyTokens(tag, values...)...) }
	add("[grow up level on dungeon clear]", 9001, 14, 9002, 26)
	add("[/grow up level on dungeon clear]")
	add("[dungeon list by level]", 12, 9001, 20, 9002)
	add("[/dungeon list by level]")
	add("[reward info]", 14, 8101, 26, 8102)
	add("[/reward info]")
	add("[complete reward info]")
	add("[reward]", 8200)
	add("[/complete reward info]")
	add("[quest clear]")
	add("[level]", 14, 9101, 9102)
	add("[/level]")
	add("[level]", 26, 9103)
	add("[/level]")
	add("[/quest clear]")
	add("[remove clear quest]", 9102)
	add("[/remove clear quest]")
	add("[show quest]", 9201)
	add("[/show quest]")
	add("[branch quest]")
	add("[level]", 26)
	add("[quest list by job]", -1, 9201, 0, 4, 9202, 0)
	add("[/quest list by job]")
	add("[/branch quest]")
	add("[level action]")
	add("[action data]", 26)
	c = append(c, pvf.Token{Type: 6, Text: "complete"})
	add("[/action data]")
	add("[/level action]")
	return OdysseyGrowth{Source: strings.Repeat("a", 64), Definition: ScriptRecord{Path: "current.etc", SHA256: strings.Repeat("b", 64), Cells: c}, Items: map[uint32]ScriptRecord{8101: {SHA256: strings.Repeat("c", 64)}, 8102: {SHA256: strings.Repeat("d", 64)}, 8200: {SHA256: strings.Repeat("e", 64), Cells: dynamicOdysseyTokens("[booster info]")}}}
}
func TestOdysseyDynamicGrowthConsumesCurrentDeclarations(t *testing.T) {
	r := dynamicOdysseyGrowth()
	g, err := NewOdysseyGrowth(r)
	if err != nil {
		t.Fatal(err)
	}
	if g.ClearLevels[9002] != 26 || g.EntryLevels[9001] != 12 || g.Gifts[26] != 8102 || g.GraduateReward != 8200 || !reflect.DeepEqual(g.Quests.ClearedAt(26), []uint32{9101, 9103}) || !reflect.DeepEqual(g.Quests.BranchQuestsUpTo(26, 4), []uint32{9201, 9202}) {
		t.Fatalf("current tables not consumed: %+v", g)
	}
	r.Source = strings.Repeat("f", 64)
	r.Definition.SHA256 = strings.Repeat("1", 64)
	r.Items[8300] = r.Items[8200]
	for i, c := range r.Definition.Cells {
		if c.Type == 0 && c.Value == 8200 {
			r.Definition.Cells[i].Value = 8300
		}
	}
	next, err := NewOdysseyGrowth(r)
	if err != nil || next.GraduateReward != 8300 || next.Source != r.Source {
		t.Fatalf("edited source/reward rejected: %+v %v", next, err)
	}
	if err := validateOdysseyActiveQuestBindings(g.Quests, map[uint32]bool{9201: true, 9202: true}); err != nil {
		t.Fatal("historical completed IDs required active bindings", err)
	}
	if err := validateOdysseyActiveQuestBindings(g.Quests, map[uint32]bool{9201: true}); err == nil {
		t.Fatal("missing reachable branch accepted")
	}
}
func TestOdysseyDynamicGrowthRejectsMalformedCurrentTables(t *testing.T) {
	for _, kind := range []string{"unordered progression", "missing gift", "negative quest", "unclosed clear", "invalid job", "unclosed branch"} {
		t.Run(kind, func(t *testing.T) {
			r := dynamicOdysseyGrowth()
			switch kind {
			case "unordered progression":
				r.Definition.Cells[2].Value = 12
			case "missing gift":
				delete(r.Items, 8102)
			case "negative quest":
				for i, c := range r.Definition.Cells {
					if c.Value == 9101 {
						r.Definition.Cells[i].Value = -1
					}
				}
			case "invalid job":
				for i, c := range r.Definition.Cells {
					if c.Value == -1 {
						r.Definition.Cells[i].Value = -2
					}
				}
			case "unclosed clear", "unclosed branch":
				tag := "[/level]"
				if kind == "unclosed branch" {
					tag = "[/quest list by job]"
				}
				for i, c := range r.Definition.Cells {
					if c.Text == tag {
						r.Definition.Cells = append(r.Definition.Cells[:i], r.Definition.Cells[i+1:]...)
						break
					}
				}
			}
			if _, err := NewOdysseyGrowth(r); err == nil {
				t.Fatal("malformed current data accepted")
			}
		})
	}
}

const dynamicOdysseyJournal = `[chapter]
[reward]
8101 4
[/reward]
[node]
[teleport info] 6 2 100 200
[dungeon]
[index] 9001
[/dungeon]
[/node]
[chapter]
[reward]
8102 3
[/reward]
[node]
[teleport info] 6 3 150 250
[dungeon]
[index] 9002
[/dungeon]
[/node]
`

func dynamicOdysseyChapters(t *testing.T, text string) *OdysseyChapters {
	t.Helper()
	ch, err := parseOdysseyJournal(text)
	if err != nil {
		t.Fatal(err)
	}
	c := OdysseyChapters{Model: OdysseyChaptersModel, Source: pvf.ArchiveSnapshot{Checksum: strings.Repeat("1", 64)}, JournalPath: OdysseyJournalPath, DefinitionSHA: strings.Repeat("2", 64), ChapterCount: len(ch), Chapters: ch}
	seen := map[uint32]bool{}
	for _, row := range ch {
		c.DungeonCount += len(row.Dungeons)
		for _, r := range row.Rewards {
			seen[r.Template] = true
		}
	}
	c.RewardTemplate = len(seen)
	out, err := NewOdysseyChapters(c)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func TestOdysseyDynamicJournalAndRoutesConsumeAddedChapter(t *testing.T) {
	text := dynamicOdysseyJournal + "[chapter]\n[reward]\n8300 9\n[/reward]\n[node]\n[teleport info] 7 0 0 0\n[dungeon]\n[index] 9003\n[/dungeon]\n[/node]\n"
	c := dynamicOdysseyChapters(t, text)
	if c.ChapterCount != 3 || c.DungeonCount != 3 || c.RewardTemplate != 3 {
		t.Fatal("current derived counts", c)
	}
	ch, ok := c.At(3)
	if !ok || !c.IsFinal(9003) || ch.Rewards[0] != (ChapterReward{8300, 9}) {
		t.Fatal("added chapter unavailable", ch)
	}
	nodes, err := parseOdysseyJournalRoutes(text)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewOdysseyJournalRoutes(OdysseyJournalRoutes{Source: c.Source, Path: c.JournalPath, SHA256: c.DefinitionSHA, Nodes: nodes})
	if err != nil || len(r.Nodes) != 3 || r.Nodes[2].Dungeons[0] != 9003 {
		t.Fatalf("current routes rejected %+v %v", r, err)
	}
	if err = validateOdysseyRouteMembership(nodes, c.Chapters); err != nil {
		t.Fatal(err)
	}
	if err = validateOdysseyRouteMembership(nodes[:2], c.Chapters); err == nil {
		t.Fatal("omitted chapter dungeon accepted")
	}
	if err = validateOdysseyJournalBindings(c.Chapters, map[uint32]bool{9001: true, 9002: true, 9003: true}, map[uint32]bool{8101: true, 8102: true, 8300: true}); err != nil {
		t.Fatal(err)
	}
	if err = validateOdysseyJournalBindings(c.Chapters, map[uint32]bool{9001: true, 9002: true}, map[uint32]bool{8101: true, 8102: true, 8300: true}); err == nil {
		t.Fatal("missing dungeon reference accepted")
	}
	if err = validateOdysseyJournalBindings(c.Chapters, map[uint32]bool{9001: true, 9002: true, 9003: true}, map[uint32]bool{8101: true, 8102: true}); err == nil {
		t.Fatal("missing reward reference accepted")
	}
	c.Source.Checksum = strings.Repeat("f", 64)
	c.DefinitionSHA = strings.Repeat("e", 64)
	if _, err = NewOdysseyChapters(*c); err != nil {
		t.Fatal("metadata drift rejected", err)
	}
}
func TestOdysseyDynamicJournalRejectsMalformedAndRetainsEmptyReward(t *testing.T) {
	for _, bad := range []string{strings.Replace(dynamicOdysseyJournal, "8101 4", "-8101 4", 1), strings.Replace(dynamicOdysseyJournal, "8101 4", "8101 -4", 1), strings.Replace(dynamicOdysseyJournal, "8101 4", "8101 4 trailing", 1), strings.Replace(dynamicOdysseyJournal, "[/reward]", "", 1), strings.Replace(dynamicOdysseyJournal, "9002", "9001", 1), strings.Replace(dynamicOdysseyJournal, "[index] 9001", "[index] 9001\n[index] 9004", 1), strings.Repeat("[chapter]\n[dungeon]\n[index] 1\n[/dungeon]\n", 256)} {
		if _, err := parseOdysseyJournal(bad); err == nil {
			t.Fatal("malformed journal accepted", bad)
		}
	}
	c := dynamicOdysseyChapters(t, strings.Replace(dynamicOdysseyJournal, "8101 4", "", 1))
	if len(c.Chapters[0].Rewards) != 0 {
		t.Fatal("empty source reward invented")
	}
	nodes, _ := parseOdysseyJournalRoutes(dynamicOdysseyJournal)
	nodes[0].Destination[2] = 65536
	if _, err := NewOdysseyJournalRoutes(OdysseyJournalRoutes{Source: c.Source, Path: c.JournalPath, SHA256: c.DefinitionSHA, Nodes: nodes}); err == nil {
		t.Fatal("wire coordinate overflow accepted")
	}
}
func TestOdysseyDynamicCompletionPreservesOverridesAndPrunesOrphans(t *testing.T) {
	policy := OdysseyCompletionRewards{Version: 1, Honor: OdysseyCompletionItem{Template: 8500, Count: 1}, Chapters: []OdysseyCompletionChapter{{Number: 1, Rewards: []OdysseyCompletionItem{{Template: 8400, Count: 2}}}}}
	raw, _ := json.Marshal(policy)
	path := filepath.Join(t.TempDir(), "rewards.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadOdysseyCompletionRewards(path)
	if err != nil {
		t.Fatal("non-seven policy rejected", err)
	}
	c := dynamicOdysseyChapters(t, dynamicOdysseyJournal)
	bound, err := loaded.ForChapters(c)
	if err != nil || !reflect.DeepEqual(bound.At(1), []ChapterReward{{8400, 2}}) || !reflect.DeepEqual(bound.At(2), []ChapterReward{{8102, 3}}) {
		t.Fatalf("override/current source mismatch: %+v %v", bound, err)
	}
	idx := ItemIndex{Items: map[uint32]ItemIndexEntry{8400: {Kind: "stackable", StackableType: "[booster]", StackLimit: 10}, 8500: {Kind: "stackable", StackableType: "[booster]", StackLimit: 1}, 8102: {Kind: "stackable", StackableType: "[waste]", StackLimit: 10}}}
	if err = bound.ValidateItems(idx); err != nil {
		t.Fatal("native reward rejected", err)
	}
	delete(idx.Items, 8102)
	if err = bound.ValidateItems(idx); err == nil {
		t.Fatal("missing active reward accepted")
	}
	loaded.Chapters = append(loaded.Chapters, OdysseyCompletionChapter{Number: 2, Rewards: []OdysseyCompletionItem{{Template: 9999, Count: 1}}})
	small := dynamicOdysseyChapters(t, "[chapter]"+strings.Split(dynamicOdysseyJournal, "[chapter]")[1])
	pruned, err := loaded.ForChapters(small)
	if err != nil || len(pruned.Chapters) != 1 || len(pruned.At(2)) != 0 {
		t.Fatal("orphan policy activated", pruned, err)
	}
	if err = pruned.ValidateItems(idx); err != nil {
		t.Fatal("orphan reward blocked startup", err)
	}
	empty := dynamicOdysseyChapters(t, strings.Replace(dynamicOdysseyJournal, "8102 3", "", 1))
	emptyBound, err := policy.ForChapters(empty)
	if err != nil || len(emptyBound.At(2)) != 0 {
		t.Fatal("empty native reward invented", emptyBound, err)
	}
}

func TestOdysseyDynamicWeaponChoicesUseCurrentTemplateAndCategories(t *testing.T) {
	c, err := LoadOdysseyWeaponChoices("../../configs/odyssey-weapon-box-release.json")
	if err != nil {
		t.Fatal(err)
	}
	c.Source = strings.Repeat("f", 64)
	c.Definition.SHA256 = strings.Repeat("e", 64)
	c.Template = 8800
	c.Categories = c.Categories[:1]
	c.Categories[0].Items = []uint32{8801, 8802}
	current, err := ValidateOdysseyWeaponChoices(c)
	if err != nil || len(current.Categories) != 1 || current.Template != 8800 || current.Categories[0].Items[1] != 8802 {
		t.Fatal("current weapon declaration rejected", current, err)
	}
	c.Categories[0].Items = []uint32{8801, 8801}
	if _, err = ValidateOdysseyWeaponChoices(c); err == nil {
		t.Fatal("duplicate selection accepted")
	}
}
func TestOdysseyDynamicGrowthAllowsExplicitEmptyLevelGifts(t *testing.T) {
	r := dynamicOdysseyGrowth()
	start, end, ok := findSectionBounds(r.Definition.Cells, "[reward info]")
	if !ok {
		t.Fatal("fixture")
	}
	r.Definition.Cells = append(r.Definition.Cells[:start+1], r.Definition.Cells[end:]...)
	g, err := NewOdysseyGrowth(r)
	if err != nil || len(g.Gifts) != 0 || g.GraduateReward != 8200 {
		t.Fatal("empty declared gifts rejected", g, err)
	}
}

func TestOdysseyDynamicGraduationMayReuseCurrentGiftBox(t *testing.T) {
	r := dynamicOdysseyGrowth()
	r.Items[8102] = r.Items[8200]
	for i, c := range r.Definition.Cells {
		if c.Value == 8200 {
			r.Definition.Cells[i].Value = 8102
		}
	}
	g, err := NewOdysseyGrowth(r)
	if err != nil || g.GraduateReward != g.Gifts[26] {
		t.Fatal("current shared reward declaration rejected", g, err)
	}
}

func TestOdysseyDynamicGraduationRewardDoesNotInventBoxType(t *testing.T) {
	r := dynamicOdysseyGrowth()
	r.Items[8200] = ScriptRecord{SHA256: strings.Repeat("e", 64), Cells: dynamicOdysseyTokens("[equipment type]")}
	g, err := NewOdysseyGrowth(r)
	if err != nil || g.GraduateReward != 8200 {
		t.Fatal("current reward rejected by historical box assumption", g, err)
	}
}

func TestOdysseyShowHintsPreserveInactiveIDsWithoutRelaxingBranchBindings(t *testing.T) {
	r := dynamicOdysseyGrowth()
	start, end, ok := findSectionBounds(r.Definition.Cells, "[show quest]")
	if !ok {
		t.Fatal("fixture show section absent")
	}
	replacement := []pvf.Token{{Type: 0, Value: 9300}, {Type: 0, Value: 9301}}
	tokens := append([]pvf.Token(nil), r.Definition.Cells[:start+1]...)
	tokens = append(tokens, replacement...)
	tokens = append(tokens, r.Definition.Cells[end:]...)
	r.Definition.Cells = tokens
	g, err := NewOdysseyGrowth(r)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[uint32]bool{9201: true, 9202: true}
	if err = validateOdysseyActiveQuestBindings(g.Quests, ids); err != nil {
		t.Fatal("inactive show hint blocked startup", err)
	}
	if !reflect.DeepEqual(g.Quests.Show, []uint32{9300, 9301}) {
		t.Fatal("source show hints discarded", g.Quests.Show)
	}
	delete(ids, 9202)
	if err = validateOdysseyActiveQuestBindings(g.Quests, ids); err == nil {
		t.Fatal("missing reachable branch accepted")
	}
	for _, bad := range [][]int32{{-1}, {65536}, {9300, 9300}} {
		badTokens := append([]pvf.Token(nil), tokens[:start+1]...)
		for _, v := range bad {
			badTokens = append(badTokens, pvf.Token{Type: 0, Value: v})
		}
		badTokens = append(badTokens, pvf.Token{Type: 3, Text: "[/show quest]"})
		newEnd := start + 1 + len(replacement)
		badTokens = append(badTokens, tokens[newEnd+1:]...)
		r.Definition.Cells = badTokens
		if _, err = NewOdysseyGrowth(r); err == nil {
			t.Fatal("invalid raw show declaration accepted", bad)
		}
	}
}
