package catalog

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
)

// The small script-reader seam keeps fixtures on the same import path as PVF.
type towerScriptSource struct {
	checksum string
	read     func(string) (ScriptRecord, error)
	resolve  func(string) (ScriptRecord, error)
}

func towerArchiveSource(a pvf.Reader) towerScriptSource {
	return towerScriptSource{a.Snapshot().Checksum, func(path string) (ScriptRecord, error) { return ReadScript(a, path) }, func(path string) (ScriptRecord, error) { return ResolveScript(a, path) }}
}

type towerOwnedMap struct {
	ID     uint32
	Script ScriptRecord
}

// A tower names its DGN table; MAP ownership closes those actual references.
// LIST paths can be moved by a mod. Unselected owners (including removed
// floors retained in LIST) do not become part of this tower's active closure.
func towerOwnedMaps(source towerScriptSource, selected map[uint32]bool, tower string) ([]towerOwnedMap, error) {
	index, err := source.read("list/map.lst")
	if err != nil {
		return nil, err
	}
	rows, err := ParseIndex(index.Cells)
	if err != nil {
		return nil, err
	}
	var out []towerOwnedMap
	for _, row := range rows {
		script, err := source.resolve(row.Path)
		if err != nil {
			return nil, fmt.Errorf("%s MAP LIST %d (%s): %w", tower, row.ID, row.Path, err)
		}
		owners := sectionCells(script.Cells, "[dungeon]")
		if len(owners) != 1 || owners[0].Type != 0 || owners[0].Value <= 0 {
			for _, owner := range owners {
				if owner.Type == 0 && owner.Value > 0 && selected[uint32(owner.Value)] {
					return nil, fmt.Errorf("%s map %d has invalid owner declaration", tower, row.ID)
				}
			}
			continue
		}
		if !selected[uint32(owners[0].Value)] {
			continue
		}
		if row.ID == 0 {
			return nil, fmt.Errorf("%s map ID zero cannot be encoded as a room", tower)
		}
		out = append(out, towerOwnedMap{row.ID, script})
	}
	return out, nil
}
