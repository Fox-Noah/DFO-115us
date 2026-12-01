package quest

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"fmt"
)

const (
	QuestClear       = "dependent-quests-remaining-v1"
	CountedHuntEnemy = "counted-monster-hunt-remaining-v2"
)

func dependentQuests(d catalog.QuestDefinition) ([]uint16, bool) {
	if d.Kind != "[quest clear]" || len(d.Pending) != 0 || len(d.ObjectiveCells) == 0 {
		return nil, false
	}
	seen := map[uint16]bool{}
	var ids []uint16
	for _, c := range d.ObjectiveCells {
		if c.Type != 0 || c.Value <= 0 || c.Value >= 65535 || uint32(c.Value) == d.ID || seen[uint16(c.Value)] {
			return nil, false
		}
		seen[uint16(c.Value)] = true
		ids = append(ids, uint16(c.Value))
	}
	return ids, true
}

func mainQuest(d catalog.QuestDefinition) uint32 {
	// Source3511 repeats the same scalar section twice. Preserve its raw
	// cells and reward fingerprint, but do not lose the owning parent. Every
	// occurrence must contain exactly one identical valid parent identity.
	var parent uint32
	for i, c := range d.Script.Cells {
		if c.Type != 3 || c.Text != "[main quest]" {
			continue
		}
		if i+1 >= len(d.Script.Cells) {
			return 0
		}
		v := d.Script.Cells[i+1]
		if v.Type != 0 || v.Value <= 0 || v.Value >= 65535 ||
			i+2 < len(d.Script.Cells) && d.Script.Cells[i+2].Type != 3 {
			return 0
		}
		if parent != 0 && parent != uint32(v.Value) {
			return 0
		}
		parent = uint32(v.Value)
	}
	return parent
}

func countedHunt(d catalog.QuestDefinition) (dungeon, enemy, count uint32, ok bool) {
	c := d.ObjectiveCells
	if len(d.Pending) != 0 || (d.Kind != "[hunt enemy]" || len(c) != 5) && (d.Kind != "[hunt monster]" || len(c) != 4) {
		return
	}
	for _, v := range c {
		if v.Type != 0 {
			return
		}
	}
	if c[0].Value <= 0 || c[1].Value != -1 || c[2].Value <= 0 {
		return
	}
	// Five-cell hunt-enemy uses category at column four and count at five.
	// In scoped source rows category 1 resolves to monster, 2 to aicharacter,
	// 3 to passiveobject. Do not treat a passiveobject category as three kills.
	quantity := c[3].Value
	if len(c) == 5 {
		if c[3].Value != 1 {
			return
		}
		quantity = c[4].Value
	}
	if quantity <= 0 {
		return
	}
	return uint32(c[0].Value), uint32(c[2].Value), uint32(quantity), true
}

// Hidden objectives are accepted atomically with their owning main quest. They
// have no separate reward settlement and cannot be offered as independent quests.
func (s *Service) dependentAcceptances(d catalog.QuestDefinition) ([]QuestAcceptance, error) {
	ids, ok := dependentQuests(d)
	if !ok {
		return nil, fmt.Errorf("invalid dependent quest objective")
	}
	var out []QuestAcceptance
	for _, id := range ids {
		child, sourceErr := s.Catalog.Definition(uint32(id))
		found := sourceErr == nil
		if !found || mainQuest(child) != d.ID {
			return nil, fmt.Errorf("quest %d is not an owned objective of %d", id, d.ID)
		}
		initial, model, err := InitialProgress(child)
		if err != nil || model == QuestClear {
			return nil, fmt.Errorf("quest %d has unsupported dependent objective", id)
		}
		out = append(out, QuestAcceptance{ID: id, Initial: initial, Model: model})
	}
	return out, nil
}

func (s *Service) refreshDependentQuests(ctx context.Context, role character.Character) error {
	states, err := s.Store.Quests(ctx, role.AccountID, role.ID)
	if err != nil {
		return err
	}
	for _, q := range states {
		if q.Status != "accepted" || q.ProgressModel != QuestClear {
			continue
		}
		d, sourceErr := s.Catalog.Definition(uint32(q.ID))
		ok := sourceErr == nil
		if !ok {
			return fmt.Errorf("dependent main quest %d absent", q.ID)
		}
		children, err := s.dependentAcceptances(d)
		if err != nil {
			return err
		}
		if err = s.Local.RefreshDependentQuest(ctx, role.AccountID, role.ID, q.ID, QuestClear, children); err != nil {
			return err
		}
	}
	return nil
}
