package gamedata

import (
	"dfolan/internal/catalog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestItemContentLoadersFailClosedWithoutNativePreparation(t *testing.T) {
	c := &Catalogs{}
	if _, err := c.LoadItemMaterials("configs/item-materials.json"); err == nil || !strings.Contains(err.Error(), "native PVF materials") {
		t.Fatalf("materials loader fell back to JSON: %v", err)
	}
	if _, err := c.LoadItemPeriods("configs/item-period-tags.json", ""); err == nil || !strings.Contains(err.Error(), "native PVF periods") {
		t.Fatalf("period loader fell back to JSON: %v", err)
	}
	if _, err := c.LoadSkinStorage("configs/skin-storage-items.json", ""); err == nil || !strings.Contains(err.Error(), "native PVF skins") {
		t.Fatalf("skin loader fell back to JSON: %v", err)
	}
	c.selected = map[string]bool{"materials": true, "periods": true, "skins": true}
	if _, err := c.LoadItemMaterials("missing"); err == nil || !strings.Contains(err.Error(), "selected PVF materials projection is not prepared") {
		t.Fatalf("selected missing materials domain did not fail closed: %v", err)
	}
	if _, err := c.LoadItemPeriods("missing", ""); err == nil || !strings.Contains(err.Error(), "selected PVF periods projection is not prepared") {
		t.Fatalf("selected missing periods domain did not fail closed: %v", err)
	}
	if _, err := c.LoadSkinStorage("missing", ""); err == nil || !strings.Contains(err.Error(), "selected PVF skins projection is not prepared") {
		t.Fatalf("selected missing skins domain did not fail closed: %v", err)
	}
}

// The migration contract is parity with the current native scripts, not with
// historical JSON values or a particular source fingerprint.
func TestCurrentPVFItemContentHistoricalFieldParity(t *testing.T) {
	archive := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if archive == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for current native item-content parity")
	}
	source, err := Open(Options{Mode: PVF, ArchivePath: filepath.Clean(archive), ExpectedChecksum: os.Getenv("DFO_PVF_CORE_TEST_SHA256"), DerivedCacheDir: testPVFCacheDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	direct, err := source.ItemCatalogs(catalog.ItemBasicOptions{Periods: true, Materials: true, Skins: true}, false, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if direct.Basics.Periods == nil || direct.Basics.Materials == nil || direct.Basics.Skins == nil {
		t.Fatal("joint native item projections are incomplete")
	}
	checksum := source.Snapshot().Checksum
	if direct.Basics.Materials.Source != checksum || direct.Basics.Periods.Source.Checksum != checksum || direct.Basics.Skins.Source.Checksum != checksum {
		t.Fatal("joint item contents are bound to another source")
	}
	assertNativeItemBindings(t, source, direct.Basics.Index)
	if direct.Basics.ScriptsRead+direct.Basics.MissingScripts != uint64(len(direct.Basics.Index.Items)) {
		t.Fatal("joint scan lost native LIST rows")
	}
	materials, err := source.ItemMaterials(direct.Basics.Index)
	if err != nil {
		t.Fatal(err)
	}
	if diff := Compare(materials, direct.Basics.Materials, 3); diff.Count != 0 {
		t.Fatalf("current native material fields differ: %+v", diff)
	}
	for _, row := range materials.Items {
		cells, err := source.archive.Tokens(row.Path)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := catalog.ItemMaterialCosts(cells)
		got, ok := direct.Basics.Materials.Materials(row.Template)
		if err != nil || !ok || !reflect.DeepEqual(expected, got) {
			t.Fatalf("material consumer %d differs from current tokens: got=%+v expected=%+v err=%v", row.Template, got, expected, err)
		}
	}
	source.ReleaseReadCaches()
	periods, err := source.ItemPeriods()
	if err != nil {
		t.Fatal(err)
	}
	if diff := Compare(periods, *direct.Basics.Periods, 3); diff.Count != 0 {
		t.Fatalf("current native period membership/order differs: %+v", diff)
	}
	source.ReleaseReadCaches()
	skins, err := source.SkinStorage()
	if err != nil {
		t.Fatal(err)
	}
	if diff := Compare(skins, *direct.Basics.Skins, 3); diff.Count != 0 {
		t.Fatalf("current native skin labels/keys/unresolved references differ: %+v", diff)
	}
	seen := map[uint32]bool{}
	for _, row := range direct.Basics.Skins.Entries {
		if seen[row.Template] || row.SkinKey() != row.SkinID || row.SkinPath == "" || row.SkinType == "" {
			t.Fatalf("skin consumer identity or label incomplete: %+v", row)
		}
		seen[row.Template] = true
	}
	for _, row := range direct.Basics.Skins.MissingSkins {
		if seen[row.Template] {
			t.Fatalf("unresolved skin exposed as a usable registration: %+v", row)
		}
	}
	t.Logf("current source=%s materials=%d periods=%d skins=%d unresolved=%d; standalone token importers and joint consumers agree without historical exports", source.Snapshot().Checksum, len(materials.Items), len(periods.Templates), len(skins.Entries), len(skins.MissingSkins))
}
