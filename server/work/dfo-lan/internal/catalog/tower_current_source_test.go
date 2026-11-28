package catalog

import (
	"crypto/sha256"
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func towerFixtureInt(v int32) pvf.Token     { return pvf.Token{Type: 0, Value: v} }
func towerFixtureString(v string) pvf.Token { return pvf.Token{Type: 6, Text: v} }
func towerFixtureSection(tag string, cells ...pvf.Token) []pvf.Token {
	return append([]pvf.Token{{Type: 3, Text: tag}}, cells...)
}
func towerFixtureRecord(path string, cells ...pvf.Token) ScriptRecord {
	raw, _ := json.Marshal(cells)
	return ScriptRecord{Path: path, SHA256: fmt.Sprintf("%x", sha256.Sum256(raw)), Cells: cells}
}
func towerFixtureSource(records map[string]ScriptRecord) towerScriptSource {
	read := func(path string) (ScriptRecord, error) {
		s, ok := records[path]
		if !ok {
			return s, fmt.Errorf("missing fixture source %s", path)
		}
		return s, nil
	}
	return towerScriptSource{checksum: strings.Repeat("a", 64), read: read, resolve: read}
}

func griefCurrentFixture(top, retained int, entries int32) (towerScriptSource, DungeonCatalog, map[string]ScriptRecord) {
	records := map[string]ScriptRecord{}
	rules := towerFixtureSection("[top layer]", towerFixtureInt(int32(top)))
	rules = append(rules, towerFixtureSection("[account enterable max count]", towerFixtureInt(entries))...)
	rules = append(rules, towerFixtureSection("[each layer dungeon clear reward]", towerFixtureInt(1), towerFixtureInt(int32(top)), towerFixtureString("mod_current_reward"))...)
	layers, dungeons, maps := []pvf.Token{}, []pvf.Token{}, []pvf.Token{}
	c := DungeonCatalog{Dungeons: map[uint32]DungeonDefinition{}, Maps: map[uint32]ScriptRecord{}}
	c.Source.Checksum = strings.Repeat("a", 64)
	for i := 1; i <= retained; i++ {
		id, mapID := uint32(800+i), uint32(900+i)
		path, mapPath := fmt.Sprintf("dungeon/mod/grief_%d.dgn", i), fmt.Sprintf("map/mod/grief_%d.map", i)
		d := towerFixtureRecord(path, towerFixtureSection("[maze]")...)
		records[path] = d
		records[mapPath] = towerFixtureRecord(mapPath, towerFixtureSection("[dungeon]", towerFixtureInt(int32(id)))...)
		dungeons = append(dungeons, towerFixtureInt(int32(id)), towerFixtureString(path))
		maps = append(maps, towerFixtureInt(int32(mapID)), towerFixtureString(mapPath))
		c.Dungeons[id] = DungeonDefinition{ID: id, Script: d, Mazes: []DungeonMaze{{Size: [2]byte{1, 1}, Pending: []string{"unsupported room specification"}}}}
		if i <= top {
			layers = append(layers, towerFixtureInt(int32(i)), towerFixtureInt(int32(id)), towerFixtureInt(-1))
		}
	}
	rules = append(rules, towerFixtureSection("[each layer matching dungeon]", layers...)...)
	records["etc/towerofgrief.etc"] = towerFixtureRecord("etc/towerofgrief.etc", rules...)
	records["list/dungeon.lst"] = towerFixtureRecord("list/dungeon.lst", dungeons...)
	records["list/map.lst"] = towerFixtureRecord("list/map.lst", maps...)
	return towerFixtureSource(records), c, records
}

func TestTowerCurrentGriefDeclarationsImportAndConsume(t *testing.T) {
	for _, fixture := range []struct {
		top, retained int
		entries       int32
	}{{2, 2, 1}, {4, 4, 200}, {1, 4, 3}, {101, 101, 201}} {
		t.Run(fmt.Sprintf("top%d_entries%d", fixture.top, fixture.entries), func(t *testing.T) {
			source, c, _ := griefCurrentFixture(fixture.top, fixture.retained, fixture.entries)
			overlay, err := importTowerGriefOverlay(source)
			if err != nil {
				t.Fatal(err)
			}
			if err := ApplyTowerGriefMaps(&c, overlay); err != nil {
				t.Fatal(err)
			}
			floors, err := c.TowerGriefFloors()
			if err != nil || len(floors) != fixture.top+1 || len(overlay.Maps) != fixture.top {
				t.Fatalf("current layers lost: %v %+v %v", floors, overlay, err)
			}
			for i := 1; i <= fixture.top; i++ {
				d := c.Dungeons[floors[i]]
				if d.Tower == nil || d.Tower.TopFloor != uint16(fixture.top) || d.Tower.DailyEntries != uint16(fixture.entries) || d.Tower.RewardRule != "mod_current_reward" || len(d.Mazes[0].Rooms) != 1 || d.Mazes[0].Rooms[0].Map != uint32(900+i) {
					t.Fatalf("floor %d did not consume current declarations: %+v", i, d)
				}
			}
		})
	}
}

func TestTowerCurrentGriefInvalidReferences(t *testing.T) {
	cases := map[string]func(map[string]ScriptRecord){
		"missing dungeon": func(r map[string]ScriptRecord) { delete(r, "dungeon/mod/grief_2.dgn") },
		"missing map":     func(r map[string]ScriptRecord) { delete(r, "map/mod/grief_2.map") },
		"wrong owner": func(r map[string]ScriptRecord) {
			r["map/mod/grief_2.map"] = towerFixtureRecord("map/mod/grief_2.map", towerFixtureSection("[dungeon]", towerFixtureInt(9999))...)
		},
		"duplicate owner": func(r map[string]ScriptRecord) {
			r["map/mod/grief_2.map"] = towerFixtureRecord("map/mod/grief_2.map", towerFixtureSection("[dungeon]", towerFixtureInt(801))...)
		},
		"invalid entry wire": func(r map[string]ScriptRecord) {
			s := r["etc/towerofgrief.etc"]
			for i, c := range s.Cells {
				if c.Type == 3 && c.Text == "[account enterable max count]" {
					s.Cells[i+1].Value = 65536
				}
			}
			r[s.Path] = s
		},
		"incomplete rewards": func(r map[string]ScriptRecord) {
			s := r["etc/towerofgrief.etc"]
			for i, c := range s.Cells {
				if c.Type == 3 && c.Text == "[each layer dungeon clear reward]" {
					s.Cells[i+2].Value = 1
				}
			}
			r[s.Path] = s
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			source, _, r := griefCurrentFixture(2, 2, 1)
			mutate(r)
			if _, err := importTowerGriefOverlay(source); err == nil {
				t.Fatal("invalid current source accepted")
			}
		})
	}
	source, c, _ := griefCurrentFixture(2, 2, 1)
	overlay, err := importTowerGriefOverlay(source)
	if err != nil {
		t.Fatal(err)
	}
	d := c.Dungeons[801]
	d.Mazes[0].Size = [2]byte{2, 1}
	c.Dungeons[801] = d
	if err := ApplyTowerGriefMaps(&c, overlay); err == nil {
		t.Fatal("incompatible maze accepted")
	}
}

