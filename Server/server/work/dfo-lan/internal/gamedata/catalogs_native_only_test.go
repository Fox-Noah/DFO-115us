package gamedata

import (
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/inventory"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Read the current protected archive through the production read-only entry.
// A release audit may explicitly pin it; normal tests compare current content.
func currentNativeArchive(t *testing.T, path string) pvf.Reader {
	t.Helper()
	a, err := pvf.OpenReadOnly(pvf.Options{Path: path, MaxBytes: DefaultMaxBytes, ClientDir: os.Getenv("DFO_CLIENT_DIR")}, os.Getenv("DFO_PVF_CORE_TEST_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a
}

func assertCurrentNativeContent(t *testing.T, name string, actual, direct any) {
	t.Helper()
	got, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(direct)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(got) != sha256.Sum256(want) {
		t.Fatalf("%s differs from independent current native parse", name)
	}
	t.Logf("%s complete current content: %x", name, sha256.Sum256(got))
}

func assertCurrentNativeContentQuiet(t *testing.T, name string, actual, direct any) {
	t.Helper()
	got, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(direct)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(got) != sha256.Sum256(want) {
		t.Fatalf("%s differs from current native parse", name)
	}
}

// Even a valid old export cannot re-enable the retired runtime content path.
func TestRetiredCommerceJSONCannotSupplyRuntimeContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old-export.json")
	if err := os.WriteFile(path, []byte(`{"items":{},"boxes":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c := &Catalogs{}
	if _, err := c.LoadBooster(path, path); err == nil {
		t.Fatal("booster JSON fallback was accepted")
	}
	if _, err := c.LoadShopPrices(path, "old"); err == nil {
		t.Fatal("price JSON fallback was accepted")
	}
	if _, err := c.LoadSelectionBoxes(path); err == nil {
		t.Fatal("selection JSON fallback was accepted")
	}
	c.Boosters = map[uint32]catalog.BoosterDefinition{7: {Template: 7}}
	c.Prices = &catalog.ShopPrices{Source: "native"}
	if b, err := c.LoadBooster(path, path); err != nil || b.Definitions[7].Template != 7 {
		t.Fatal("prepared native booster was not used", err)
	}
	if _, err := c.LoadShopPrices(path, "foreign"); err == nil {
		t.Fatal("foreign price source accepted")
	}
}

func TestRetiredItemAndEquipmentJSONCannotSupplyRuntimeContent(t *testing.T) {
	c := &Catalogs{}
	if _, err := c.OpenFullEquipment("old-export", "old"); err == nil {
		t.Fatal("equipment export fallback accepted")
	}
	loot := &catalog.LootCatalog{}
	if err := c.SupplementStackables(loot, "old-export.json"); err == nil {
		t.Fatal("item export fallback accepted")
	}
	s := &Source{mode: JSON}
	if _, err := s.ItemIndex("old-export.json"); err == nil {
		t.Fatal("JSON source supplied item bindings")
	}
}

func TestRetiredWorldAndQuestJSONCannotSupplyRuntimeContent(t *testing.T) {
	c := &Catalogs{}
	s := &Source{mode: JSON}
	if _, err := c.LoadWorld("old-world.json"); err == nil {
		t.Fatal("world JSON runtime fallback accepted")
	}
	if _, err := c.LoadQuests("old-quests.json"); err == nil {
		t.Fatal("quest JSON runtime fallback accepted")
	}
	if _, err := s.World("old-world.json"); err == nil {
		t.Fatal("JSON source supplied world content")
	}
	if _, err := s.Quests("old-quests.json"); err == nil {
		t.Fatal("JSON source supplied quest content")
	}
	c.World = &catalog.WorldCatalog{}
	c.Quests = &catalog.QuestCatalog{}
	if _, err := c.LoadWorld("missing.json"); err != nil {
		t.Fatal("prepared native world ignored", err)
	}
	if _, err := c.LoadQuests("missing.json"); err != nil {
		t.Fatal("prepared native quests ignored", err)
	}
}

func TestNativeWorldQuestsCurrentArchiveFingerprint(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for complete native world/quest fingerprints")
	}
	// Baseline verification must no longer discover these retired exports.
	c, err := PrepareCatalogs(CatalogInputs{Selection: "world,quests", ArchivePath: path, ArchiveChecksum: os.Getenv("DFO_PVF_CORE_TEST_SHA256"), DerivedCacheDir: "-", WorldPath: "missing-world.json", QuestPath: "missing-quests.json"}, CatalogAdapters{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Quests.Close()
	w, q := c.World, c.Quests
	t.Logf("current native scope: areas=%d towns=%d quests=%d NPC moves=%d placements=%d returns=%d", len(w.Areas), len(w.Towns), len(q.Quests), len(w.NPCMoves), len(w.NPCPlaces), len(w.EpisodeReturns))

	a := currentNativeArchive(t, path)
	if c.SourceChecksum != a.Snapshot().Checksum {
		t.Fatal("prepared world/quest source differs from current archive")
	}
	directWorld, err := catalog.ImportWorldRuntime(a)
	if err != nil {
		t.Fatal(err)
	}
	directWorld.Favor, err = catalog.ImportNPCFavorRules(a)
	if err != nil {
		t.Fatal(err)
	}
	wantWorld, gotWorld := directWorld, *w
	wantWorld.Source = pvf.ArchiveSnapshot{Checksum: directWorld.Source.Checksum}
	gotWorld.Source = pvf.ArchiveSnapshot{Checksum: w.Source.Checksum}
	assertCurrentNativeContent(t, "world fields and indexes", gotWorld, wantWorld)
	directQuests, err := catalog.ImportQuests(a)
	if err != nil {
		t.Fatal(err)
	}
	assertCurrentNativeContent(t, "quest index", q.Index, directQuests.Index)
	if len(q.Quests) != len(directQuests.Quests) {
		t.Fatal("quest index coverage differs")
	}
	// PrepareCatalogs closes its import owner and retains a lazy reader. Compare
	// every complete definition, including cells omitted from the runtime view.
	for id, want := range directQuests.Quests {
		got, err := q.Definition(id)
		if err != nil {
			t.Fatalf("quest %d: %v", id, err)
		}
		if got.ID != id {
			t.Fatalf("quest %d identity differs", id)
		}
		assertCurrentNativeContentQuiet(t, want.Script.Path, got, want)
	}
	t.Logf("%d complete quest definitions and current indexes match source=%s", len(q.Quests), c.SourceChecksum)
}

func TestNativeItemEquipmentCurrentArchiveFingerprint(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for complete item/equipment binding fingerprints")
	}
	c, err := PrepareCatalogs(CatalogInputs{Selection: "items,equipment", ArchivePath: path, ArchiveChecksum: os.Getenv("DFO_PVF_CORE_TEST_SHA256"), DerivedCacheDir: "-"}, CatalogAdapters{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Equipment.Close()
	a := currentNativeArchive(t, path)
	index, err := catalog.ImportItemIndex(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := index.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(c.Items.Items) != 599771 || c.SourceChecksum != a.Snapshot().Checksum {
		t.Fatal("native item scope/source differs", len(c.Items.Items))
	}
	assertCurrentNativeContent(t, "item metadata", c.Items.Items, index.Items)
	assertCurrentNativeContent(t, "item source indexes", c.Items.IndexHashes, index.IndexHashes)
	projection, err := inventory.ProjectPVFEquipment(a, index)
	if err != nil {
		t.Fatal(err)
	}
	if err := inventory.ValidatePVFEquipmentProjection(a, projection); err != nil {
		t.Fatal(err)
	}
	if c.Equipment.RecordCount() != len(projection.Bindings) || c.Equipment.IndexSHA256 != projection.IndexSHA256 {
		t.Fatal("complete equipment LIST binding differs from current index")
	}
	for _, binding := range projection.Bindings {
		if !c.Equipment.HasDefinition(binding.ID) {
			t.Fatalf("equipment binding %d missing", binding.ID)
		}
	}
	t.Logf("%d items and %d current equipment bindings; source=%s", len(index.Items), len(projection.Bindings), c.SourceChecksum)
}

// Compare every commerce field with direct current source import; retired JSON
// exports cannot become runtime content or freeze subsequent local PVF edits.
func TestNativeCommerceCurrentArchiveFingerprint(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for complete native content fingerprints")
	}
	c, err := PrepareCatalogs(CatalogInputs{Selection: "items,boosters,prices,selection-boxes", ArchivePath: path, ArchiveChecksum: os.Getenv("DFO_PVF_CORE_TEST_SHA256"), DerivedCacheDir: "-"}, CatalogAdapters{})
	if err != nil {
		t.Fatal(err)
	}
	a := currentNativeArchive(t, path)
	index, err := catalog.ImportItemIndex(a)
	if err != nil {
		t.Fatal(err)
	}
	assertCurrentNativeContent(t, "commerce independent item index", c.Items.Items, index.Items)
	boosters, err := catalog.ImportBoosters(a, index)
	if err != nil {
		t.Fatal(err)
	}
	assertCurrentNativeContent(t, "boosters", c.Boosters, boosters)
	prices, err := catalog.ImportShopPrices(a, index)
	if err != nil {
		t.Fatal(err)
	}
	assertCurrentNativeContent(t, "prices", c.Prices, prices)
	selection, err := catalog.ImportSelectionBoxes(a, index, catalog.SelectionBoxPolicy{Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Archive read timestamps/cache counters differ between independent opens.
	// Keep the actual checksum and compare every selection gameplay field.
	gotSelection, wantSelection := *c.SelectionBoxes, *selection
	gotSelection.Source = pvf.ArchiveSnapshot{Checksum: gotSelection.Source.Checksum}
	wantSelection.Source = pvf.ArchiveSnapshot{Checksum: wantSelection.Source.Checksum}
	assertCurrentNativeContent(t, "selection boxes, fixed, unparsed and rejected", gotSelection, wantSelection)
	if c.SourceChecksum != a.Snapshot().Checksum || len(c.Boosters) == 0 || len(c.Prices.Items) == 0 || len(c.SelectionBoxes.Boxes) == 0 {
		t.Fatal("incomplete current commerce source")
	}
	if _, err := c.LoadBooster("missing-export", "missing-index"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.LoadShopPrices("missing-export", c.SourceChecksum); err != nil {
		t.Fatal(err)
	}
	if _, err := c.LoadSelectionBoxes("missing-export"); err != nil {
		t.Fatal(err)
	}
}
