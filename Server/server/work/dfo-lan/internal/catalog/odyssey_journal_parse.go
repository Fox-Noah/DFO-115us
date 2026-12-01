package catalog

import (
	"crypto/sha256"
	"dfolan/internal/catalog/pvf"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const OdysseyJournalPath = "contents/2026/aradodyssey/etc/aradodysseyjournal.cos"

func ImportOdysseyChapters(a pvf.Reader) (*OdysseyChapters, error) {
	if a == nil {
		return nil, fmt.Errorf("Odyssey source mismatch")
	}
	raw, e := a.ReadRaw(OdysseyJournalPath)
	if e != nil {
		return nil, e
	}
	text, e := a.ReadText(OdysseyJournalPath)
	if e != nil {
		return nil, e
	}
	chapters, e := parseOdysseyJournal(text)
	if e != nil {
		return nil, e
	}
	c := OdysseyChapters{Model: OdysseyChaptersModel, Source: a.Snapshot(), JournalPath: OdysseyJournalPath, DefinitionSHA: fmt.Sprintf("%x", sha256.Sum256(raw)), Chapters: chapters, ChapterCount: len(chapters)}
	refs := map[uint32]bool{}
	for _, ch := range chapters {
		c.DungeonCount += len(ch.Dungeons)
		for _, r := range ch.Rewards {
			refs[r.Template] = true
		}
	}
	c.RewardTemplate = len(refs)
	if err := validateOdysseyJournalReferences(a, chapters); err != nil {
		return nil, err
	}
	return NewOdysseyChapters(c)
}

var (
	chapterSplit = regexp.MustCompile(`(?m)^\[chapter\]\s*$`)
	rewardBlock  = regexp.MustCompile(`(?s)\[reward\](.*?)\[/reward\]`)
	dungeonBlock = regexp.MustCompile(`(?s)\[dungeon\](.*?)\[/dungeon\]`)
	indexLine    = regexp.MustCompile(`(?m)^\s*\[index\]\s*(\d+)[ \t\r]*$`)
)

func parseOdysseyJournal(text string) ([]OdysseyChapter, error) {
	parts := chapterSplit.Split(text, -1)
	if len(parts) < 2 || len(parts)-1 > 255 {
		return nil, fmt.Errorf("journal has no [chapter] block")
	}
	var out []OdysseyChapter
	seen := map[uint32]uint8{}
	for i, body := range parts[1:] {
		ch := OdysseyChapter{Number: uint8(i + 1)}
		blocks := rewardBlock.FindAllStringSubmatch(body, -1)
		if len(blocks) > 1 || strings.Count(body, "[reward]") != len(blocks) || strings.Count(body, "[/reward]") != len(blocks) {
			return nil, fmt.Errorf("chapter %d: invalid reward block", ch.Number)
		}
		if len(blocks) == 1 {
			fields := strings.Fields(blocks[0][1])
			if len(fields)%2 != 0 {
				return nil, fmt.Errorf("chapter %d: unpaired reward values", ch.Number)
			}
			for i := 0; i < len(fields); i += 2 {
				t, e1 := strconv.ParseUint(fields[i], 10, 32)
				n, e2 := strconv.ParseUint(fields[i+1], 10, 32)
				if e1 != nil || e2 != nil || t == 0 || n == 0 {
					return nil, fmt.Errorf("chapter %d: invalid reward pair %q %q", ch.Number, fields[i], fields[i+1])
				}
				ch.Rewards = append(ch.Rewards, ChapterReward{Template: uint32(t), Count: uint32(n)})
			}
		}

		if strings.Count(body, "[dungeon]") != len(dungeonBlock.FindAllStringSubmatch(body, -1)) || strings.Count(body, "[/dungeon]") != strings.Count(body, "[dungeon]") {
			return nil, fmt.Errorf("chapter %d: unclosed dungeon", ch.Number)
		}
		for _, blk := range dungeonBlock.FindAllStringSubmatch(body, -1) {
			matches := indexLine.FindAllStringSubmatch(blk[1], -1)
			if len(matches) != 1 || strings.Count(blk[1], "[index]") != 1 {
				return nil, fmt.Errorf("chapter %d: [dungeon] without [index]", ch.Number)
			}
			id, e := strconv.ParseUint(matches[0][1], 10, 32)
			if e != nil || id == 0 {
				return nil, fmt.Errorf("chapter %d: bad dungeon index %q", ch.Number, matches[0][1])
			}
			if prev, dup := seen[uint32(id)]; dup {
				return nil, fmt.Errorf("dungeon %d appears in chapters %d and %d", id, prev, ch.Number)
			}
			seen[uint32(id)] = ch.Number
			ch.Dungeons = append(ch.Dungeons, uint32(id))
		}
		if len(ch.Dungeons) == 0 {
			return nil, fmt.Errorf("chapter %d: no dungeons", ch.Number)
		}
		// Final is the chapter's last dungeon in source order — the journal
		// lists the story path, and chapter 5 genuinely runs 968,967,969,...
		ch.Final = ch.Dungeons[len(ch.Dungeons)-1]
		out = append(out, ch)
	}
	return out, nil
}

// Current list bindings validate references, without importing unrelated scripts.
func odysseyNativeIDs(a pvf.Reader, list string) (map[uint32]bool, error) {
	script, err := ReadScript(a, list)
	if err != nil {
		return nil, err
	}
	rows, err := ParseIndex(script.Cells)
	if err != nil {
		return nil, err
	}
	ids := map[uint32]bool{}
	for _, row := range rows {
		ids[row.ID] = true
	}
	return ids, nil
}
func validateOdysseyJournalBindings(chapters []OdysseyChapter, dungeons, items map[uint32]bool) error {
	for _, ch := range chapters {
		for _, id := range ch.Dungeons {
			if !dungeons[id] {
				return fmt.Errorf("Odyssey chapter %d missing dungeon reference %d", ch.Number, id)
			}
		}
		for _, r := range ch.Rewards {
			if !items[r.Template] {
				return fmt.Errorf("Odyssey chapter %d missing reward reference %d", ch.Number, r.Template)
			}
		}
	}
	return nil
}
func validateOdysseyJournalReferences(a pvf.Reader, chapters []OdysseyChapter) error {
	dungeons, err := odysseyNativeIDs(a, "list/dungeon.lst")
	if err != nil {
		return err
	}
	items, err := odysseyNativeIDs(a, "list/stackable.lst")
	if err != nil {
		return err
	}
	equipment, err := odysseyNativeIDs(a, "list/equipment.lst")
	if err != nil {
		return err
	}
	for id := range equipment {
		items[id] = true
	}
	return validateOdysseyJournalBindings(chapters, dungeons, items)
}