func dazzlementCurrentFixture(max int32, classes []int32) (towerScriptSource, DungeonCatalog, map[string]ScriptRecord) {
	records := map[string]ScriptRecord{}
	c := DungeonCatalog{Dungeons: map[uint32]DungeonDefinition{}, Maps: map[uint32]ScriptRecord{}}
	c.Source.Checksum = strings.Repeat("a", 64)
	rules := towerFixtureSection("[max layer]", towerFixtureInt(max))
	rules = append(rules, towerFixtureSection("[base layer dungeon index]", towerFixtureInt(4101))...)
	encounters, dungeons, maps := []pvf.Token{}, []pvf.Token{}, []pvf.Token{}
	for i, class := range classes {
		id := uint32(4101 + i)
		path := fmt.Sprintf("dungeon/custom/encounter%d.dgn", i)
		d := towerFixtureRecord(path, towerFixtureSection("[maze]")...)
		records[path] = d
		want := 2
		if class == 1 {
			want = 1
		}
		c.Dungeons[id] = DungeonDefinition{ID: id, Script: d, Mazes: []DungeonMaze{{Size: [2]byte{byte(want), 1}, Boss: [2]byte{byte(want - 1), 0}, Pending: []string{"unsupported room specification"}}}}
		encounters = append(encounters, towerFixtureInt(int32(id)), towerFixtureInt(class), towerFixtureInt(int32(10+i)))
		dungeons = append(dungeons, towerFixtureInt(int32(id)), towerFixtureString(path))
		for x := 0; x < want; x++ {
			mapID := uint32(5001 + i*2 + x)
			mapPath := fmt.Sprintf("map/custom/room%d_%d.map", i, x)
			typ := "[normal]"
			if x == 1 {
				typ = "[boss]"
			}
			cells := towerFixtureSection("[dungeon]", towerFixtureInt(int32(id)))
			cells = append(cells, towerFixtureSection("[type]", towerFixtureString(typ))...)
			records[mapPath] = towerFixtureRecord(mapPath, cells...)
			maps = append(maps, towerFixtureInt(int32(mapID)), towerFixtureString(mapPath))
		}
	}
	rules = append(rules, towerFixtureSection("[dungeon list]", encounters...)...)
	records["etc/towerofdazzlement.etc"] = towerFixtureRecord("etc/towerofdazzlement.etc", rules...)
	records["list/dungeon.lst"] = towerFixtureRecord("list/dungeon.lst", dungeons...)
	records["list/map.lst"] = towerFixtureRecord("list/map.lst", maps...)
	return towerFixtureSource(records), c, records
}

