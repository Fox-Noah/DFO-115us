package database

import (
	"context"
	"dfolan/internal/quest"
	"fmt"
)

// QuestTriggerObjective computes a source objective's packed trigger from the
// locked saved character, shared materials and current accepted quest state.
// It updates objective progress only; completion/reward receipts are untouched.
type QuestTriggerObjective = quest.QuestTriggerObjective

func (s *Store) RefreshQuestTriggerObjectives(ctx context.Context, account, id int64, checks []QuestTriggerObjective) ([]uint16, error) {
	if len(checks) == 0 {
		return nil, nil
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	role := Character{ID: id, AccountID: account}
	if err = tx.QueryRow(ctx, `SELECT state FROM characters WHERE account_id=?1 AND id=?2 AND deleted_at IS NULL`, account, id).Scan(&role.State); err != nil {
		return nil, err
	}
	materials, err := lockAccountMaterials(ctx, tx, account)
	if err != nil {
		return nil, err
	}
	var changed []uint16
	seen := map[uint16]bool{}
	for _, c := range checks {
		if c.ID == 0 || c.ID == 65535 || c.Model == "" || c.Advance == nil || seen[c.ID] {
			return nil, fmt.Errorf("invalid quest trigger objective")
		}
		seen[c.ID] = true
		var status, model string
		var progress uint32
		if err = tx.QueryRow(ctx, `SELECT status,progress_model,progress FROM character_quests WHERE character_id=?1 AND quest_id=?2`, id, c.ID).Scan(&status, &model, &progress); err != nil {
			return nil, err
		}
		if status != "accepted" || model != c.Model {
			return nil, fmt.Errorf("quest trigger is not accepted under its source model")
		}
		want, err := c.Advance(role, materials, progress)
		if err != nil {
			return nil, err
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
