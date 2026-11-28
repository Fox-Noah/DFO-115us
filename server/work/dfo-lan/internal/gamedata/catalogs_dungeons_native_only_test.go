package gamedata

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"fmt"
	"os"
	"testing"
)

func TestRetiredDungeonJSONCannotSupplyRuntimeContent(t *testing.T) {
	c := &Catalogs{}
	if _, err := c.LoadDungeons("old-dungeons.json"); err == nil {
		t.Fatal("dungeon JSON runtime fallback accepted")
	}
}

func TestNativeDungeonsCurrentArchiveFingerprint(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for complete native dungeon fingerprint")
	}
	c, err := PrepareCatalogs(CatalogInputs{Selection: "dungeons", ArchivePath: path, ArchiveChecksum: os.Getenv("DFO_PVF_CORE_TEST_SHA256"), DerivedCacheDir: "-", DungeonPath: "missing-dungeons.json", ScenePolicyPath: "../../configs/pvf-scene-policy.json"}, CatalogAdapters{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Dungeons.CloseMapSource()
	d, err := c.LoadDungeons("missing-dungeons.json")
	if err != nil {
		t.Fatal(err)
	}
	full, err := d.ExpandedMaps()
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPVFScenePolicy("../../configs/pvf-scene-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range append(append([]uint32(nil), p.Training...), p.Disabled...) {
		if _, ok := full.Dungeons[id]; ok {
			t.Fatalf("excluded dungeon %d admitted", id)
		}
	}
	a := currentNativeArchive(t, path)
	world, err := catalog.ImportWorldRuntime(a)
	if err != nil {
		t.Fatal(err)
	}
	excluded := append(append([]uint32(nil), p.Training...), p.Disabled...)
	// Import all current LIST and world-gate IDs eagerly, independently of
	// PrepareCatalogs' compact/lazy map consumer and after its owner closes.
	direct, err := catalog.ImportFullDungeons(a, world, excluded)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Dungeons) == 0 || len(full.Maps) == 0 || c.SourceChecksum != a.Snapshot().Checksum {
		t.Fatal("incomplete current dungeon scope/source")
	}
	// Timestamps, path and cache counters do not affect game content.
	full.Source = pvf.ArchiveSnapshot{Checksum: full.Source.Checksum}
	direct.Source = pvf.ArchiveSnapshot{Checksum: direct.Source.Checksum}
	assertCurrentNativeContent(t, "all dungeon definitions, maps and diagnostics", full, direct)
	t.Logf("%d dungeons, %d maps, %d diagnostics match current independent index; source=%s", len(full.Dungeons), len(full.Maps), len(full.Skipped), c.SourceChecksum)
}

// Historical diagnostic normalization is retained only for its audit regression.
// The old exporter rejected these fourteen missing-basis scripts. The current
// parser already accepts them, but training is separate and ten are disabled.
// Normalize only their obsolete diagnostic text; every other diagnostic and
// every gameplay field still participates in the complete comparison.
func normalizeOldDungeonBasisDiagnostics(c catalog.DungeonCatalog, p pvfScenePolicy) catalog.DungeonCatalog {
	obsolete := map[string]bool{}
	for _, id := range append(append([]uint32(nil), p.Training...), p.Disabled...) {
		obsolete[fmt.Sprintf("dungeon %d: invalid [basis level]", id)] = true
	}
	kept := make([]string, 0, len(c.Skipped))
	for _, diagnostic := range c.Skipped {
		if !obsolete[diagnostic] {
			kept = append(kept, diagnostic)
		}
	}
	c.Skipped = kept
	return c
}
