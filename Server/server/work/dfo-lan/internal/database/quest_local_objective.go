package database

import (
	"context"
	"dfolan/internal/savecontract"
	"encoding/hex"
	"fmt"
	"time"
)

// CompleteLocalQuestObjective marks one accepted objective satisfied. The caller
// must have verified the source condition itself; this only owns the durable
// transition and refuses a quest that is not this character's accepted quest
// under the same source and progress model.
func (s *Store) CompleteLocalQuestObjective(ctx context.Context, account, characterID int64, qid uint16, model string) (bool, error) {
	if qid == 0 || qid == 65535 || model == "" {
		return false, fmt.Errorf("invalid quest objective completion")
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE character_quests AS q SET progress=0 FROM characters c
 WHERE c.id=q.character_id AND c.account_id=?1 AND c.id=?2 AND c.deleted_at IS NULL
 AND q.quest_id=?3 AND q.status='accepted' AND q.progress_model=?4 AND q.progress<>0`,
		account, characterID, qid, model)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, tx.Commit(ctx)
}

// A server-owned run supplies the map and matching source objective IDs.
// A duplicate clear must not complete a newly accepted/reaccepted quest.
func (s *Store) RecordLocalQuestMapClear(ctx context.Context, account, characterID int64, run string, mapID uint32, model string, matching []uint16) (bool, error) {
	return s.recordQuestMapClear(ctx, account, characterID, run, mapID, model, matching, nil, time.Time{})
}

// A sequence room can complete only its currently owned step. A parent
// accepted after the run started cannot reuse that run's old room evidence.
func (s *Store) RecordQuestSequenceRoomClear(ctx context.Context, account, characterID int64, run string, mapID uint32, model string, child uint16, plan QuestSequencePlan, started time.Time) (bool, error) {
	if !validQuestSequencePlan(plan) || started.IsZero() {
		return false, fmt.Errorf("invalid sequential room clear evidence")
	}
	return s.recordQuestMapClear(ctx, account, characterID, run, mapID, model, []uint16{child}, &plan, started)
}

func (s *Store) recordQuestMapClear(ctx context.Context, account, characterID int64, run string, mapID uint32, model string, matching []uint16, sequence *QuestSequencePlan, started time.Time) (bool, error) {
	seed, err := hex.DecodeString(run)
	if err != nil || len(seed) != 16 || mapID == 0 || model == "" {
		return false, fmt.Errorf("invalid map clear evidence")
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var id int64
	if err = tx.QueryRow(ctx, `SELECT id FROM characters WHERE account_id=?1 AND id=?2`, account, characterID).Scan(&id); err != nil {
		return false, err
	}
	if sequence != nil {
		var accepted time.Time
		if err = tx.QueryRow(ctx, `SELECT accepted_at FROM character_quests WHERE character_id=?1 AND quest_id=?2 AND status='accepted' AND progress_model LIKE ?3`, id, sequence.Parent, QuestSequencePrefix+"%").Scan(&accepted); err != nil {
			return false, err
		}
		if accepted.After(started) {
			return false, tx.Commit(ctx)
		}
		for _, qid := range matching {
			if err = requireSequenceChild(ctx, tx, id, qid, *sequence); err != nil {
				return false, err
			}
		}
	}
	// Hidden room events use a separate receipt namespace: consuming a step
	// must not pre-empt ordinary quests' end-of-run map-clear settlement.
	insert := `INSERT INTO character_map_clears(character_id,run_id,map_id,source_version) VALUES(?1,?2,?3,'` + savecontract.Identity() + `') ON CONFLICT DO NOTHING`
	args := []any{id, run, mapID}
	if sequence != nil {
		insert = `INSERT INTO character_sequence_room_clears(character_id,run_id,main_quest,child_quest,map_id) VALUES(?1,?2,?3,?4,?5) ON CONFLICT DO NOTHING`
		args = []any{id, run, sequence.Parent, matching[0], mapID}
	}
	tag, err := tx.Exec(ctx, insert, args...)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, tx.Commit(ctx)
	}
	for _, qid := range matching {
		if qid == 0 || qid == 65535 {
			return false, fmt.Errorf("invalid quest identity")
		}
		_, err = tx.Exec(ctx, `UPDATE character_quests SET progress=0 WHERE character_id=?1 AND quest_id=?2 AND status='accepted' AND progress=1 AND progress_model=?3`, id, qid, model)
		if err != nil {
			return false, err
		}
	}
	return true, tx.Commit(ctx)
}
