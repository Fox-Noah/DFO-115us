package catalog

import (
	"dfolan/internal/catalog/pvf"
	"os"
	"testing"
)

// Live archive probe: DFO_MC_ARCHIVE points at the inner PVF. Skipped
// otherwise so the unit suite stays hermetic.
func TestNativeMonsterCollectionLiveArchive(t *testing.T) {
	path := os.Getenv("DFO_MC_ARCHIVE")
	if path == "" {
		t.Skip("DFO_MC_ARCHIVE unset")
	}
	a, err := pvf.OpenReadOnly(pvf.Options{Path: path, MaxBytes: 1 << 30}, "")
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer a.Close()
	c, err := NativeMonsterCollection(a)
	if err != nil {
		t.Fatalf("native monster collection: %v", err)
	}
	t.Logf("collections=%d pieces=%d groups=%d rewards=%d drops=%d",
		len(c.Collections), len(c.Pieces), len(c.Groups), len(c.Rewards), len(c.Drops))
}
