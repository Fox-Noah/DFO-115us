package inventory

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func refreshFixture(t *testing.T, generation string, rows ...EquipmentDefinition) *FullEquipmentCatalog {
	t.Helper()
	prefix := filepath.Join(t.TempDir(), "equipment")
	index := FullEquipmentCatalog{Source: pvf.ArchiveSnapshot{Checksum: generation}, IndexSHA256: strings.Repeat("1", 64), Records: map[uint32]equipmentLocation{}}
	var data bytes.Buffer
	for _, d := range rows {
		s := catalog.ScriptRecord{Path: d.Path, SHA256: strings.Repeat("a", 64)}
		for tag, cells := range d.Fields {
			s.Cells = append(s.Cells, pvf.Token{Type: 3, Text: tag})
			s.Cells = append(s.Cells, cells...)
		}
		raw, _ := json.Marshal(s)
		var packed bytes.Buffer
		z := zlib.NewWriter(&packed)
		_, _ = z.Write(raw)
		_ = z.Close()
		index.Records[d.ID] = equipmentLocation{Offset: int64(data.Len()), Size: packed.Len(), SHA256: fmt.Sprintf("%x", sha256.Sum256(packed.Bytes()))}
		data.Write(packed.Bytes())
	}
	raw, _ := json.Marshal(&index)
	if err := os.WriteFile(prefix+".index.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefix+".data", data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := OpenFullEquipmentCatalog(prefix, generation)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestEquipmentRefreshPublishesSamePointerAndCurrentData(t *testing.T) {
	one, two, removed := localTestDefinition(1, 1, "[free]"), localTestDefinition(2, 1, "[free]"), localTestDefinition(3, 1, "[free]")
	old := refreshFixture(t, strings.Repeat("1", 64), one, two, removed)
	c := &EquipmentCatalog{Full: old, HellPartyPool: []EquipmentDrop{{ID: 99, Weight: 88}}}
	p := LocalDropPolicy{Version: 1, SelectionIDs: []uint32{1, 2, 3}}
	if err := ApplyLocalDropPolicy(c, p); err != nil {
		t.Fatal(err)
	}
	one.Fields["[minimum level]"][0].Value = 25
	one.Fields["[name]"] = []pvf.Token{{Type: 6, Text: "new current string"}}
	fresh := refreshFixture(t, strings.Repeat("2", 64), one, two)
	result, err := RefreshNativeEquipment(c, fresh, p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Full != old || result.Changed != 1 || result.Removed != 1 || result.Reused != 1 || !result.StringsChanged || result.Registered != 2 || result.OrdinaryPool != 2 || result.Parsed < 2 {
		t.Fatal(result)
	}
	d, err := c.Definition(1)
	if err != nil || d.Fields["[minimum level]"][0].Value != 25 {
		t.Fatal(d, err)
	}
	if len(c.HellPartyPool) != 1 || c.HellPartyPool[0].ID != 99 {
		t.Fatal("Hell changed during equipment refresh")
	}
	if _, err = c.Definition(3); err == nil {
		t.Fatal("removed current equipment still read from old source")
	}
	// A broken next generation must preserve the currently published source.
	bad := refreshFixture(t, strings.Repeat("3", 64), one, two)
	bad.Records[1] = equipmentLocation{Offset: 0, Size: 1, SHA256: strings.Repeat("0", 64)}
	if _, err = RefreshNativeEquipment(c, bad, p); err == nil {
		t.Fatal("broken generation published")
	}
	d, err = c.Definition(1)
	if err != nil || d.Fields["[minimum level]"][0].Value != 25 || c.Full.Source.Checksum != strings.Repeat("2", 64) {
		t.Fatal("failed refresh lost active source", err)
	}
}
