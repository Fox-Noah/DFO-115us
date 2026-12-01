package legion

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/inventory"
)

func apocalypseNativeGearFixture(t *testing.T) (catalog.ItemIndex, *inventory.EquipmentCatalog, ApocalypseFlipGearPolicy) {
	t.Helper()
	p, err := ReadApocalypseFlipGearPolicy("../../configs/apocalypse-flip-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	p.ExcludedEquipmentIDs = []uint32{8}
	sum := strings.Repeat("a", 64)
	index := catalog.ItemIndex{Source: pvf.ArchiveSnapshot{Checksum: sum}, Items: map[uint32]catalog.ItemIndexEntry{}}
	var rows []inventory.EquipmentDefinition
	for id := uint32(1); id <= 12; id++ {
		d := inventory.EquipmentDefinition{ID: id, Path: fmt.Sprintf("equipment/%d.equ", id), SHA256: sum, Fields: map[string][]pvf.Token{
			"[grade]": {{Type: 0, Value: 100}}, "[minimum level]": {{Type: 0, Value: 100}},
			"[rarity]": {{Type: 0, Value: 4}}, "[equipment type]": {{Type: 6, Text: "[weapon]"}},
			"[attach type]": {{Type: 6, Text: "[free]"}}, "[durability]": {{Type: 0, Value: 35}},
		}}
		switch id {
		case 1:
			d.Fields["[rarity]"][0].Value = 2
			d.Fields["[grade]"][0].Value = 90
			d.Fields["[minimum level]"][0].Value = 90
		case 2, 10:
			d.Fields["[rarity]"][0].Value = 2
		case 3:
			d.Fields["[rarity]"][0].Value = 3
			d.Fields["[attach type]"][0].Text = "[trade]"
		case 4:
			d.Fields["[attach type]"][0].Text = "[trade delete]"
		case 5:
			d.Fields["[minimum level]"][0].Value = 115
			d.Fields["[grade]"][0].Value = 115
		case 6:
			d.Fields["[equipment type]"][0].Text = "[oath]"
		case 7:
			d.Fields["[attach type]"][0].Text = "[sealing]"
		case 9:
			delete(d.Fields, "[durability]")
		case 11, 12:
			d.Fields["[minimum level]"][0].Value = 95
			d.Fields["[correction equipped level]"] = []pvf.Token{{Type: 0, Value: 5}}
			if id == 12 {
				d.Fields["[correction equipped level]"][0].Value = 10
			}
		}
		if id == 10 {
			d.Fields["[equipment type]"][0].Text = "[ring]"
			delete(d.Fields, "[durability]")
		}
		rows = append(rows, d)
		index.Items[id] = catalog.ItemIndexEntry{ID: id, Kind: "equipment"}
	}
	c, err := inventory.NewEquipmentCatalog(inventory.EquipmentCatalog{Source: index.Source, Rows: rows}, sum)
	if err != nil {
		t.Fatal(err)
	}
	return index, c, p
}

// This fixture adapter mirrors composition-root wiring; legion production
// imports no inventory types and only consumes its own projection contract.
func apocalypseNativeGearResolver(equipment *inventory.EquipmentCatalog) ApocalypseFlipEquipmentResolver {
	return func(id uint32, level byte) (ApocalypseFlipEquipment, bool, error) {
		v, ok, err := equipment.RewardPoolProjection(id, level)
		return ApocalypseFlipEquipment{
			Grade: v.Grade, Rarity: v.Rarity, EquipmentType: v.EquipmentType,
			AttachType: v.AttachType, HasDurability: v.HasDurability,
		}, ok, err
	}
}

func TestApocalypseNativeGearCurrentPolicyAndWearTier(t *testing.T) {
	index, equipment, p := apocalypseNativeGearFixture(t)
	pool, err := BuildApocalypseFlipGearPool(index, apocalypseNativeGearResolver(equipment), p, 100)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]uint32{{2, 10}, {3}, {4, 11}}
	for i, tier := range pool.Tiers {
		if !reflect.DeepEqual(tier.Templates, want[i]) || tier.Weight != []int{15, 35, 50}[i] {
			t.Fatalf("current policy/wear scope changed: %+v", pool)
		}
	}
	if pool.Level != 100 || pool.Source.Checksum != equipment.Source.Checksum || !ApocalypseFlipGearConfigured(pool) {
		t.Fatal("current cap/source unavailable", pool)
	}
	// All eligible unique templates are consumed once, retaining the existing
	// roll's per-run deduplication and tier exhaustion behavior.
	rolled := ApocalypseRollFlipGearTiers(pool, 20)
	seen := map[uint32]bool{}
	for _, id := range rolled {
		if seen[id] || id == 1 || id == 5 || id == 6 || id == 7 || id == 8 || id == 9 || id == 12 {
			t.Fatal("native roll escaped policy/wear scope", rolled)
		}
		seen[id] = true
	}
	if len(seen) != 5 {
		t.Fatal("native candidates lost during roll", rolled)
	}
	changed, err := BuildApocalypseFlipGearPool(index, apocalypseNativeGearResolver(equipment), p, 90)
	if err != nil || !reflect.DeepEqual(changed.Tiers[0].Templates, []uint32{1}) || len(changed.Tiers[1].Templates) != 0 || len(changed.Tiers[2].Templates) != 0 {
		t.Fatalf("formal cap did not select current wearable tier: %+v %v", changed, err)
	}
	empty, err := BuildApocalypseFlipGearPool(index, apocalypseNativeGearResolver(equipment), p, 80)
	if err != nil || ApocalypseFlipGearConfigured(empty) || len(empty.Tiers) != 3 {
		t.Fatalf("empty current pool blocked preparation or lost explicit policy: %+v %v", empty, err)
	}
	if got := ApocalypseRollFlipGearTiers(empty, 7); len(got) != 0 {
		t.Fatal("empty native pool invented old-level rewards", got)
	}
}

