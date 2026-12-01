package database

import (
	"context"
	"dfolan/internal/quest"
	"encoding/json"
	"fmt"
)

func lockAccountMaterials(ctx context.Context, tx *localQuestTx, account int64) (json.RawMessage, error) {
	if _, err := tx.Exec(ctx, `INSERT INTO account_material_storage(account_id) VALUES(?1) ON CONFLICT(account_id) DO NOTHING`, account); err != nil {
		return nil, err
	}
	var raw json.RawMessage
	err := tx.QueryRow(ctx, `SELECT counts FROM account_material_storage WHERE account_id=?1`, account).Scan(&raw)
	return raw, err
}

type QuestItemObjective = quest.QuestItemObjective

// Inventory readiness is reversible: spending a required stack elsewhere must
// return the quest to pending. Recompute against locked saved state, never the
// caller's potentially stale session snapshot. This does not consume materials.
func (s *Store) RefreshItemQuestObjectives(ctx context.Context, account, id int64, checks []QuestItemObjective) ([]uint16, error) {
	if len(checks) == 0 {
		return nil, nil
	}
	seen := map[uint16]bool{}
	for _, c := range checks {
		if c.ID == 0 || c.ID == 65535 || c.Model == "" || c.Ready == nil || seen[c.ID] {
			return nil, fmt.Errorf("invalid item quest objective")
		}
		seen[c.ID] = true
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var role Character
	locked, lockErr := lockCharacter(ctx, tx.txHandle, account, id)
	role = locked
	err = lockErr
	if err != nil {
		return nil, err
	}
	materials, err := lockAccountMaterials(ctx, tx, account)
	if err != nil {
		return nil, err
	}
	var changed []uint16
	for _, c := range checks {
		var status, model string
		var progress uint32
		err = tx.QueryRow(ctx, `SELECT status,progress_model,progress FROM character_quests WHERE character_id=?1 AND quest_id=?2`, id, c.ID).Scan(&status, &model, &progress)
		if err != nil {
			return nil, err
		}
		if status != "accepted" {
			continue
		}
		if model != c.Model || progress > 1 {
			return nil, fmt.Errorf("item quest %d requires progress migration", c.ID)
		}
		ready, err := c.Ready(role, materials)
		if err != nil {
			return nil, err
		}
		want := uint32(1)
		if ready {
			want = 0
		}
		if want == progress {
			continue
		}
		if _, err = tx.Exec(ctx, `UPDATE character_quests SET progress=?3 WHERE character_id=?1 AND quest_id=?2`, id, c.ID, want); err != nil {
			return nil, err
		}
		changed = append(changed, c.ID)
	}
	return changed, tx.Commit(ctx)
}
