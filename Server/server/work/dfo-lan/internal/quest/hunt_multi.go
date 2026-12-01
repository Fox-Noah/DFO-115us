package quest

import (
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/dungeon"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

const MultiMonsterHuntPrefix = "multi-monster-hunt-v1:"

type HuntTarget struct{ Dungeon, Template, Amount uint32 }

// Supported groups are physical monsters only. The model includes every
// ordered source tuple so changed quantities cannot reuse old per-goal saves.
func multiMonsterHunt(d catalog.QuestDefinition) (targets []HuntTarget, initial uint32, model string, ok bool) {
	stride := 0
	switch d.Kind {
	case "[hunt enemy]":
		stride = 5
	case "[hunt monster]":
		stride = 4
	default:
		return
	}
	c := d.ObjectiveCells
	if len(d.Pending) != 0 || len(c) < stride*2 || len(c)%stride != 0 || len(c)/stride > 1024 {
		return
	}
	seen := map[[2]uint32]bool{}
	var total uint64
	var fingerprint []byte
	for i := 0; i < len(c); i += stride {
		for _, v := range c[i : i+stride] {
			if v.Type != 0 {
				return nil, 0, "", false
			}
			fingerprint = binary.LittleEndian.AppendUint32(fingerprint, uint32(v.Value))
		}
		if c[i].Value <= 0 || c[i+1].Value != -1 || c[i+2].Value <= 0 || stride == 5 && c[i+3].Value != 1 {
			return nil, 0, "", false
		}
		quantity := c[i+stride-1].Value
		if quantity <= 0 {
			return nil, 0, "", false
		}
		target := HuntTarget{uint32(c[i].Value), uint32(c[i+2].Value), uint32(quantity)}
		key := [2]uint32{target.Dungeon, target.Template}
		if seen[key] {
			return nil, 0, "", false
		}
		seen[key] = true
		targets = append(targets, target)
		total += uint64(target.Amount)
	}
	if total > math.MaxUint32 {
		return nil, 0, "", false
	}
	hash := sha256.Sum256(append([]byte(d.Kind), fingerprint...))
	return targets, uint32(total), fmt.Sprintf("%s%x", MultiMonsterHuntPrefix, hash), true
}

func multiHuntMatch(en *Entry, run *dungeon.Session, entity uint16) (int, bool) {
	if en == nil || !en.Implemented || !strings.HasPrefix(en.Model, MultiMonsterHuntPrefix) || en.ID == 0 || en.ID >= 65535 || run == nil || !run.Loaded || !run.Dead[entity] || run.Unowned[entity] || en.ID != uint32(run.Maze.Quest) && en.MainQuest != uint32(run.Maze.Quest) {
		return 0, false
	}
	for _, monster := range run.Monsters {
		if monster.Entity != entity || monster.APC || monster.NonCombat {
			continue
		}
		for i, t := range en.HuntTargets {
			if t.Dungeon == run.Definition.ID && t.Template == monster.SourceTemplate() {
				return i, true
			}
		}
	}
	return 0, false
}