// A tiny full-equipment record fixture exercises the production decoder's
// LLA metadata, rather than injecting a second grade interpretation in tests.
func TestApocalypseNativeGearLinearGradeFromFullConsumer(t *testing.T) {
	index, equipment, p := apocalypseNativeGearFixture(t)
	prefix := filepath.Join(t.TempDir(), "equipment")
	var data bytes.Buffer
	records := map[uint32]any{}
	for _, row := range equipment.Rows {
		s := catalog.ScriptRecord{Path: row.Path, SHA256: row.SHA256}
		for tag, fields := range row.Fields {
			s.Cells = append(s.Cells, pvf.Token{Type: 3, Text: tag})
			s.Cells = append(s.Cells, fields...)
		}
		if row.ID == 2 || row.ID == 3 {
			// A large base grade must not override this valid current interval.
			s.Cells = append(s.Cells, pvf.Token{Type: 3, Text: "[grade]"}, pvf.Token{Type: 0, Value: 300})
			maxLevel := int32(100)
			if row.ID == 3 {
				maxLevel = 80 // outside the currently declared interval at cap100
			}
			s.Cells = append(s.Cells,
				pvf.Token{Type: 3, Text: "[level linear ability]"}, pvf.Token{Type: 0, Value: 1}, pvf.Token{Type: 0, Value: maxLevel},
				pvf.Token{Type: 3, Text: "[grade]"}, pvf.Token{Type: 0, Value: 1}, pvf.Token{Type: 0, Value: maxLevel},
				pvf.Token{Type: 3, Text: "[/level linear ability]"})
			// Remove the earlier root grade so the source declaration is scalar.
			for i := 0; i < len(s.Cells)-2; i++ {
				if s.Cells[i].Type == 3 && s.Cells[i].Text == "[grade]" {
					s.Cells = append(s.Cells[:i], s.Cells[i+2:]...)
					break
				}
			}
		}
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var packed bytes.Buffer
		writer := zlib.NewWriter(&packed)
		if _, err := writer.Write(raw); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		records[row.ID] = map[string]any{"Offset": data.Len(), "Size": packed.Len(), "SHA256": fmt.Sprintf("%x", sha256.Sum256(packed.Bytes()))}
		data.Write(packed.Bytes())
	}
	raw, err := json.Marshal(map[string]any{"Source": index.Source, "IndexSHA256": index.Source.Checksum, "Records": records})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefix+".index.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefix+".data", data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	full, err := inventory.OpenFullEquipmentCatalog(prefix, index.Source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = full.Close() })
	equipment.Full = full
	pool, err := BuildApocalypseFlipGearPool(index, apocalypseNativeGearResolver(equipment), p, 100)
	if err != nil || !reflect.DeepEqual(pool.Tiers[0].Templates, []uint32{2, 10}) || len(pool.Tiers[1].Templates) != 0 || !reflect.DeepEqual(pool.Tiers[2].Templates, []uint32{4, 11}) {
		t.Fatalf("native LLA metadata was ignored/clamped/extended: %+v %v", pool, err)
	}
}

func TestApocalypseNativeGearRejectsMalformedPolicy(t *testing.T) {
	for _, edit := range []func(*ApocalypseFlipGearPolicy){
		func(p *ApocalypseFlipGearPolicy) { p.LevelSelection = "all_below_cap" },
		func(p *ApocalypseFlipGearPolicy) { p.Tiers[0].Weight = 0 },
		func(p *ApocalypseFlipGearPolicy) { p.Tiers[0].Rarity = -1 },
		func(p *ApocalypseFlipGearPolicy) { p.Tiers = append(p.Tiers, p.Tiers[0]) },
		func(p *ApocalypseFlipGearPolicy) { p.Tiers[0].Templates = []uint32{999} },
		func(p *ApocalypseFlipGearPolicy) { p.EquipmentTypes = nil },
		func(p *ApocalypseFlipGearPolicy) { p.AttachTypes = nil },
		func(p *ApocalypseFlipGearPolicy) { p.ExcludedEquipmentIDs = []uint32{0} },
	} {
		index, equipment, p := apocalypseNativeGearFixture(t)
		edit(&p)
		if _, err := BuildApocalypseFlipGearPool(index, apocalypseNativeGearResolver(equipment), p, 100); err == nil {
			t.Fatal("malformed/frozen equipment policy accepted")
		}
	}
}
