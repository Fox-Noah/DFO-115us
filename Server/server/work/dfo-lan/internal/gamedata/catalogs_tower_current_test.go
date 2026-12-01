package gamedata

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"fmt"
	"strings"
	"testing"
)

func TestTowerCurrentDeclarationsAttachThroughCatalogConsumer(t *testing.T) {
	for _, top := range []uint16{1, 3, 101} {
		checksum := strings.Repeat("a", 64)
		grief := catalog.TowerGriefOverlay{SourceChecksum: checksum, TopLayer: top, DailyEntries: 201, Maps: map[uint32]catalog.ScriptRecord{}}
		base := catalog.DungeonCatalog{Dungeons: map[uint32]catalog.DungeonDefinition{}, Maps: map[uint32]catalog.ScriptRecord{}}
		base.Source.Checksum = checksum
		for floor := uint16(1); floor <= top; floor++ {
			id, mapID := uint32(2000+floor), uint32(3000+floor)
			path := fmt.Sprintf("dungeon/custom/layer%d.dgn", floor)
			hash := strings.Repeat("b", 64)
			base.Dungeons[id] = catalog.DungeonDefinition{ID: id, Script: catalog.ScriptRecord{Path: path, SHA256: hash}, Mazes: []catalog.DungeonMaze{{Size: [2]byte{1, 1}, Pending: []string{"unsupported room specification"}}}}
			grief.Layers = append(grief.Layers, catalog.TowerGriefLayer{Floor: uint32(floor), Dungeon: id, DungeonPath: path, DungeonSHA256: hash, Map: mapID, RewardRule: "current_custom_reward"})
			grief.Maps[mapID] = catalog.ScriptRecord{Path: fmt.Sprintf("map/custom/layer%d.map", floor), SHA256: hash, Cells: []pvf.Token{{Type: 3, Text: "[dungeon]"}, {Type: 0, Value: int32(id)}}}
		}
		c := &Catalogs{selected: map[string]bool{"dungeon-towers": true}, prepared: map[string]bool{"dungeon-towers": true}, Dungeons: &base, Grief: &grief}
		attached := clonePVFDungeons(base)
		if err := c.AttachTowerGrief(&attached, "retired.json"); err != nil {
			t.Fatal(err)
		}
		floors, err := attached.TowerFloors("grief", top)
		if err != nil || len(floors) != int(top)+1 {
			t.Fatalf("dynamic lookup failed: %v %v", floors, err)
		}
		if attached.Dungeons[floors[1]].Tower.DailyEntries != 201 || base.Dungeons[floors[1]].Tower != nil || len(base.Dungeons[floors[1]].Mazes[0].Rooms) != 0 {
			t.Fatal("current entry declaration lost or source base mutated")
		}
	}
	checksum, hash := strings.Repeat("a", 64), strings.Repeat("b", 64)
	base := catalog.DungeonCatalog{Dungeons: map[uint32]catalog.DungeonDefinition{901: {ID: 901, Script: catalog.ScriptRecord{Path: "dungeon/custom/encounter.dgn", SHA256: hash}, Mazes: []catalog.DungeonMaze{{Size: [2]byte{1, 1}, Pending: []string{"unsupported room specification"}}}}}, Maps: map[uint32]catalog.ScriptRecord{}}
	base.Source.Checksum = checksum
	overlay := catalog.DazzlementOverlay{SourceChecksum: checksum, MaxLayer: 9, BaseLayerDungeon: 901, BaseLayerPath: "dungeon/custom/encounter.dgn", BaseLayerSHA256: hash, Dungeons: []catalog.DazzlementDungeon{{ID: 901, DungeonPath: "dungeon/custom/encounter.dgn", DungeonSHA256: hash, RoomClass: 1, Weight: 27, Rooms: []catalog.DungeonRoom{{Map: 902, Boss: true}}}}, Maps: map[uint32]catalog.ScriptRecord{902: {Path: "map/custom/encounter.map", SHA256: hash, Cells: []pvf.Token{{Type: 3, Text: "[dungeon]"}, {Type: 0, Value: 901}, {Type: 3, Text: "[type]"}, {Type: 6, Text: "[normal]"}}}}}
	c := &Catalogs{selected: map[string]bool{"dungeon-towers": true}, prepared: map[string]bool{"dungeon-towers": true}, Dazzlement: &overlay}
	attached := clonePVFDungeons(base)
	if err := c.AttachTowerDazzlement(&attached, "retired.json"); err != nil {
		t.Fatal(err)
	}
	if len(attached.Dungeons[901].Mazes[0].Rooms) != 1 || len(base.Dungeons[901].Mazes[0].Rooms) != 0 {
		t.Fatal("dazzlement current source room did not reach consumer independently")
	}
}
