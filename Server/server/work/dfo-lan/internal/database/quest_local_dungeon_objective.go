package database

import (
	"context"
	"dfolan/internal/quest"
	"encoding/hex"
	"fmt"
	"time"
)

// A confirmed owned run may satisfy only a quest accepted before entry.
// Receipts survive abandonment, so an old run cannot be reused on reacceptance.
func (s *Store) RecordQuestDungeonObjective(ctx context.Context, account, id int64, run string, started time.Time, qid uint16, model string) (bool, error) {
	return s.RecordQuestDungeonObjectiveChecked(ctx, account, id, run, started, qid, model, DungeonObjectiveCheck{})
}

type DungeonObjectiveCheck = quest.DungeonObjectiveCheck

// Conversation objectives additionally check saved inventory and the current
// sequential child inside this same character lock. An absent item never
// consumes the run receipt; a later genuine conversation may try again.
func (s *Store) RecordQuestDungeonObjectiveChecked(ctx context.Context, account, id int64, run string, started time.Time, qid uint16, model string, check DungeonObjectiveCheck) (bool, error) {
	seed, err := hex.DecodeString(run)
	if err != nil || len(seed) != 16 || started.IsZero() || qid == 0 || qid == 65535 || model == "" {
		return false, fmt.Errorf("invalid dungeon objective evidence")
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	role := Character{ID: id, AccountID: account}
	if err = tx.QueryRow(ctx, `SELECT state FROM characters WHERE account_id=?1 AND id=?2 AND deleted_at IS NULL`, account, id).Scan(&role.State); err != nil {
		return false, err
	}
	entry := started
	if check.Sequence != nil {
		if !validQuestSequencePlan(*check.Sequence) {
			return false, fmt.Errorf("invalid sequence NPC plan")
		}
		var accepted time.Time
		if err = tx.QueryRow(ctx, `SELECT accepted_at FROM character_quests WHERE character_id=?1 AND quest_id=?2 AND status='accepted' AND progress_model LIKE ?3`, id, check.Sequence.Parent, QuestSequencePrefix+"%").Scan(&accepted); err != nil {
			return false, err
		}
		if accepted.After(started) {
			return false, tx.Commit(ctx)
		}
		if err = requireSequenceChild(ctx, tx, id, qid, *check.Sequence); err != nil {
			return false, err
		}
		// The source parent owns entry qualification for a later child.
		entry = time.Now()
	}
	var eligible bool
	expected := check.ExpectedProgress
	if expected == 0 {
		expected = 1
	}
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quests WHERE character_id=?1 AND quest_id=?2 AND status='accepted' AND progress_model=?3 AND progress=?5 AND accepted_at<=?4)`, id, qid, model, entry, expected).Scan(&eligible); err != nil {
		return false, err
	}
	if !eligible {
		return false, tx.Commit(ctx)
	}
	if check.Ready != nil {
		materials, err := lockAccountMaterials(ctx, tx, account)
		if err != nil {
			return false, err
		}
		ready, err := check.Ready(role, materials)
		if err != nil {
			return false, err
		}
		if !ready {
			return false, tx.Commit(ctx)
		}
	}
	tag, err := tx.Exec(ctx, `INSERT INTO character_quest_dungeon_objectives(character_id,run_id,quest_id,progress_model) VALUES(?1,?2,?3,?4) ON CONFLICT DO NOTHING`, id, run, qid, model)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx, `UPDATE character_quests SET progress=0 WHERE character_id=?1 AND quest_id=?2`, id, qid); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
