package catalog

import (
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/testfixture"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCurrentGrandFloresQuestPrerequisites(t *testing.T) {
	c, e := LoadQuests(testfixture.CatalogPath(t, "quests"))
	if e != nil {
		t.Fatal(e)
	}
	for id, pre := range map[uint32]uint32{4873: 3145, 3146: 4873, 3147: 3146, 3148: 3147, 3149: 3148, 3150: 3149} {
		d := c.Quests[id]
		if len(d.Prerequisites) != 1 || d.Prerequisites[0] != pre {
			t.Fatalf("quest%d source prerequisite missing: %v", id, d.Prerequisites)
		}
	}
	if c.Quests[4873].MinimumLevel != 5 || c.Quests[4873].Kind != "[meet npc]" {
		t.Fatal("next quest source level/type changed")
	}
}

func TestQuestCurrentImagineLevelAndDeclaredCollisions(t *testing.T) {
	for _, id := range []uint32{3870, 73} {
		cells := []pvf.Token{{Type: 3, Text: "[imagine level]"}, {Type: 0, Value: 9}, {Type: 3, Text: "[collision quest]"}, {Type: 0, Value: 88}}
		q := QuestCatalog{Source: pvf.ArchiveSnapshot{Checksum: strings.Repeat("a", 64)}, Quests: map[uint32]QuestDefinition{id: {ID: id, ImagineLevel: 99, Collisions: []uint32{3871, 3873}, Script: ScriptRecord{Cells: cells}}}}
		path := filepath.Join(t.TempDir(), "quests.json")
		write := func() {
			t.Helper()
			raw, err := json.Marshal(q)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
		write()
		got, err := LoadQuests(path)
		if err != nil {
			t.Fatal(err)
		}
		if got.Quests[id].ImagineLevel != 9 || !reflect.DeepEqual(got.Quests[id].Collisions, []uint32{88}) {
			t.Fatal("current declarations were replaced by stale projection or ID policy", got.Quests[id])
		}
		cells[1].Value = 12
		cells[3].Value = 91
		write()
		got, err = LoadQuests(path)
		if err != nil || got.Quests[id].ImagineLevel != 12 || !reflect.DeepEqual(got.Quests[id].Collisions, []uint32{91}) {
			t.Fatal(got, err)
		}
	}
}
