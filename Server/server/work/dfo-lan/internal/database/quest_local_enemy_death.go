package database

import (
	"context"
	"encoding/hex"
	"fmt"
	"time"
)

// The run/entity receipt survives reconnects and abandon/reaccept. A duplicate
// death cannot decrement another quest, or a new acceptance of the same quest.
func (s *Store) RecordQuestEnemyDeath(ctx context.Context, account, characterID int64, run string, entity uint16, started time.Time, matches []QuestAcceptance, targets ...QuestTargetMatch) (bool, error) {
	seed, err := hex.DecodeString(run)
	if err != nil || len(seed) != 16 || entity == 0 || started.IsZero() {
		return false, fmt.Errorf("invalid owned enemy death evidence")
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var owned int64
	if err = tx.QueryRow(ctx, `SELECT id FROM characters WHERE account_id=?1 AND id=?2 AND deleted_at IS NULL`, account, characterID).Scan(&owned); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO character_quest_enemy_deaths(character_id,run_id,entity) VALUES(?1,?2,?3) ON CONFLICT DO NOTHING`, characterID, run, entity)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, tx.Commit(ctx)
	}
	changed := false
	for _, q := range matches {
		if q.ID == 0 || q.ID == 65535 || q.Model == "" || q.Initial == 0 {
			return false, fmt.Errorf("invalid hunt objective")
		}
		tag, err = tx.Exec(ctx, `UPDATE character_quests AS q SET progress=progress-1
 WHERE character_id=?1 AND quest_id=?2 AND status='accepted' AND progress_model=?3
 AND progress>0 AND progress<=?4 AND `+questDeathStartEligibility, characterID, q.ID, q.Model, q.Initial, started, QuestSequencePrefix+"%")
		if err != nil {
			return false, err
		}
		changed = changed || tag.RowsAffected() > 0
	}
	seen := map[uint16]bool{}
	for _, target := range targets {
		q := target.Quest
		if q.ID == 0 || q.ID == 65535 || q.Model == "" || q.Initial == 0 || target.Goal >= 1024 || target.Amount == 0 || target.Amount > q.Initial || seen[q.ID] {
			return false, fmt.Errorf("invalid multi-target hunt objective")
		}
		seen[q.ID] = true
		var eligible bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quests q WHERE character_id=?1 AND quest_id=?2 AND status='accepted' AND progress_model=?3 AND progress>0 AND progress<=?4 AND `+questDeathStartEligibility+`)`, characterID, q.ID, q.Model, q.Initial, started, QuestSequencePrefix+"%").Scan(&eligible); err != nil {
			return false, err
		}
		if !eligible {
			continue
		}
		if _, err = tx.Exec(ctx, `INSERT INTO character_quest_hunt_targets(character_id,quest_id,goal,initial,remaining) VALUES(?1,?2,?3,?4,?4) ON CONFLICT DO NOTHING`, characterID, q.ID, target.Goal, target.Amount); err != nil {
			return false, err
		}
		var initial, remaining uint32
		if err = tx.QueryRow(ctx, `SELECT initial,remaining FROM character_quest_hunt_targets WHERE character_id=?1 AND quest_id=?2 AND goal=?3`, characterID, q.ID, target.Goal).Scan(&initial, &remaining); err != nil {
			return false, err
		}
		if initial != target.Amount || remaining > initial {
			return false, fmt.Errorf("multi-target hunt source changed")
		}
		if remaining == 0 {
			continue
		}
		if _, err = tx.Exec(ctx, `UPDATE character_quest_hunt_targets SET remaining=remaining-1 WHERE character_id=?1 AND quest_id=?2 AND goal=?3`, characterID, q.ID, target.Goal); err != nil {
			return false, err
		}
		if _, err = tx.Exec(ctx, `UPDATE character_quests SET progress=progress-1 WHERE character_id=?1 AND quest_id=?2`, characterID, q.ID); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, tx.Commit(ctx)
}

// A later sequence step is created during an already owned run. Its parent
// must still have been accepted before entry. Ordinary quests and abandoned/
// reaccepted parents retain the original no-retrospective-run restriction.
const questDeathStartEligibility = `(q.accepted_at<=?5 OR EXISTS(
 SELECT 1 FROM character_quest_dependencies dep
 JOIN character_quests parent ON parent.character_id=dep.character_id AND parent.quest_id=dep.main_quest
 JOIN character_quest_sequence_steps step ON step.character_id=dep.character_id AND step.main_quest=dep.main_quest AND step.child_quest=dep.child_quest
 WHERE dep.character_id=q.character_id AND dep.child_quest=q.quest_id
 AND step.progress_model=q.progress_model AND parent.status='accepted'
 AND parent.progress_model LIKE ?6 AND parent.accepted_at<=?5))`
