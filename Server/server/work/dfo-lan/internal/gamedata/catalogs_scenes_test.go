package gamedata

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestDungeonOverlaysFailClosedWithoutPreparedPVF(t *testing.T) {
	c := &Catalogs{}
	base := &catalog.DungeonCatalog{}
	for _, attach := range []struct {
		name string
		call func() error
	}{
		{"tournament", func() error { return c.AttachTournamentMaps(base, "retired.json") }},
		{"hell", func() error { return c.AttachHellMaps(base, "retired.json") }},
		{"grief", func() error { return c.AttachTowerGrief(base, "retired.json") }},
		{"dazzlement", func() error { return c.AttachTowerDazzlement(base, "retired.json") }},
	} {
		t.Run(attach.name, func(t *testing.T) {
			if err := attach.call(); err == nil {
				t.Fatal("retired overlay unexpectedly loaded without a prepared native PVF domain")
			}
		})
	}
}

func TestPVFClosingScenesLocalArchive(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for terminal and tournament scene parity")
	}
	c, err := prepareCatalogsForTest(t, "dungeons,dungeon-terminal,dungeon-tournament", path, os.Getenv("DFO_PVF_CORE_TEST_SHA256"), "../../configs/characters.skycastle-release.json", "", "", "", CatalogInputs{IndexPath: "../catalog/testdata/item-flow.json", ScenePolicyPath: "../../configs/pvf-scene-policy.json"})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.TerminalScenes.Scenes) != 7 || len(c.TournamentMaps.Maps) != 2 {
		t.Fatalf("source scene scope changed: terminal=%d tournament=%d", len(c.TerminalScenes.Scenes), len(c.TournamentMaps.Maps))
	}
	assertCurrentSceneOverlays(t, c)
	base := clonePVFDungeons(*c.Dungeons)
	if err := c.AttachTerminalScenes(&base, "missing-terminal.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.AttachTournamentMaps(&base, "missing-tournament.json"); err != nil {
		t.Fatal(err)
	}
	base.TerminalScenes[0].XMin++
	if base.TerminalScenes[0].XMin == c.TerminalScenes.Scenes[0].XMin {
		t.Fatal("runtime scene wrapper mutated prepared source")
	}
	for _, id := range []uint32{100003298, 100003299} {
		if len(base.Dungeons[id].Mazes[0].Rooms) != 1 || len(c.Dungeons.Dungeons[id].Mazes[0].Rooms) != 0 {
			t.Fatal("tournament arena failed to bind or mutated source maze")
		}
	}
	bad := *c.TerminalScenes
	bad.Source.Checksum = "wrong-source"
	if catalog.ApplyTerminalScenes(&base, bad) == nil {
		t.Fatal("cross-source terminal scene accepted")
	}
	wrong := *c.TournamentMaps
	wrong.SourceChecksum = "wrong-source"
	if catalog.ApplyTournamentQuestMaps(&base, wrong) == nil {
		t.Fatal("cross-source arena accepted")
	}
	t.Log("complete terminal and tournament parity; absent export paths and immutable prepared mazes verified")
}

func TestPVFLayerRevisitsLocalArchive(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for native layer revisit source binding")
	}
	c, err := prepareCatalogsForTest(t, "dungeons,layer-revisits", path, os.Getenv("DFO_PVF_CORE_TEST_SHA256"), "../../configs/characters.skycastle-release.json", "", "", "", CatalogInputs{IndexPath: "../catalog/testdata/item-flow.json", ScenePolicyPath: "../../configs/pvf-scene-policy.json", LayerRevisitPolicyPath: "../../configs/pvf-layer-revisit-policy.json"})
	if err != nil {
		t.Fatal(err)
	}
	base := clonePVFDungeons(*c.Dungeons)
	if err = c.AttachLayerRevisits(&base, "missing-layer-revisits.json"); err != nil {
		t.Fatal(err)
	}
	if len(base.LayerRevisits) != 1 || base.LayerRevisits[0].Map != 100004546 || base.LayerRevisits[0].ResumeMap != 100004325 || len(c.Dungeons.LayerRevisits) != 0 {
		t.Fatal("layer source scope or ownership changed")
	}
	base.LayerRevisits[0].Map = 0
	if c.LayerRevisits.Scenes[0].Map != 100004546 {
		t.Fatal("runtime overlay shares source storage")
	}
	t.Log("quest 12893 final cinematic and same-grid base match full native source hashes and witnessed record")
}

