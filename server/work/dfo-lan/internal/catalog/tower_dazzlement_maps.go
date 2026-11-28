package catalog

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
)

type DazzlementDungeon struct {
	ID            uint32        `json:"id"`
	DungeonPath   string        `json:"dungeon_path"`
	RoomClass     int32         `json:"room_class"`
	Weight        int32         `json:"weight"`
	DungeonSHA256 string        `json:"dungeon_sha256"`
	Rooms         []DungeonRoom `json:"rooms"`
}

type DazzlementOverlay struct {
	MaxLayer         int32                   `json:"max_layer"`
	BaseLayerPath    string                  `json:"base_layer_path"`
	BaseLayerSHA256  string                  `json:"base_layer_sha256"`
	BaseLayerDungeon uint32                  `json:"base_layer_dungeon"`
	SourceChecksum   string                  `json:"source_checksum"`
	Dungeons         []DazzlementDungeon     `json:"dungeons"`
	Maps             map[uint32]ScriptRecord `json:"maps"`
}

// ImportDazzlementOverlay uses the tower's explicit encounter list and each
// MAP's [dungeon]/[type] fields. These DGN mazes omit [map specification].
func ImportDazzlementOverlay(a pvf.Reader) (DazzlementOverlay, error) {
	if a == nil {
		return DazzlementOverlay{}, fmt.Errorf("nil Dazzlement source archive")
	}
	return importDazzlementOverlay(towerArchiveSource(a))
}

func importDazzlementOverlay(source towerScriptSource) (DazzlementOverlay, error) {
	var out DazzlementOverlay
	out.SourceChecksum = source.checksum
	rules, err := source.read("etc/towerofdazzlement.etc")
	if err != nil {
		return out, err
	}
	max := sectionCells(rules.Cells, "[max layer]")
	base := sectionCells(rules.Cells, "[base layer dungeon index]")
	if len(max) != 1 || max[0].Type != 0 || max[0].Value <= 0 || len(base) != 1 || base[0].Type != 0 || base[0].Value <= 0 {
		return out, fmt.Errorf("unexpected Dazzlement tower header")
	}
	out.MaxLayer, out.BaseLayerDungeon = max[0].Value, uint32(base[0].Value)
	list := sectionCells(rules.Cells, "[dungeon list]")
	if len(list) == 0 || len(list)%3 != 0 {
		return out, fmt.Errorf("Dazzlement encounter list has %d cells", len(list))
	}
	dungeonIndex, err := source.read("list/dungeon.lst")
	if err != nil {
		return out, err
	}
	dungeonRows, err := ParseIndex(dungeonIndex.Cells)
	if err != nil {
		return out, err
	}
	paths := make(map[uint32]string, len(dungeonRows))
	for _, row := range dungeonRows {
		paths[row.ID] = row.Path
	}
	indexByID := make(map[uint32]int, len(list)/3)
	classByID := make(map[uint32]int32, len(list)/3)
	for i := 0; i < len(list); i += 3 {
		id, class, weight := list[i], list[i+1], list[i+2]
		if id.Type != 0 || id.Value <= 0 || class.Type != 0 || class.Value < 0 || class.Value > 2 || weight.Type != 0 || weight.Value <= 0 {
			return out, fmt.Errorf("invalid Dazzlement encounter row %d", i/3)
		}
		value := uint32(id.Value)
		if _, duplicate := indexByID[value]; duplicate {
			return out, fmt.Errorf("duplicate Dazzlement dungeon %d", value)
		}
		path := paths[value]
		if path == "" {
			return out, fmt.Errorf("Dazzlement dungeon %d path mismatch", value)
		}
		script, err := source.resolve(path)
		if err != nil {
			return out, err
		}
		indexByID[value] = len(out.Dungeons)
		classByID[value] = class.Value
		out.Dungeons = append(out.Dungeons, DazzlementDungeon{ID: value, DungeonPath: script.Path, RoomClass: class.Value, Weight: weight.Value, DungeonSHA256: script.SHA256})
	}
	if paths[out.BaseLayerDungeon] == "" {
		return out, fmt.Errorf("Dazzlement base dungeon %d absent from current LIST", out.BaseLayerDungeon)
	}
	baseScript, err := source.resolve(paths[out.BaseLayerDungeon])
	if err != nil {
		return out, err
	}
	out.BaseLayerPath, out.BaseLayerSHA256 = baseScript.Path, baseScript.SHA256
	selected := make(map[uint32]bool, len(indexByID))
	for id := range indexByID {
		selected[id] = true
	}
	mapRows, err := towerOwnedMaps(source, selected, "Dazzlement")
	if err != nil {
		return out, err
	}
	out.Maps = make(map[uint32]ScriptRecord, len(mapRows))
	for _, row := range mapRows {
		script := row.Script
		owner := sectionCells(script.Cells, "[dungeon]")
		typ := sectionCells(script.Cells, "[type]")
		if len(owner) != 1 || owner[0].Type != 0 || owner[0].Value <= 0 || len(typ) != 1 || typ[0].Type != 6 {
			return out, fmt.Errorf("Dazzlement map %d has invalid owner or type", row.ID)
		}
		id := uint32(owner[0].Value)
		i, ok := indexByID[id]
		if !ok {
			return out, fmt.Errorf("Dazzlement map %d has unmatched owner %d", row.ID, id)
		}
		var room DungeonRoom
		room.Map = row.ID
		switch classByID[id] {
		case 1:
			if typ[0].Text != "[normal]" {
				return out, fmt.Errorf("Dazzlement single room %d has type %q", row.ID, typ[0].Text)
			}
			room.Boss = true
		default:
			switch typ[0].Text {
			case "[normal]":
			case "[boss]":
				room.X, room.Boss = 1, true
			default:
				return out, fmt.Errorf("Dazzlement map %d has type %q", row.ID, typ[0].Text)
			}
		}
		for _, existing := range out.Dungeons[i].Rooms {
			if existing.X == room.X {
				return out, fmt.Errorf("Dazzlement dungeon %d has duplicate room", id)
			}
		}
		out.Dungeons[i].Rooms = append(out.Dungeons[i].Rooms, room)
		out.Maps[row.ID] = script
	}
	for _, d := range out.Dungeons {
		want := 2
		if classByID[d.ID] == 1 {
			want = 1
		}
		if len(d.Rooms) != want {
			return out, fmt.Errorf("Dazzlement dungeon %d has %d rooms, want %d", d.ID, len(d.Rooms), want)
		}
	}
	return out, nil
}

