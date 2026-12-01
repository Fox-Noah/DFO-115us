package catalog

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
	"strings"
)

type TowerGriefLayer struct {
	Floor         uint32 `json:"floor"`
	Dungeon       uint32 `json:"dungeon"`
	DungeonPath   string `json:"dungeon_path"`
	DungeonSHA256 string `json:"dungeon_sha256"`
	Map           uint32 `json:"map"`
	RewardRule    string `json:"reward_rule"`
}

type TowerGriefOverlay struct {
	SourceChecksum string                  `json:"source_checksum"`
	TopLayer       uint16                  `json:"top_layer"`
	DailyEntries   uint16                  `json:"daily_entries"`
	Layers         []TowerGriefLayer       `json:"layers"`
	Maps           map[uint32]ScriptRecord `json:"maps"`
}

// ImportTowerGriefOverlay follows the PVF's explicit floor-to-dungeon table and
// each MAP's [dungeon] owner. Tower DGN mazes do not have ordinary
// [map specification] cells; their maps therefore cannot be imported by the
// ordinary room collector.
func ImportTowerGriefOverlay(a pvf.Reader) (TowerGriefOverlay, error) {
	if a == nil {
		return TowerGriefOverlay{}, fmt.Errorf("nil tower source archive")
	}
	return importTowerGriefOverlay(towerArchiveSource(a))
}

func importTowerGriefOverlay(source towerScriptSource) (TowerGriefOverlay, error) {
	var out TowerGriefOverlay
	out.SourceChecksum = source.checksum
	rules, err := source.read("etc/towerofgrief.etc")
	if err != nil {
		return out, err
	}
	top := sectionCells(rules.Cells, "[top layer]")
	if len(top) != 1 || top[0].Type != 0 || top[0].Value <= 0 || top[0].Value > 65535 {
		return out, fmt.Errorf("unexpected Tower of Grief top layer")
	}
	out.TopLayer = uint16(top[0].Value)
	topLayer := int32(out.TopLayer)
	entries := sectionCells(rules.Cells, "[account enterable max count]")
	if len(entries) != 1 || entries[0].Type != 0 || entries[0].Value <= 0 || entries[0].Value > 65535 {
		return out, fmt.Errorf("invalid Tower of Grief account entry limit")
	}
	out.DailyEntries = uint16(entries[0].Value)
	rewardRows := sectionCells(rules.Cells, "[each layer dungeon clear reward]")
	if len(rewardRows)%3 != 0 || len(rewardRows) == 0 {
		return out, fmt.Errorf("invalid Tower of Grief reward rules")
	}
	rewardRules := make([]string, topLayer+1)
	last := int32(0)
	for i := 0; i < len(rewardRows); i += 3 {
		start, end, name := rewardRows[i], rewardRows[i+1], rewardRows[i+2]
		if start.Type != 0 || end.Type != 0 || name.Type != 6 || start.Value != last+1 || end.Value < start.Value || end.Value > topLayer ||
			strings.TrimSpace(name.Text) == "" {
			return out, fmt.Errorf("invalid Tower of Grief reward interval")
		}
		for floor := start.Value; floor <= end.Value; floor++ {
			rewardRules[floor] = name.Text
		}
		last = end.Value
	}
	if last != topLayer {
		return out, fmt.Errorf("incomplete Tower of Grief reward rules")
	}
	rows := sectionCells(rules.Cells, "[each layer matching dungeon]")
	if len(rows) != int(topLayer)*3 {
		return out, fmt.Errorf("Tower of Grief layer table has %d cells", len(rows))
	}
	dungeonIndex, err := source.read("list/dungeon.lst")
	if err != nil {
		return out, err
	}
	dungeons, err := ParseIndex(dungeonIndex.Cells)
	if err != nil {
		return out, err
	}
	dungeonPaths := make(map[uint32]string, len(dungeons))
	for _, row := range dungeons {
		dungeonPaths[row.ID] = row.Path
	}
	for i := 0; i < len(rows); i += 3 {
		floor := uint32(i/3 + 1)
		if rows[i].Type != 0 || rows[i].Value != int32(floor) || rows[i+1].Type != 0 || rows[i+1].Value <= 0 || rows[i+2].Type != 0 || rows[i+2].Value != -1 {
			return out, fmt.Errorf("unsupported Tower of Grief layer row %d", floor)
		}
		id := uint32(rows[i+1].Value)
		path := dungeonPaths[id]
		if path == "" {
			return out, fmt.Errorf("Tower of Grief floor %d has unexpected dungeon %d", floor, id)
		}
		script, err := source.resolve(path)
		if err != nil {
			return out, err
		}
		out.Layers = append(out.Layers, TowerGriefLayer{Floor: floor, Dungeon: id, DungeonPath: script.Path, DungeonSHA256: script.SHA256, RewardRule: rewardRules[floor]})
	}
	out.Maps = make(map[uint32]ScriptRecord, topLayer)
	floorByDungeon := make(map[uint32]int, topLayer)
	for i, layer := range out.Layers {
		if _, exists := floorByDungeon[layer.Dungeon]; exists {
			return out, fmt.Errorf("duplicate Tower of Grief dungeon %d", layer.Dungeon)
		}
		floorByDungeon[layer.Dungeon] = i
	}
	selected := make(map[uint32]bool, len(floorByDungeon))
	for id := range floorByDungeon {
		selected[id] = true
	}
	maps, err := towerOwnedMaps(source, selected, "Tower of Grief")
	if err != nil {
		return out, err
	}
	for _, row := range maps {
		script := row.Script
		owner := sectionCells(script.Cells, "[dungeon]")
		index := floorByDungeon[uint32(owner[0].Value)]
		if out.Layers[index].Map != 0 {
			return out, fmt.Errorf("Tower of Grief map %d has duplicate owner", row.ID)
		}
		out.Layers[index].Map = row.ID
		out.Maps[row.ID] = script
	}
	if len(out.Maps) != int(topLayer) {
		return out, fmt.Errorf("Tower of Grief maps: got %d, want %d", len(out.Maps), topLayer)
	}
	for _, layer := range out.Layers {
		if layer.Map == 0 {
			return out, fmt.Errorf("Tower of Grief floor %d has no map", layer.Floor)
		}
	}
	return out, nil
}

