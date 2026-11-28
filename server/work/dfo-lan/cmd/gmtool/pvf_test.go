package main

import (
	"dfolan/internal/catalog"
	"dfolan/internal/managementdata"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeNameUsesActualReferenceAndLiteral(t *testing.T) {
	ix := &ItemIndex{byID: map[uint32]int{}, namesClient: NameTable{"name_1": "wrong ID name", "name_99": "actual alias", "chn_name_2": "中文引用"}}
	ix.push(IndexItem{ID: 1, Kind: "equipment", Name: "native alias", NameKey: "name_99", NativeName: true})
	ix.push(IndexItem{ID: 2, Kind: "equipment", Name: "native chn", NameKey: "chn_name_2", NativeName: true})
	ix.push(IndexItem{ID: 3, Kind: "stackable", Name: "literal name", NativeName: true})
	if ix.items[0].Name != "actual alias" || ix.items[1].Name != "中文引用" || ix.items[2].Name != "literal name" {
		t.Fatal(ix.items)
	}
}

func TestCatalogMetadataUsesPreparedGrantCatalog(t *testing.T) {
	s := &server{index: &ItemIndex{items: []ItemEntry{{ID: 7, Kind: "stackable", Type: "[material]"}, {ID: 9, Kind: "equipment", Type: "[coat]"}}}, loot: catalog.LootCatalog{Items: map[uint32]catalog.LootItem{0: {Kind: "stackable"}, 7: {Kind: "stackable"}, 8: {Kind: "equipment"}}}}
	w := httptest.NewRecorder()
	s.handleCatalogMetadata(w, httptest.NewRequest("GET", "/api/catalog-metadata", nil))
	var got struct {
		Items      map[uint32][2]string `json:"items"`
		Stackables []uint32             `json:"stackables"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 || got.Items[9][1] != "[coat]" || len(got.Stackables) != 1 || got.Stackables[0] != 7 {
		t.Fatal(got)
	}
}

func TestNativeGMSourceOnly(t *testing.T) {
	archive := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if archive == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE; DFO_PVF_CORE_TEST_SHA256 is optional")
	}
	// Existing but invalid projections must not be consumed by native GM preparation.
	// This also catches fallback readers that silently accept a missing projection.
	retired := t.TempDir()
	projection := func(name string) string {
		path := filepath.Join(retired, name)
		if err := os.WriteFile(path, []byte("invalid retired projection"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	p := paths{itemIndex: projection("index.json"), equipCatalog: projection("equipment.json"), equipmentSlots: projection("slots.json"), lootCatalog: projection("loot.json"), namesClient: "../../../../../gm-tool/configs/names.client.json", namesZH: "does-not-exist/translation.json", namesEN: "does-not-exist/english.json", bagRules: "../../configs/inventory.next29.json"}
	f := managementdata.Flags{Mode: "pvf", ArchivePath: archive, Checksum: os.Getenv("DFO_PVF_CORE_TEST_SHA256"), DropPolicy: "../../configs/pvf-drop-policy.json"}
	d, err := prepareNativeGMData(p, f)
	if err != nil {
		t.Fatal(err)
	}
	defer d.awarder.Equipment.Full.Close()
	if d.index.Source() != "pvf" {
		t.Fatal("native source replaced", d.index.Source())
	}
	if entry, ok := d.index.Get(0); !ok || entry.Grantable {
		t.Fatal("gold exposed as grant item", entry)
	}
	if entry, ok := d.index.Get(100050791); !ok || entry.Kind != "equipment" {
		t.Fatal("native equipment missing", entry)
	}

	// Current native LIST IDs and script fields are the contract. Historical JSON
	// scalar values must not constrain an edited live archive or overwrite it.
	source, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	bindings, err := source.ItemIndex("")
	if err != nil {
		t.Fatal(err)
	}
	if d.index.Count() != len(bindings.Items) {
		t.Fatalf("native LIST scope differs: GM=%d source=%d", d.index.Count(), len(bindings.Items))
	}
	checked := 0
	err = source.VisitItemDisplay(bindings, func(native catalog.ItemDisplay) error {
		got, ok := d.index.Get(native.ID)
		if !ok {
			return fmt.Errorf("native item %d missing from GM", native.ID)
		}
		kind, itemType, level := native.Kind, native.StackableType, int32(0)
		if kind == "avatar" {
			kind = "equipment"
		}
		if kind == "equipment" {
			itemType = native.EquipmentType
			if native.MinimumLevel > 0 {
				level = native.MinimumLevel
			}
		}
		if got.Kind != kind || got.Grade != native.Grade || got.Rarity != native.Rarity || got.Type != itemType || got.Level != level {
			return fmt.Errorf("native item %d scalar/slot projection differs: GM=%+v source=%+v", native.ID, got, native)
		}
		if got.Stackable != (kind == "stackable") || got.Grantable != (native.ID != 0) {
			return fmt.Errorf("native item %d classification/grantability differs: %+v", native.ID, got)
		}
		// Optional translation overlays use the script's actual name reference;
		// they cannot replace its native name with an ID-generated alias.
		name := native.Name
		if overlay := d.index.namesClient[native.NameKey]; overlay != "" {
			name = overlay
		} else if overlay := d.index.namesZH[native.NameKey]; overlay != "" {
			name = overlay
		}
		if got.Name != name || got.NameEN != native.Name {
			return fmt.Errorf("native item %d name reference projection differs: GM=%q/%q source=%q key=%q", native.ID, got.Name, got.NameEN, native.Name, native.NameKey)
		}
		checked++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked != len(bindings.Items) {
		t.Fatalf("incomplete native display validation: checked=%d source=%d", checked, len(bindings.Items))
	}
	t.Logf("verified %d current native source entries against GM scalars, slots, names and grantability; invalid retired projections were unused; no storage accessed", checked)
}
