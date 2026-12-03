package main

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"strings"
	"testing"
)

func TestNativeItemIndexCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	checksum := strings.Repeat("a", 64)
	archive := "Script.pvf"
	ix := &ItemIndex{
		byID:        map[uint32]int{},
		namesClient: NameTable{"name_7": "七"},
		namesZH:     NameTable{},
		source:      "pvf",
		path:        archive,
		count:       1,
		items:       []ItemEntry{{ID: 7, Path: "equipment/a.equ", Kind: "equipment", Name: "七", Grantable: true}},
	}
	ix.finish()
	path := itemIndexCachePath(dir, checksum, "items")
	saveNativeItemIndexCache(path, checksum, archive, ix)

	loaded, ok := loadNativeItemIndexCache(path, checksum, archive, ix.namesClient, ix.namesZH)
	if !ok {
		t.Fatal("cache should hit")
	}
	entry, ok := loaded.Get(7)
	if !ok || entry.Name != "七" || entry.Path != "equipment/a.equ" || !entry.Grantable {
		t.Fatalf("round trip mismatch: %+v", entry)
	}
	if _, ok := loadNativeItemIndexCache(path, strings.Repeat("b", 64), archive, ix.namesClient, ix.namesZH); ok {
		t.Fatal("different PVF checksum must not reuse cache")
	}
}

func TestBindingsCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	checksum := strings.Repeat("c", 64)
	index := catalog.ItemIndex{
		Source: pvf.ArchiveSnapshot{Checksum: checksum},
		Items: map[uint32]catalog.ItemIndexEntry{
			9: {ID: 9, Path: "equipment/b.equ", Kind: "equipment"},
		},
	}
	path := itemIndexCachePath(dir, checksum, "bindings")
	if err := encodeCacheFile(path, index); err != nil {
		t.Fatal(err)
	}
	loaded, ok := loadBindingsCache(path, checksum)
	if !ok || loaded.Items[9].Path != "equipment/b.equ" {
		t.Fatalf("bindings cache mismatch: %+v", loaded)
	}
	if _, ok := loadBindingsCache(path, strings.Repeat("d", 64)); ok {
		t.Fatal("different PVF checksum must not reuse bindings")
	}
}
