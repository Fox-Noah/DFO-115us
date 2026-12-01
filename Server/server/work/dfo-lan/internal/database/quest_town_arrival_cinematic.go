package database

import (
	"context"
	"fmt"
)

// This is a lazy, per-accepted-quest migration, never a blanket zero-progress
// completion. Run and dungeon in the clear outcome bind map evidence to the
// source scenario, and both receipts must be newer than this acceptance.
func (s *Store) MigrateTownArrivalCinematic(ctx context.Context, account, characterID int64, id uint16, oldModel, model string, dungeon uint32, maps []uint32) error {
	if id == 0 || oldModel == "" || model == "" || dungeon == 0 {
		return fmt.Errorf("invalid arrival cinematic migration")
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var proof bool
	for _, mapID := range maps {
		var found bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quests q
   JOIN characters c ON c.id=q.character_id
   JOIN character_map_clears m ON m.character_id=q.character_id AND m.map_id=?7 AND m.cleared_at>=q.accepted_at
   JOIN character_events e ON e.character_id=q.character_id AND e.event_key='clear:'||m.run_id AND e.created_at>q.accepted_at
   WHERE c.account_id=?1 AND c.id=?2 AND c.deleted_at IS NULL AND q.quest_id=?3 AND q.status='accepted' AND q.progress_model=?4
   AND json_extract(e.outcome,'$.Run')=m.run_id AND json_extract(e.outcome,'$.dungeon_id')=?6)`, account, characterID, id, oldModel, model, dungeon, mapID).Scan(&found)
		if err != nil {
			return err
		}
		proof = proof || found
	}
	progress := 1
	if proof {
		progress = 0
	}
	_, err = tx.Exec(ctx, `UPDATE character_quests AS q SET progress=?6,progress_model=?5 FROM characters c
  WHERE c.id=q.character_id AND c.account_id=?1 AND c.id=?2 AND c.deleted_at IS NULL
  AND q.quest_id=?3 AND q.status='accepted' AND q.progress_model=?4`, account, characterID, id, oldModel, model, progress)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