// ApplyDazzlementMaps validates and attaches the prepared source table.
func ApplyDazzlementMaps(c *DungeonCatalog, overlay DazzlementOverlay) error {
	if c == nil {
		return fmt.Errorf("nil dungeon catalog")
	}
	if overlay.MaxLayer <= 0 || overlay.BaseLayerDungeon == 0 || len(overlay.Dungeons) == 0 || len(overlay.Maps) == 0 {
		return fmt.Errorf("Dazzlement overlay source mismatch or incomplete")
	}
	if base, ok := c.Dungeons[overlay.BaseLayerDungeon]; !ok || base.Script.Path != overlay.BaseLayerPath {
		return fmt.Errorf("Dazzlement base dungeon %d is absent", overlay.BaseLayerDungeon)
	}
	resolved := make(map[uint32]DungeonDefinition, len(overlay.Dungeons))
	used := make(map[uint32]bool, len(overlay.Maps))
	for _, encounter := range overlay.Dungeons {
		d, ok := c.Dungeons[encounter.ID]
		if !ok || encounter.DungeonPath == "" || d.Script.Path != encounter.DungeonPath || len(d.Mazes) != 1 || len(encounter.Rooms) < 1 || len(encounter.Rooms) > 2 {
			return fmt.Errorf("Dazzlement dungeon %d identity mismatch", encounter.ID)
		}
		want := 2
		if encounter.RoomClass == 1 {
			want = 1
		}
		if encounter.RoomClass < 0 || encounter.RoomClass > 2 || encounter.Weight <= 0 || len(encounter.Rooms) != want {
			return fmt.Errorf("Dazzlement dungeon %d class or weight mismatch", encounter.ID)
		}
		d.Mazes = append([]DungeonMaze(nil), d.Mazes...)
		m := &d.Mazes[0]
		if m.Quest != 0 || m.Size != [2]byte{byte(len(encounter.Rooms)), 1} || m.Start != [2]byte{} || m.Boss != [2]byte{byte(len(encounter.Rooms) - 1), 0} || len(m.Rooms) != 0 || len(m.Pending) != 1 || m.Pending[0] != "unsupported room specification" {
			return fmt.Errorf("Dazzlement dungeon %d maze mismatch", encounter.ID)
		}
		rooms := make([]DungeonRoom, len(encounter.Rooms))
		for _, room := range encounter.Rooms {
			if room.Y != 0 || int(room.X) >= len(rooms) || used[room.Map] || room.Boss != (int(room.X) == len(rooms)-1) {
				return fmt.Errorf("Dazzlement dungeon %d room mismatch", encounter.ID)
			}
			script, ok := overlay.Maps[room.Map]
			if current, exists := c.Maps[room.Map]; exists {
				script, ok = current, true
			}
			owner := sectionCells(script.Cells, "[dungeon]")
			if !ok || script.Path == "" || len(owner) != 1 || owner[0].Type != 0 || owner[0].Value != int32(encounter.ID) {
				return fmt.Errorf("Dazzlement map %d source mismatch", room.Map)
			}
			typ := sectionCells(script.Cells, "[type]")
			expectedType := "[normal]"
			if want == 2 && room.Boss {
				expectedType = "[boss]"
			}
			if len(typ) != 1 || typ[0].Type != 6 || typ[0].Text != expectedType {
				return fmt.Errorf("Dazzlement map %d room class/type mismatch", room.Map)
			}
			rooms[room.X] = room
			used[room.Map] = true
		}
		for x, room := range rooms {
			if room.Map == 0 || room.X != byte(x) {
				return fmt.Errorf("Dazzlement dungeon %d missing room %d", encounter.ID, x)
			}
		}
		m.Rooms, m.Pending = rooms, nil
		resolved[encounter.ID] = d
	}
	if len(resolved) != len(overlay.Dungeons) || len(used) != len(overlay.Maps) {
		return fmt.Errorf("Dazzlement overlay has duplicate or unused entries")
	}
	for id, d := range resolved {
		c.Dungeons[id] = d
	}
	for id, script := range overlay.Maps {
		if _, exists := c.Maps[id]; !exists {
			c.Maps[id] = script
		}
	}
	return nil
}
