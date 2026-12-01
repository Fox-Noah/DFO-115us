package loot

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
)

func changedOdysseyDropInputs() (*catalog.OdysseyChapters, catalog.ItemIndex, []OdysseyChapterDropPolicy) {
	chapters := &catalog.OdysseyChapters{
		Source: pvf.ArchiveSnapshot{Checksum: "current-journal-generation"}, DefinitionSHA: "changed-journal",
		JournalPath: catalog.OdysseyJournalPath,
		Chapters: []catalog.OdysseyChapter{
			{Number: 8, Final: 108, Rewards: []catalog.ChapterReward{{Template: 1008, Count: 2}}},
			{Number: 2, Final: 102, Rewards: []catalog.ChapterReward{{Template: 1002, Count: 1}}},
			{Number: 9, Final: 109, Rewards: []catalog.ChapterReward{{Template: 1009, Count: 1}}},
		},
	}
	index := catalog.ItemIndex{Source: chapters.Source, Items: map[uint32]catalog.ItemIndexEntry{
		1008: {ID: 1008, Kind: "stackable", StackableType: "[booster selection]"},
		1002: {ID: 1002, Kind: "stackable", StackableType: "[booster]"},
		1009: {ID: 1009, Kind: "stackable", StackableType: "[booster selection]"},
	}}
	// Deliberately reordered: 7 was removed, 9 has no local drop policy.
	return chapters, index, []OdysseyChapterDropPolicy{
		{Chapter: 7, Rate: 10000, Enabled: true},
		{Chapter: 2, Rate: 10000, Enabled: true},
		{Chapter: 8, Rate: 2500, Enabled: true},
	}
}

func TestOdysseyNativeDropTracksCurrentChapters(t *testing.T) {
	chapters, index, policy := changedOdysseyDropInputs()
	d, err := ImportOdysseyChapterDrop(chapters, index, policy)
	if err != nil {
		t.Fatal(err)
	}
	if d.Source != chapters.Source || d.DefinitionSHA != chapters.DefinitionSHA || len(d.Drops) != 2 {
		t.Fatalf("current source/policy pairing: %+v", d)
	}
	line, ok := d.DropFor(108)
	if !ok || line != (ChapterDropLine{Chapter: 8, Final: 108, Template: 1008, Rate: 2500, Enabled: true}) {
		t.Fatalf("policy was not paired by chapter ID: %+v", line)
	}
	for _, final := range []uint32{102, 107, 109} {
		awards, next, err := d.Roll(42, final)
		if err != nil || len(awards) != 0 || next != 42 {
			t.Fatalf("undeclared box/unconfigured/orphan drop is not inert: final=%d awards=%v seed=%d err=%v", final, awards, next, err)
		}
	}
	if _, exists := d.DropFor(109); exists {
		t.Fatal("new chapter acquired an unconfigured local reward")
	}
	for seed := uint32(0); seed < 1000; seed++ {
		rng := RNG{seed}
		hit := rng.Next(10000) < 2500
		awards, next, err := d.Roll(seed, 108)
		if err != nil || next != rng.Seed || len(awards) != boolCount(hit) {
			t.Fatalf("configured probability changed: %v %d %v", awards, next, err)
		}
		if hit && awards[0] != (Award{Template: 1008, Amount: 1}) {
			t.Fatalf("local final-lord count changed into journal completion count: %v", awards)
		}
	}
	without, err := ImportOdysseyChapterDrop(chapters, index, nil)
	if err != nil || without.Enabled() || len(without.Drops) != 0 {
		t.Fatalf("missing local policy blocked current catalog or invented drops: %+v %v", without, err)
	}
}

func boolCount(v bool) int {
	if v {
		return 1
	}
	return 0
}

