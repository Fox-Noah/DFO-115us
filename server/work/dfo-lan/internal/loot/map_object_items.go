package loot

import (
	"dfolan/internal/catalog"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"fmt"
)

// PlanMapObjectItems handles declared fixed-attempt, per-ten-thousand item
// tables. Empty/global random pools and special over-scaled event tables are
// not reinterpreted as ordinary materials. No inventory is changed here.
func PlanMapObjectItems(d *dungeon.Session, maps *catalog.DungeonCatalog, items catalog.LootCatalog, seed uint32) ([]protocol.MapObjectItem, error) {
	if d == nil || maps == nil || d.Definition.ItemDropsDisabled() {
		return nil, nil
	}
	if cached, ok := d.MapObjectItems[d.Room.Map]; ok {
		return append([]protocol.MapObjectItem(nil), cached...), nil
	}
	pools, err := catalog.MapObjectItemPools(d.Definition, d.Maze.Index)
	if err != nil || len(pools) == 0 {
		return nil, err
	}
	script, err := maps.MapScript(d.Room.Map)
	if err != nil {
		return nil, err
	}
	sources, err := catalog.ParseMapObjectItems(script)
	if err != nil {
		return nil, err
	}
	rng := RNG{Seed: seed}
	var out []protocol.MapObjectItem
	for _, source := range sources {
		choices := pools[source.Group]
		var total uint64
		for _, choice := range choices {
			total += uint64(choice.Rate)
		}
		if source.Rolls <= 0 || total == 0 || total > 10000 {
			continue
		}
		if source.Rolls > 255 {
			return nil, fmt.Errorf("too many fixed object item attempts")
		}
		for n := int32(0); n < source.Rolls; n++ {
			roll := rng.Next(10000)
			var selected uint32
			for _, choice := range choices {
				if roll < choice.Rate {
					selected = choice.Template
					break
				}
				roll -= choice.Rate
			}
			// Keep the original empty probability and unresolved candidates;
			// never redistribute their chance to the remaining templates.
			if selected == 0 || items.Items[selected].Kind != "stackable" {
				continue
			}
			out = append(out, protocol.MapObjectItem{Source: source.Index, Template: selected, Amount: 1})
		}
	}
	if len(out) > 255 || (len(out) > 0 && (d.NextEntity == 0 || uint64(d.NextEntity)+uint64(len(out)) >= 65535)) {
		return nil, fmt.Errorf("map object item identity exhausted")
	}
	for i := range out {
		out[i].Object = uint32(d.NextEntity)
		d.NextEntity++
	}
	if d.MapObjectItems == nil {
		d.MapObjectItems = map[uint32][]protocol.MapObjectItem{}
	}
	d.MapObjectItems[d.Room.Map] = append([]protocol.MapObjectItem(nil), out...)
	return out, nil
}
