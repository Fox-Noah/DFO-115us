package catalog

import (
	"dfolan/internal/catalog/pvf"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTrainingRoomSupplementAddsMissingEntries(t *testing.T) {
	overlay, err := LoadDungeons(filepath.Join("..", "..", "configs", "dungeons.training-room.json"))
	if err != nil {
		t.Fatal(err)
	}
	const source = "7ef2db59331f7e5b18b2f250b8b907526bf2c94b17a7312036cf599644d88e80"
	if overlay.Source.Checksum != source || len(overlay.Dungeons) != 4 || len(overlay.Maps) != 7 {
		t.Fatalf("unexpected training room import: source=%s dungeons=%d maps=%d", overlay.Source.Checksum, len(overlay.Dungeons), len(overlay.Maps))
	}
	base := DungeonCatalog{Source: pvf.ArchiveSnapshot{Checksum: source}, Dungeons: map[uint32]DungeonDefinition{}, Maps: map[uint32]ScriptRecord{}}
	if err := MergeDungeonCatalog(&base, overlay); err != nil {
		t.Fatal(err)
	}
	if _, ok := base.Maps[36250]; !ok {
		t.Fatal("training room start map missing")
	}
	if err := MergeDungeonCatalog(&base, overlay); err != nil {
		t.Fatal("repeated supplement rejected", err)
	}
	base.Source.Checksum = "different"
	if err := MergeDungeonCatalog(&base, overlay); err != nil {
		t.Fatal("historical supplement provenance rejected", err)
	}
	if base.Source.Checksum != "different" || len(base.Dungeons) != 4 || len(base.Maps) != 7 {
		t.Fatal("repeated supplement changed current source or coverage")
	}
}

func TestDungeonSupplementPreservesCurrentEntriesAndRuntimeOwner(t *testing.T) {
	for _, source := range []string{"current", "historical", ""} {
		t.Run("supplement_source_"+source, func(t *testing.T) {
			reader := &mapScriptCache{}
			currentDungeon := DungeonDefinition{ID: 1, Script: ScriptRecord{Path: "dungeon/current.dgn", SHA256: "current-dgn"}}
			// The current map is compact/lazy. Even a same-hash supplement must
			// leave it compact instead of installing eagerly expanded cells.
			currentMap := ScriptRecord{Path: "map/current.map", SHA256: "current-map"}
			otherMap := ScriptRecord{Path: "map/shared.map", SHA256: "current-shared"}
			base := DungeonCatalog{
				Source:         pvf.ArchiveSnapshot{Checksum: "current"},
				Dungeons:       map[uint32]DungeonDefinition{1: currentDungeon},
				Maps:           map[uint32]ScriptRecord{10: currentMap, 11: otherMap},
				Skipped:        []string{"current diagnostic"},
				SceneRoutes:    []DungeonSceneRoute{{Dungeon: 1, From: 10, To: 11}},
				TerminalScenes: []DungeonTerminalScene{{Dungeon: 1, FinalMap: 11}},
				mapScripts:     reader,
			}
			missingDungeon := DungeonDefinition{ID: 2, Script: ScriptRecord{Path: "dungeon/training.dgn", SHA256: "training-dgn"}}
			missingMap := ScriptRecord{Path: "map/training.map", SHA256: "training-map", Cells: []pvf.Token{{Type: 0, Value: 2}}}
			overlay := DungeonCatalog{
				Source: pvf.ArchiveSnapshot{Checksum: source},
				Dungeons: map[uint32]DungeonDefinition{
					1: {ID: 1, Script: ScriptRecord{Path: "dungeon/old.dgn", SHA256: "old-dgn"}},
					2: missingDungeon,
				},
				Maps: map[uint32]ScriptRecord{
					10: {Path: currentMap.Path, SHA256: currentMap.SHA256, Cells: []pvf.Token{{Type: 0, Value: 99}}},
					11: {Path: "map/old.map", SHA256: "old-shared", Cells: []pvf.Token{{Type: 0, Value: 99}}},
					20: missingMap,
				},
				Skipped:        []string{"historical diagnostic"},
				SceneRoutes:    []DungeonSceneRoute{{Dungeon: 2, From: 20, To: 11}},
				TerminalScenes: []DungeonTerminalScene{{Dungeon: 2, FinalMap: 20}},
				mapScripts:     &mapScriptCache{},
			}
			want := base
			want.Dungeons = map[uint32]DungeonDefinition{1: currentDungeon, 2: missingDungeon}
			want.Maps = map[uint32]ScriptRecord{10: currentMap, 11: otherMap, 20: missingMap}
			for repeat := 0; repeat < 2; repeat++ {
				if err := MergeDungeonCatalog(&base, overlay); err != nil {
					t.Fatal(err)
				}
				if base.mapScripts != reader || !reflect.DeepEqual(base, want) {
					t.Fatal("supplement replaced current entries, source, reader or scene metadata")
				}
				got, err := base.MapScript(20)
				if err != nil || !reflect.DeepEqual(got, missingMap) {
					t.Fatal("added eager training map is unavailable through runtime consumer", err)
				}
			}
		})
	}
}

func TestDungeonSupplementInitializesMissingMapsAndRejectsNilTarget(t *testing.T) {
	overlay := DungeonCatalog{
		Dungeons: map[uint32]DungeonDefinition{1: {ID: 1}},
		Maps:     map[uint32]ScriptRecord{10: {Path: "map/training.map"}},
	}
	if err := MergeDungeonCatalog(nil, overlay); err == nil {
		t.Fatal("nil dungeon target accepted")
	}
	base := DungeonCatalog{}
	if err := MergeDungeonCatalog(&base, overlay); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(base.Dungeons, overlay.Dungeons) || !reflect.DeepEqual(base.Maps, overlay.Maps) || base.Source.Checksum != "" {
		t.Fatal("missing maps were not initialized or source was rewritten")
	}
}