func TestOdysseyNativeDropRejectsMalformedRules(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*catalog.OdysseyChapters, *catalog.ItemIndex, *[]OdysseyChapterDropPolicy)
	}{
		{"zero chapter", func(_ *catalog.OdysseyChapters, _ *catalog.ItemIndex, p *[]OdysseyChapterDropPolicy) {
			(*p)[0].Chapter = 0
		}},
		{"duplicate policy", func(_ *catalog.OdysseyChapters, _ *catalog.ItemIndex, p *[]OdysseyChapterDropPolicy) {
			*p = append(*p, (*p)[0])
		}},
		{"probability overflow", func(_ *catalog.OdysseyChapters, _ *catalog.ItemIndex, p *[]OdysseyChapterDropPolicy) {
			(*p)[0].Rate = 10001
		}},
		{"enabled zero rate", func(_ *catalog.OdysseyChapters, _ *catalog.ItemIndex, p *[]OdysseyChapterDropPolicy) {
			(*p)[0].Rate = 0
		}},
		{"missing reward ID", func(_ *catalog.OdysseyChapters, i *catalog.ItemIndex, _ *[]OdysseyChapterDropPolicy) {
			delete(i.Items, 1008)
		}},
		{"duplicate final", func(c *catalog.OdysseyChapters, _ *catalog.ItemIndex, _ *[]OdysseyChapterDropPolicy) {
			c.Chapters[1].Final = c.Chapters[0].Final
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, i, p := changedOdysseyDropInputs()
			tc.edit(c, &i, &p)
			if _, err := ImportOdysseyChapterDrop(c, i, p); err == nil {
				t.Fatal("invalid policy/reference accepted")
			}
		})
	}
	if _, err := ImportOdysseyChapterDrop(nil, catalog.ItemIndex{}, nil); err == nil {
		t.Fatal("nil journal accepted")
	}
}

func TestOdysseyNativeCurrentDropAndCurrency(t *testing.T) {
	a := catalog.OpenNativeArchive(t)
	chapters, err := catalog.ImportOdysseyChapters(a)
	if err != nil {
		t.Fatal(err)
	}
	index, err := catalog.ImportItemIndex(a)
	if err != nil {
		t.Fatal(err)
	}
	var policy struct {
		Drops []OdysseyChapterDropPolicy `json:"odyssey_chapter_drops"`
		Coins OdysseyCurrencyPolicy      `json:"odyssey_currency"`
	}
	raw, err := os.ReadFile("../../configs/pvf-mine-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	d, err := ImportOdysseyChapterDrop(chapters, index, policy.Drops)
	if err != nil {
		t.Fatal(err)
	}
	byChapter := map[uint8]OdysseyChapterDropPolicy{}
	for _, p := range policy.Drops {
		byChapter[p.Chapter] = p
	}
	expectedRows := 0
	for _, ch := range chapters.Chapters {
		p, configured := byChapter[ch.Number]
		line, exists := d.DropFor(ch.Final)
		if !configured {
			if exists {
				t.Fatalf("chapter %d unconfigured drop: %+v", ch.Number, line)
			}
			continue
		}
		expectedRows++
		var selection uint32
		for _, reward := range ch.Rewards {
			if index.Items[reward.Template].StackableType == "[booster selection]" {
				selection = reward.Template
				break
			}
		}
		want := ChapterDropLine{Chapter: ch.Number, Final: ch.Final, Template: selection, Rate: p.Rate, Enabled: p.Enabled && selection != 0}
		if !exists || line != want {
			t.Fatalf("native chapter %d: got %+v want %+v", ch.Number, line, want)
		}
		if line.Enabled {
			awards, _, err := d.Roll(42, ch.Final)
			if err != nil || (line.Rate == 10000 && !reflect.DeepEqual(awards, []Award{{Template: selection, Amount: 1}})) {
				t.Fatalf("native final-lord award: %v %v", awards, err)
			}
		}
	}
	if len(d.Drops) != expectedRows || d.Source.Checksum != a.Snapshot().Checksum || d.DefinitionSHA != chapters.DefinitionSHA {
		t.Fatal("native source/count does not reflect current journal")
	}
	coins, err := ImportOdysseyCurrency(a, index, policy.Coins)
	if err != nil {
		t.Fatal(err)
	}
	if coins.Source != a.Snapshot().Checksum || coins.Rates != policy.Coins.Rates || coins.Templates != policy.Coins.Templates {
		t.Fatalf("currency source/policy changed: %+v", coins)
	}
	t.Logf("current native Odyssey: chapters=%d configured drops=%d enabled=%d currency templates=%d", len(chapters.Chapters), len(d.Drops), len(enabledChapters(d)), len(coins.Items))
}
