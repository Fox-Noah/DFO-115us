package adventurecollection

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The supplied text is produced by the workspace PVF CLI for this exact
// source entry. A historical projection is optional comparison evidence,
// never a runtime content source.
func TestNativeEquipmentProjectionFromCLIText(t *testing.T) {
	path := os.Getenv("DFO_ADVENTURE_COLLECTION_TEXT")
	if path == "" {
		t.Skip("DFO_ADVENTURE_COLLECTION_TEXT unset")
	}
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseCatalog(string(text))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("items=%d conversions=%d gate=%d/%d consume=%v", len(c.Items), len(c.ForcedConvert), c.OpenQuest, c.OpenQuestState, c.DeleteMaterial)
	if historical := os.Getenv("DFO_ADVENTURE_COLLECTION_BASELINE"); historical != "" {
		raw, err := os.ReadFile(historical)
		if err != nil {
			t.Fatal(err)
		}
		var before Catalog
		if err = json.Unmarshal(raw, &before); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(c.Items, before.Items) || !reflect.DeepEqual(c.ForcedConvert, before.ForcedConvert) || c.OpenQuest != before.OpenQuest || c.OpenQuestState != before.OpenQuestState || c.DeleteMaterial != before.DeleteMaterial {
			t.Fatal("native registration projection differs from local baseline")
		}
	}
}

func TestNativePolicyAndCompressedGroupItems(t *testing.T) {
	c, err := ParseCatalog(`[delete material item] 0
[monster card collection][open quest] 123 1[/monster card collection]
[equip item collection]
[open quest] 900 2
[forced convert table] 41 42 [/forced convert table]
[group][need item index] 42 43 [/need item index][/group]
[group][need item compression][need item index] 51 52 53 [/need item index][/group]
[/equip item collection]`)
	if err != nil {
		t.Fatal(err)
	}
	if c.DeleteMaterial || c.OpenQuest != 900 || c.OpenQuestState != 2 {
		t.Fatalf("policy: %+v", c)
	}
	if len(c.Items) != 5 {
		t.Fatalf("items: %v", c.Items)
	}
	if id, ok := c.RegisteredID(41); !ok || id != 42 {
		t.Fatalf("forced conversion: %d %v", id, ok)
	}
	if _, ok := c.RegisteredID(52); !ok {
		t.Fatal("compressed display group lost a registerable template")
	}
}