// ApplyTowerGriefMaps validates and attaches the prepared source table.
func ApplyTowerGriefMaps(c *DungeonCatalog, overlay TowerGriefOverlay) error {
	if c == nil {
		return fmt.Errorf("nil dungeon catalog")
	}
	topLayer := int(overlay.TopLayer)
	if topLayer == 0 || overlay.DailyEntries == 0 || len(overlay.Layers) != topLayer || len(overlay.Maps) != topLayer {
		return fmt.Errorf("Tower of Grief overlay source mismatch or incomplete")
	}
	resolved := make(map[uint32]DungeonDefinition, topLayer)
	seenMaps := make(map[uint32]bool, topLayer)
	for i, layer := range overlay.Layers {
		if layer.Floor != uint32(i+1) || layer.Map == 0 || layer.Dungeon == 0 || layer.DungeonPath == "" ||
			strings.TrimSpace(layer.RewardRule) == "" {
			return fmt.Errorf("Tower of Grief layer %d is incomplete", i+1)
		}
		d, ok := c.Dungeons[layer.Dungeon]
		if !ok || d.Script.Path != layer.DungeonPath || len(d.Mazes) != 1 || seenMaps[layer.Map] {
			return fmt.Errorf("Tower of Grief layer %d dungeon or map identity mismatch", layer.Floor)
		}
		d.Mazes = append([]DungeonMaze(nil), d.Mazes...)
		m := &d.Mazes[0]
		if m.Quest != 0 || m.Size != [2]byte{1, 1} || m.Start != [2]byte{} || m.Boss != [2]byte{} || len(m.Rooms) != 0 || len(m.Pending) != 1 || m.Pending[0] != "unsupported room specification" {
			return fmt.Errorf("Tower of Grief layer %d has unexpected maze", layer.Floor)
		}
		script, ok := overlay.Maps[layer.Map]
		if current, exists := c.Maps[layer.Map]; exists {
			script, ok = current, true
		}
		owner := sectionCells(script.Cells, "[dungeon]")
		if !ok || script.Path == "" || len(owner) != 1 || owner[0].Type != 0 || owner[0].Value != int32(layer.Dungeon) {
			return fmt.Errorf("Tower of Grief layer %d map source mismatch", layer.Floor)
		}
		m.Rooms = []DungeonRoom{{X: 0, Y: 0, Map: layer.Map, Boss: true}}
		m.Pending = nil
		d.TowerGriefFloor = uint16(layer.Floor)
		d.Tower = &TowerRuntime{Key: "grief", Floor: uint16(layer.Floor), TopFloor: overlay.TopLayer, DailyEntries: overlay.DailyEntries, ResetHourUTC: 9, RewardRule: layer.RewardRule}
		resolved[layer.Dungeon] = d
		seenMaps[layer.Map] = true
	}
	if len(resolved) != topLayer {
		return fmt.Errorf("duplicate Tower of Grief dungeon in overlay")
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

// TowerGriefFloors returns only the source-verified runtime layer mapping.
// Index zero is unused; callers must not infer dungeon IDs from floor numbers.
func (c *DungeonCatalog) TowerGriefFloors() ([]uint32, error) {
	if c == nil {
		return nil, fmt.Errorf("nil dungeon catalog")
	}
	var top uint16
	for _, d := range c.Dungeons {
		if d.Tower != nil && d.Tower.Key == "grief" {
			if top != 0 && top != d.Tower.TopFloor {
				return nil, fmt.Errorf("inconsistent Tower of Grief top layer")
			}
			top = d.Tower.TopFloor
		}
	}
	return c.TowerFloors("grief", top)
}

// TowerFloors builds a verified in-memory lookup for any attached tower.
func (c *DungeonCatalog) TowerFloors(key string, top uint16) ([]uint32, error) {
	if c == nil || key == "" || top == 0 {
		return nil, fmt.Errorf("invalid tower floor request")
	}
	floors := make([]uint32, int(top)+1)
	for id, d := range c.Dungeons {
		if d.Tower == nil || d.Tower.Key != key {
			continue
		}
		if d.Tower.TopFloor != top || d.Tower.Floor == 0 || d.Tower.Floor > top || floors[d.Tower.Floor] != 0 {
			return nil, fmt.Errorf("invalid or duplicate %s tower floor", key)
		}
		floors[d.Tower.Floor] = id
	}
	for floor := 1; floor <= int(top); floor++ {
		if floors[floor] == 0 {
			return nil, fmt.Errorf("missing %s tower floor %d", key, floor)
		}
	}
	return floors, nil
}