func TestTowerCurrentDazzlementDeclarationsImportAndConsume(t *testing.T) {
	for _, fixture := range []struct {
		max     int32
		classes []int32
	}{{2, []int32{1}}, {9, []int32{0, 1, 2, 1}}, {1, []int32{1, 0}}, {70000, []int32{1}}} {
		source, c, _ := dazzlementCurrentFixture(fixture.max, fixture.classes)
		overlay, err := importDazzlementOverlay(source)
		if err != nil {
			t.Fatal(err)
		}
		if err := ApplyDazzlementMaps(&c, overlay); err != nil {
			t.Fatal(err)
		}
		if overlay.MaxLayer != fixture.max || overlay.BaseLayerDungeon != 4101 || len(overlay.Dungeons) != len(fixture.classes) {
			t.Fatalf("headers/current encounter list lost: %+v", overlay)
		}
		wantMaps := 0
		for i, class := range fixture.classes {
			want := 2
			if class == 1 {
				want = 1
			}
			wantMaps += want
			d := c.Dungeons[uint32(4101+i)]
			if len(d.Mazes[0].Rooms) != want || len(d.Mazes[0].Pending) != 0 || overlay.Dungeons[i].Weight != int32(10+i) {
				t.Fatalf("current room declaration lost: %+v", d)
			}
		}
		if len(overlay.Maps) != wantMaps {
			t.Fatalf("map closure=%d want=%d", len(overlay.Maps), wantMaps)
		}
	}
}

func TestTowerCurrentDazzlementInvalidReferences(t *testing.T) {
	cases := map[string]func(map[string]ScriptRecord){
		"missing base": func(r map[string]ScriptRecord) {
			s := r["etc/towerofdazzlement.etc"]
			for i, c := range s.Cells {
				if c.Type == 3 && c.Text == "[base layer dungeon index]" {
					s.Cells[i+1].Value = 9999
				}
			}
			r[s.Path] = s
		},
		"missing room": func(r map[string]ScriptRecord) { delete(r, "map/custom/room0_1.map") },
		"bad class": func(r map[string]ScriptRecord) {
			s := r["etc/towerofdazzlement.etc"]
			for i, c := range s.Cells {
				if c.Type == 3 && c.Text == "[dungeon list]" {
					s.Cells[i+2].Value = 3
				}
			}
			r[s.Path] = s
		},
		"wrong room type": func(r map[string]ScriptRecord) {
			s := r["map/custom/room0_1.map"]
			s.Cells[len(s.Cells)-1].Text = "[normal]"
			r[s.Path] = s
		},
		"wrong owner": func(r map[string]ScriptRecord) {
			s := r["map/custom/room0_1.map"]
			s.Cells[1].Value = 9999
			r[s.Path] = s
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			source, _, r := dazzlementCurrentFixture(2, []int32{0})
			mutate(r)
			if _, err := importDazzlementOverlay(source); err == nil {
				t.Fatal("invalid current declaration accepted")
			}
		})
	}
}

func TestTowerCurrentDazzlementChangedBaseAndReducedEncounterList(t *testing.T) {
	source, c, records := dazzlementCurrentFixture(9, []int32{0, 1, 2})
	rules := records["etc/towerofdazzlement.etc"]
	for i, cell := range rules.Cells {
		if cell.Type == 3 && cell.Text == "[base layer dungeon index]" {
			rules.Cells[i+1].Value = 4102
		}
		if cell.Type == 3 && cell.Text == "[dungeon list]" {
			rules.Cells = rules.Cells[:i+4]
			break
		}
	}
	records[rules.Path] = rules
	overlay, err := importDazzlementOverlay(source)
	if err != nil {
		t.Fatal(err)
	}
	if overlay.BaseLayerDungeon != 4102 || len(overlay.Dungeons) != 1 || len(overlay.Maps) != 2 {
		t.Fatalf("current base/reduced encounters lost: %+v", overlay)
	}
	if err := ApplyDazzlementMaps(&c, overlay); err != nil {
		t.Fatal(err)
	}
	if len(c.Dungeons[4101].Mazes[0].Rooms) != 2 || len(c.Dungeons[4102].Mazes[0].Rooms) != 0 {
		t.Fatal("unselected retained LIST encounters were attached")
	}
}
