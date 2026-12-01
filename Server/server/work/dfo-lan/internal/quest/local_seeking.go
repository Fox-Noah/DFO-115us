package quest

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
	"sort"
)

type ConsumedItem struct {
	Slot   uint16 `json:"slot"`
	Amount uint32 `json:"amount"`
}

func Seeking(d catalog.QuestDefinition) ([]ItemNeed, bool) {
	if len(d.Pending) != 0 || d.Kind != "[seeking]" {
		return nil, false
	}
	sub := cells(d.Script.Cells, "[sub type]")
	if len(sub) != 1 || sub[0].Type != 0 || sub[0].Value != -1 {
		return nil, false
	}
	c := d.ObjectiveCells
	if len(c) < 2 || len(c)%2 != 0 {
		return nil, false
	}
	seen := map[uint32]bool{}
	var need []ItemNeed
	for i := 0; i < len(c); i += 2 {
		if c[i].Type != 0 || c[i+1].Type != 0 || c[i].Value <= 1 || c[i+1].Value <= 0 {
			return nil, false
		}
		n := ItemNeed{uint32(c[i].Value), uint32(c[i+1].Value)}
		if seen[n.Template] {
			return nil, false
		}
		seen[n.Template] = true
		need = append(need, n)
	}
	return need, true
}

func seekingReady(b inventory.Bag, m inventory.AccountMaterials, need []ItemNeed) bool {
	if len(need) == 0 {
		return false
	}
	for _, n := range need {
		var have uint64
		for _, row := range b.Items {
			if row.Template == n.Template {
				have += uint64(row.Amount)
			}
		}
		have += uint64(m.Count(n.Template))
		if have < uint64(n.Amount) {
			return false
		}
	}
	return true
}

// Source quantities are handed in once at reward settlement. That consumption
// point is a local 90CN compatibility policy; native inventory deduction timing
// is not claimed recovered. Only stack rows are eligible, never worn equipment.
// Account-material spends have no observed CMD34 row space, so the returned
// consumed list covers ordinary-bag slots only.
func settleSeeking(raw, stored json.RawMessage, need []ItemNeed) (json.RawMessage, json.RawMessage, []ConsumedItem, error) {
	b, err := inventory.ReadBag(raw)
	if err != nil {
		return nil, nil, nil, err
	}
	m, err := inventory.ReadAccountMaterials(stored)
	if err != nil {
		return nil, nil, nil, err
	}
	if !seekingReady(b, m, need) {
		return nil, nil, nil, ErrObjectiveIncomplete
	}
	b.Items = append([]inventory.BagItem(nil), b.Items...)
	// Stable slot order decides which split stack is spent first.
	sort.SliceStable(b.Items, func(i, j int) bool { return b.Items[i].Slot < b.Items[j].Slot })
	var spent []ConsumedItem
	for _, n := range need {
		left := n.Amount
		for i := range b.Items {
			row := &b.Items[i]
			if row.Template != n.Template || left == 0 {
				continue
			}
			used := row.Amount
			if used > left {
				used = left
			}
			row.Amount -= used
			left -= used
			spent = append(spent, ConsumedItem{Slot: row.Slot, Amount: used})
		}
		if left != 0 {
			if m, _, err = m.Spend(n.Template, left); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	rows := b.Items[:0]
	for _, row := range b.Items {
		if row.Amount > 0 {
			rows = append(rows, row)
		}
	}
	b.Items = rows
	state, err := inventory.SaveBag(raw, b)
	if err != nil {
		return nil, nil, nil, err
	}
	counts, err := m.Save()
	return state, counts, spent, err
}

// Preserve other existing collection forms; only catalog-confirmed stackable
// pairs enter the shared-material deduction consumer.
func (s *Service) seekMeetStacks(d catalog.QuestDefinition) ([]ItemNeed, uint32, bool) {
	objective, ok := SeekMeet(d)
	if !ok || s.Inventory == nil {
		return nil, 0, false
	}
	seen := map[uint32]bool{}
	for _, need := range objective.Items {
		item, present := s.Inventory.Catalog.Items[need.Template]
		if !present || item.Kind != "stackable" || need.Template <= 1 || seen[need.Template] {
			return nil, 0, false
		}
		seen[need.Template] = true
	}
	return objective.Items, objective.NPC, true
}

func (s *Service) refreshSeeking(ctx context.Context, role character.Character, only uint16) ([]uint16, error) {
	states, err := s.Store.Quests(ctx, role.AccountID, role.ID)
	if err != nil {
		return nil, err
	}
	var checks []QuestItemObjective
	for _, q := range states {
		if q.Status != "accepted" || only != 0 && q.ID != only {
			continue
		}
		d, sourceErr := s.Catalog.Definition(uint32(q.ID))
		ok := sourceErr == nil
		if !ok {
			continue
		}
		need, ok := Seeking(d)
		if !ok {
			continue
		}
		if q.ProgressModel != SeekingItems {
			return nil, fmt.Errorf("quest %d requires seeking progress migration", q.ID)
		}
		checks = append(checks, QuestItemObjective{ID: q.ID, Model: SeekingItems, Ready: func(current character.Character, stored json.RawMessage) (bool, error) {
			b, err := inventory.ReadBag(current.State)
			if err != nil {
				return false, err
			}
			m, err := inventory.ReadAccountMaterials(stored)
			if err != nil {
				return false, err
			}
			return seekingReady(b, m, need), nil
		}})
	}
	changed, err := s.Local.RefreshItemQuestObjectives(ctx, role.AccountID, role.ID, checks)
	if err != nil {
		return nil, err
	}
	stages, err := s.refreshSeekMeet(ctx, role, states, only)
	return append(changed, stages...), err
}