func TestPVFScenesLocalArchive(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for complete scene parity")
	}
	c, err := prepareCatalogsForTest(t, "town,dungeons,training-dungeons,tutorial-dungeons,dungeon-towers,dungeon-hell,dungeon-maze", path, os.Getenv("DFO_PVF_CORE_TEST_SHA256"), "../../configs/characters.skycastle-release.json", "", "", "", CatalogInputs{IndexPath: "../catalog/testdata/item-flow.json", ScenePolicyPath: "../../configs/pvf-scene-policy.json"})
	if err != nil {
		t.Fatal(err)
	}
	if !c.Town.Allows(1, 561, 234) || len(c.TrainingDungeons.Dungeons) != 4 {
		t.Fatal("entry/training compatibility changed")
	}
	if _, err := c.LoadTown("missing.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.LoadDungeons("missing.json"); err != nil {
		t.Fatal(err)
	}
	assertCurrentSceneOverlays(t, c)
	base, err := c.LoadDungeons("missing.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.AttachTowerGrief(&base, "missing.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.AttachTowerDazzlement(&base, "missing.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.AttachHellMaps(&base, "missing.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.AttachMazeRates(&base, "missing.json"); err != nil {
		t.Fatal(err)
	}
	for _, layer := range c.Grief.Layers {
		got := base.Dungeons[layer.Dungeon]
		if got.TowerGriefFloor != uint16(layer.Floor) || c.Dungeons.Dungeons[layer.Dungeon].TowerGriefFloor != 0 || !reflect.DeepEqual(got.Mazes[0].Rooms, []catalog.DungeonRoom{{Map: layer.Map, Boss: true}}) {
			t.Fatalf("grief floor %d attachment lost its current room or mutated prepared base", layer.Floor)
		}
	}
	for _, dungeon := range c.Dazzlement.Dungeons {
		if !reflect.DeepEqual(base.Dungeons[dungeon.ID].Mazes[0].Rooms, dungeon.Rooms) || len(c.Dungeons.Dungeons[dungeon.ID].Mazes[0].Rooms) != 0 {
			t.Fatalf("dazzlement dungeon %d attachment lost room order or mutated prepared base", dungeon.ID)
		}
	}
	t.Log(len(c.Dungeons.Dungeons), len(c.Dungeons.Maps), len(c.TutorialDungeons.Dungeons))
}

// Scene assertions read the current source records independently of the
// preparation/cache facade. Historical JSON and archive hashes are not a
// reference for local MAP/DGN contents or for player eligibility.
func sceneTestSection(cells []pvf.Token, label string) []pvf.Token {
	for i, cell := range cells {
		if cell.Type != 3 || !strings.EqualFold(cell.Text, label) {
			continue
		}
		end := i + 1
		for end < len(cells) && cells[end].Type != 3 {
			end++
		}
		return cells[i+1 : end]
	}
	return nil
}

func sceneTestRead(t *testing.T, a pvf.Reader, path string) catalog.ScriptRecord {
	t.Helper()
	script, err := catalog.ResolveScript(a, path)
	if err != nil {
		t.Fatal(err)
	}
	return script
}

func sceneTestIndex(t *testing.T, a pvf.Reader, path string) []catalog.IndexEntry {
	t.Helper()
	rows, err := catalog.ParseIndex(sceneTestRead(t, a, path).Cells)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func assertCurrentSceneOverlays(t *testing.T, c *Catalogs) {
	t.Helper()
	a := catalog.OpenNativeArchive(t)
	mapRows := sceneTestIndex(t, a, "list/map.lst")
	paths := make(map[uint32]string, len(mapRows))
	for _, row := range mapRows {
		paths[row.ID] = row.Path
	}
	checkMaps := func(name, checksum string, maps map[uint32]catalog.ScriptRecord) {
		t.Helper()
		if checksum != a.Snapshot().Checksum || len(maps) == 0 {
			t.Fatalf("%s does not bind the current prepared archive", name)
		}
		for id, got := range maps {
			want := sceneTestRead(t, a, paths[id])
			if got.Path != want.Path || got.SHA256 != want.SHA256 || !reflect.DeepEqual(got.Cells, want.Cells) {
				t.Fatalf("%s map %d lost current source tokens", name, id)
			}
		}
	}
	ownerOf := func(script catalog.ScriptRecord) uint32 {
		t.Helper()
		owner := sceneTestSection(script.Cells, "[dungeon]")
		if len(owner) != 1 || owner[0].Type != 0 || owner[0].Value <= 0 {
			t.Fatalf("map %s has invalid current dungeon owner", script.Path)
		}
		return uint32(owner[0].Value)
	}
	if c.TournamentMaps != nil {
		checkMaps("tournament", c.TournamentMaps.SourceChecksum, c.TournamentMaps.Maps)
		want := map[uint32]uint32{}
		for _, row := range mapRows {
			if !strings.HasPrefix(row.Path, "map/tournament/") {
				continue
			}
			script := sceneTestRead(t, a, row.Path)
			ownerCells := sceneTestSection(script.Cells, "[dungeon]")
			if len(ownerCells) != 1 || ownerCells[0].Type != 0 || ownerCells[0].Value <= 0 {
				continue
			}
			owner := uint32(ownerCells[0].Value)
			if owner != 100003298 && owner != 100003299 {
				continue
			}
			kind := sceneTestSection(script.Cells, "[type]")
			if len(kind) == 1 && kind[0].Type == 6 && kind[0].Text == "[boss]" {
				if want[owner] != 0 {
					t.Fatalf("duplicate current tournament arena owner %d", owner)
				}
				want[owner] = row.ID
			}
		}
		base := clonePVFDungeons(*c.Dungeons)
		if err := c.AttachTournamentMaps(&base, "missing.json"); err != nil {
			t.Fatal(err)
		}
		if len(want) != 2 || len(c.TournamentMaps.Maps) != len(want) {
			t.Fatal("current tournament arena selection is incomplete")
		}
		for owner, mapID := range want {
			maze := base.Dungeons[owner].Mazes[0]
			if _, ok := c.TournamentMaps.Maps[mapID]; !ok || maze.Quest == 0 || len(maze.Pending) != 0 || !reflect.DeepEqual(maze.Rooms, []catalog.DungeonRoom{{Map: mapID, Boss: true}}) {
				t.Fatalf("tournament owner %d selected wrong quest room/map %d", owner, mapID)
			}
		}
	}
	if c.HellMaps != nil {
		checkMaps("hell", c.HellMaps.SourceChecksum, c.HellMaps.Maps)
		want := map[uint32]bool{}
		for _, dungeon := range c.Dungeons.Dungeons {
			if dungeon.HellParty == nil {
				continue
			}
			for _, id := range []uint32{dungeon.HellParty.SealMap, dungeon.HellParty.SeasonSealMap} {
				if _, inBase := c.Dungeons.Maps[id]; id != 0 && !inBase && paths[id] != "" {
					want[id] = true
				}
			}
		}
		if len(want) != len(c.HellMaps.Maps) {
			t.Fatalf("current hell source selection: maps=%d want=%d", len(c.HellMaps.Maps), len(want))
		}
		for id := range want {
			if _, ok := c.HellMaps.Maps[id]; !ok {
				t.Fatalf("current hell seal map %d not selected", id)
			}
		}
	}
	if c.Grief != nil {
		checkMaps("grief", c.Grief.SourceChecksum, c.Grief.Maps)
		rules := sceneTestRead(t, a, "etc/towerofgrief.etc")
		rows := sceneTestSection(rules.Cells, "[each layer matching dungeon]")
		top := sceneTestSection(rules.Cells, "[top layer]")
		if len(top) != 1 || top[0].Type != 0 || len(rows) != int(top[0].Value)*3 || len(c.Grief.Layers) != int(top[0].Value) || c.Grief.TopLayer != uint16(top[0].Value) {
			t.Fatal("current grief floor table incomplete")
		}
		for i, layer := range c.Grief.Layers {
			if rows[i*3].Type != 0 || rows[i*3].Value != int32(i+1) || rows[i*3+1].Type != 0 || rows[i*3+2].Value != -1 || layer.Floor != uint32(i+1) || layer.Dungeon != uint32(rows[i*3+1].Value) || ownerOf(c.Grief.Maps[layer.Map]) != layer.Dungeon {
				t.Fatalf("grief floor %d lost source order/dungeon/map owner", i+1)
			}
		}
	}
	if c.Dazzlement != nil {
		checkMaps("dazzlement", c.Dazzlement.SourceChecksum, c.Dazzlement.Maps)
		rules := sceneTestRead(t, a, "etc/towerofdazzlement.etc")
		rows := sceneTestSection(rules.Cells, "[dungeon list]")
		max := sceneTestSection(rules.Cells, "[max layer]")
		base := sceneTestSection(rules.Cells, "[base layer dungeon index]")
		if len(rows)%3 != 0 || len(c.Dazzlement.Dungeons) != len(rows)/3 || len(max) != 1 || len(base) != 1 || c.Dazzlement.MaxLayer != max[0].Value || c.Dazzlement.BaseLayerDungeon != uint32(base[0].Value) {
			t.Fatal("current dazzlement encounter table incomplete")
		}
		for i, dungeon := range c.Dazzlement.Dungeons {
			if rows[i*3].Type != 0 || dungeon.ID != uint32(rows[i*3].Value) {
				t.Fatalf("dazzlement encounter %d lost source order", i)
			}
			var rooms []catalog.DungeonRoom
			for _, row := range mapRows {
				script, ok := c.Dazzlement.Maps[row.ID]
				if !ok || ownerOf(script) != dungeon.ID {
					continue
				}
				kind := sceneTestSection(script.Cells, "[type]")
				if len(kind) != 1 || kind[0].Type != 6 {
					t.Fatalf("dazzlement map %d has no source room type", row.ID)
				}
				room := catalog.DungeonRoom{Map: row.ID, Boss: rows[i*3+1].Value == 1 || kind[0].Text == "[boss]"}
				if rows[i*3+1].Value != 1 && kind[0].Text == "[boss]" {
					room.X = 1
				}
				rooms = append(rooms, room)
			}
			if !reflect.DeepEqual(dungeon.Rooms, rooms) {
				t.Fatalf("dazzlement dungeon %d room order/coordinates/boss flags changed", dungeon.ID)
			}
		}
	}
}

func assertCurrentSceneSelection(t *testing.T, c *Catalogs) {
	t.Helper()
	a := catalog.OpenNativeArchive(t)
	policy, err := readPVFScenePolicy("../../configs/pvf-scene-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	excluded := append(append([]uint32(nil), policy.Training...), policy.Disabled...)
	direct, err := catalog.ImportRuntimeFullDungeons(a, *c.World, excluded)
	if err != nil {
		t.Fatal(err)
	}
	defer direct.CloseMapSource()
	if len(c.Dungeons.Dungeons) != len(direct.Dungeons) {
		t.Fatalf("current native selection: prepared=%d direct=%d", len(c.Dungeons.Dungeons), len(direct.Dungeons))
	}
	for id, want := range direct.Dungeons {
		got, ok := c.Dungeons.Dungeons[id]
		if !ok || got.Script.Path != want.Script.Path || got.Script.SHA256 != want.Script.SHA256 || got.MinimumLevel != want.MinimumLevel || got.BasisLevel != want.BasisLevel || !reflect.DeepEqual(got.Mazes, want.Mazes) {
			t.Fatalf("dungeon %d lost current source selection/basis/maze rooms", id)
		}
	}
	for _, id := range excluded {
		if _, ok := c.Dungeons.Dungeons[id]; ok {
			t.Fatalf("separately loaded/disabled dungeon %d entered the full selection", id)
		}
	}
	ids := func(dungeons *catalog.DungeonCatalog) []uint32 {
		var out []uint32
		for id := range dungeons.Dungeons {
			out = append(out, id)
		}
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}
	wantTraining := append([]uint32(nil), policy.Training...)
	sort.Slice(wantTraining, func(i, j int) bool { return wantTraining[i] < wantTraining[j] })
	if !reflect.DeepEqual(ids(c.TrainingDungeons), wantTraining) {
		t.Fatal("training scene selection differs from the current explicit policy")
	}
	tutorial, err := catalog.ImportTutorials(a)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[uint32]bool{}
	var wantTutorial []uint32
	for _, flow := range tutorial.Flows {
		if !flow.EventOnly && !seen[flow.Dungeon] {
			seen[flow.Dungeon] = true
			wantTutorial = append(wantTutorial, flow.Dungeon)
		}
	}
	sort.Slice(wantTutorial, func(i, j int) bool { return wantTutorial[i] < wantTutorial[j] })
	if !reflect.DeepEqual(ids(c.TutorialDungeons), wantTutorial) {
		t.Fatal("tutorial scene selection lost current source/event-only boundaries")
	}
	t.Logf("current scene closure: full=%d training=%d tutorial=%d", len(direct.Dungeons), len(wantTraining), len(wantTutorial))
}

func TestPVFOldDungeonBasisDiagnosticsAreNarrow(t *testing.T) {
	c := catalog.DungeonCatalog{Skipped: []string{"dungeon 5000: invalid [basis level]", "dungeon 5000: map missing", "dungeon 99: invalid [basis level]"}}
	got := normalizeOldDungeonBasisDiagnostics(c, pvfScenePolicy{Training: []uint32{5000}})
	if !reflect.DeepEqual(got.Skipped, c.Skipped[1:]) || len(c.Skipped) != 3 {
		t.Fatal("unexpected diagnostics suppressed or audit mutated its input")
	}
}

func TestPVFScriptWarpsLocalArchive(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for full native script warp bindings")
	}
	c, err := prepareCatalogsForTest(t, "dungeons,script-warps", path, os.Getenv("DFO_PVF_CORE_TEST_SHA256"), "../../configs/characters.skycastle-release.json", "", "", "", CatalogInputs{IndexPath: "../catalog/testdata/item-flow.json", ScenePolicyPath: "../../configs/pvf-scene-policy.json", ScriptWarpPolicyPath: "../../configs/pvf-script-warp-policy.json"})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.ScriptWarps) != 12 {
		t.Fatal("script warp scope changed")
	}
	restore, err := c.InstallScriptWarps()
	if err != nil {
		t.Fatal(err)
	}
	defer restore()
	t.Log("all 11 cinematic and 1 forced monster routes match full source hashes, action ownership, grid and landing fields")
}
