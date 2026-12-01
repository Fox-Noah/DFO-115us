package gamedata

import (
	"dfolan/internal/inventory"
	"os"
	"testing"
)

func TestRetiredEnhancementJSONCannotBecomeRuntimeSource(t *testing.T) {
	for _, c := range []*Catalogs{{}, {selected: map[string]bool{"enhancements": true}}} {
		if err := c.LoadEnhancements("../../configs"); err == nil {
			t.Fatal("retired enhancement JSON runtime fallback accepted")
		}
	}
}

func TestNativeEnhancementsCurrentArchiveFingerprint(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for complete native enhancement fingerprint")
	}
	s, err := Open(Options{Mode: PVF, ArchivePath: path, ExpectedChecksum: os.Getenv("DFO_PVF_CORE_TEST_SHA256"), DerivedCacheDir: "-"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	index, err := s.ItemIndex("")
	if err != nil {
		t.Fatal(err)
	}
	native, err := s.Enhancements(index, "../../configs/pvf-enhancement-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := native.Validate(); err != nil {
		t.Fatal(err)
	}
	c, err := PrepareCatalogs(CatalogInputs{Selection: "enhancements", ArchivePath: path, ArchiveChecksum: os.Getenv("DFO_PVF_CORE_TEST_SHA256"), DerivedCacheDir: "-", EnhancementPolicyPath: "../../configs/pvf-enhancement-policy.json"}, CatalogAdapters{})
	if err != nil {
		t.Fatal(err)
	}
	if c.SourceChecksum != s.Snapshot().Checksum {
		t.Fatal("enhancement source differs from independent current index")
	}
	assertCurrentNativeContent(t, "enhancement independent item index", c.Items.Items, index.Items)
	assertCurrentNativeContent(t, "all six enhancement families", c.Enhancements, native)
	if err := c.LoadEnhancements("missing-retired-json-directory"); err != nil {
		t.Fatal(err)
	}
	if card, ok := inventory.EnchantCardForBead(2600294); !ok || card != 3600 {
		t.Fatal("native bead runtime index", card)
	}
	if !inventory.IsPureGrimoire(1286) {
		t.Fatal("pure grimoire policy lost")
	}
	if count, ok := inventory.GoldMaterialCount(0); !ok || count != 10 {
		t.Fatal("reinforcement material", count)
	}
	if count, ok := inventory.AmplifyMaterialCount(9); !ok || count != 10 {
		t.Fatal("amplify material", count)
	}
	if rate, ok := inventory.GoldSuccessPercent(10); !ok || rate != 25 || inventory.AmplifySuccessPercent(4) != 70 {
		t.Fatal("enhancement runtime success policy lost")
	}
	if len(native.ReinforcementTickets) != 1196 || len(native.AmplifyTickets) != 1629 || len(native.Grimoires.Grimoires) != 433 || len(native.Enchant.Beads) != 4846 || len(native.Gold.Levels) != 255 || len(native.Amplify.Levels) != 255 {
		t.Fatal("native enhancement family coverage changed")
	}
}
