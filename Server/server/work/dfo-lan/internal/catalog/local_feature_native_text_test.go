package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

// CLI supplies only the nine exact source entries needed by these domains.
// Exercise the actual native projections without opening a second PVF reader.
func TestLocalFeatureNativeCLIProjections(t *testing.T) {
	dir := os.Getenv("DFO_LOCAL_FEATURE_TEXT_DIR")
	if dir == "" {
		t.Skip("DFO_LOCAL_FEATURE_TEXT_DIR unset")
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name+".cli.txt"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	chronology, err := ParseChronologyGroups(read("chronology.cos"))
	if err != nil {
		t.Fatal(err)
	}
	defs, err := ImportAchievementDefs(read("achievements.cos"))
	if err != nil {
		t.Fatal(err)
	}
	categories, err := ImportAchievementCategories(read("categories.cos"))
	if err != nil {
		t.Fatal(err)
	}
	levels, err := ImportAchievementLevels(read("levelgroups.cos"))
	if err != nil {
		t.Fatal(err)
	}
	book := &AchievementBook{Categories: categories, Achievements: defs, Levels: levels}
	for _, def := range defs {
		if !book.HasCategory(def.Category) {
			t.Fatalf("achievement %d category missing", def.ID)
		}
	}
	collections, err := ImportMonsterCollections(read("monster.cos"))
	if err != nil {
		t.Fatal(err)
	}
	pieces, err := ImportMonsterCollectionPieces(read("pieces.cos"))
	if err != nil {
		t.Fatal(err)
	}
	groups, err := ImportMonsterCollectionGroups(read("group.cos"))
	if err != nil {
		t.Fatal(err)
	}
	rewards, err := ImportMonsterCollectionRewards(read("rewards.cos"))
	if err != nil {
		t.Fatal(err)
	}
	drops, err := ImportMonsterCollectionDrops(read("drops.cos"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = validateMonsterCollection(&MonsterCollection{Collections: collections, Pieces: pieces, Groups: groups, Rewards: rewards, Drops: drops}); err != nil {
		t.Fatal(err)
	}
	t.Logf("chronology=%d achievement=%d/%d/%d monster=%d/%d/%d rewards=%d drops=%d", len(chronology), len(categories), len(defs), len(levels), len(collections), len(pieces), len(groups), len(rewards), len(drops))
}
