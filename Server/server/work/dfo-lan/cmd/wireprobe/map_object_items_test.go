package main

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/loot"
	"encoding/binary"
	"testing"
)

func TestMapObjectEntryUsesCompleteItemCatalog(t *testing.T) {
	read := func(text string) catalog.ScriptRecord {
		cells, err := pvf.ParseScriptText([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return catalog.ScriptRecord{Cells: cells}
	}
	s := &dungeon.Session{RunID: "run", NextEntity: 100, Room: catalog.DungeonRoom{Map: 10}, Definition: catalog.DungeonDefinition{Script: read("#PVF_File\n[special passive object item]\n\t0\t-1\t1\t3341\t10000\n[/special passive object item]\n")}}
	w := &worldSession{dungeons: &catalog.DungeonCatalog{Maps: map[uint32]catalog.ScriptRecord{10: read("#PVF_File\n[special passive object]\n\t11230\t1\t2\t0\t1\n\t[item]\n\t0\t1\t-1\t-1\t-1\n[/special passive object]\n")}}, loot: &loot.Service{
		Catalog:     catalog.LootCatalog{Items: map[uint32]catalog.LootItem{3341: {Kind: "stackable"}}},
		DropCatalog: catalog.LootCatalog{Items: map[uint32]catalog.LootItem{6000: {Kind: "stackable"}}},
	}}
	body, err := w.startMapPacket(s, protocol.StartMapState{Map: 10, Seed: 1})
	if err != nil || len(body) != 62 || body[37] != 1 || binary.LittleEndian.Uint32(body[39:]) != 100 || binary.LittleEndian.Uint32(body[43:]) != 3341 {
		t.Fatalf("map material entry: %x %v", body, err)
	}
	_, err = w.startMapPacket(s, protocol.StartMapState{Map: 10, ReuseRoom: true})
	if err != nil || s.NextEntity != 101 {
		t.Fatal("cached room regenerated item plan", err)
	}
}
