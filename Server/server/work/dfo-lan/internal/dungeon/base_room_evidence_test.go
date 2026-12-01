package dungeon

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"testing"
)

func TestBaseRoomEvidenceIgnoresMapReuseAlternativesAndLayers(t *testing.T) {
	// Deliberately reuse one map ID at two coordinates and author a second
	// alternative at the same coordinate. Both cases occur in source mazes.
	maze := catalog.DungeonMaze{Size: [2]byte{2, 1}, Rooms: []catalog.DungeonRoom{{Map: 100, X: 0}, {Map: 100, X: 1}, {Map: 101, X: 1}}, Layers: []catalog.DungeonLayer{{Position: [2]byte{0, 0}, Maps: []uint32{100, 102}}}}
	cat := catalog.DungeonCatalog{Maps: map[uint32]catalog.ScriptRecord{100: {Cells: []pvf.Token{}}, 102: {Cells: []pvf.Token{}}}}
	s := &Session{Maze: maze, Room: maze.Rooms[0], Loaded: false, Dead: map[uint16]bool{}, Visited: map[uint32][]protocol.DungeonMonster{100: nil}}
	if s.OccupiedBaseRoomCount() != 2 || s.ClearedBaseRoomCount() != 0 {
		t.Fatal("unloaded/duplicate source nodes counted")
	}
	s.Loaded = true
	if s.ClearedBaseRoomCount() != 1 {
		t.Fatal("empty owned loaded room not clear")
	}
	layered, err := s.enterRoom(cat, catalog.DungeonRoom{Map: 102, X: 0})
	if err != nil {
		t.Fatal(err)
	}
	layered.Loaded = true
	if layered.ClearedBaseRoomCount() != 1 {
		t.Fatal("layer counted as extra base coordinate")
	}
	next, err := layered.enterRoom(cat, maze.Rooms[1])
	if err != nil {
		t.Fatal(err)
	}
	if next.ClearedBaseRoomCount() != 1 {
		t.Fatal("unloaded map reuse counted")
	}
	next.Loaded = true
	if next.ClearedBaseRoomCount() != 2 {
		t.Fatal("reused map ID collapsed distinct coordinates")
	}
	if s.ClearedBaseRoomCount() != 1 || len(s.clearedBase) != 0 {
		t.Fatal("transition mutated prior session evidence")
	}
	next.Monsters = []protocol.DungeonMonster{{Entity: 4096, Template: 1}}
	if next.ClearedBaseRoomCount() != 1 {
		t.Fatal("living owned enemy counted as cleared")
	}
	next.Dead[4096] = true
	if next.ClearedBaseRoomCount() != 2 {
		t.Fatal("verified death not counted")
	}
}
