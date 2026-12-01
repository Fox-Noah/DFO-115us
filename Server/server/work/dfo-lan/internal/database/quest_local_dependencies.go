package database

import (
	"context"
	"dfolan/internal/quest"
	"dfolan/internal/savecontract"
	"fmt"
)

type QuestAcceptance = quest.QuestAcceptance

func (s *Store) AcceptQuestBundle(ctx context.Context, account, characterID int64, qid uint16, min, max uint32, groups [][]uint32, initial uint32, model string, children []QuestAcceptance) (QuestState, error) {
	return s.AcceptQuestBundleConditioned(ctx, account, characterID, qid, min, max, groups, initial, model, children, nil)
}

func (s *Store) AcceptQuestBundleConditioned(ctx context.Context, account, characterID int64, qid uint16, min, max uint32, groups [][]uint32, initial uint32, model string, children []QuestAcceptance, conditions *QuestAcceptanceConditions) (QuestState, error) {
	seen := map[uint16]bool{qid: true}
	for _, child := range children {
		if child.ID == 0 || child.ID == 65535 || seen[child.ID] || child.Model == "" || child.Model == "legacy-zero" {
			return QuestState{}, fmt.Errorf("invalid dependent quest bundle")
		}
		seen[child.ID] = true
	}
	return s.acceptLocalQuestGroups(ctx, account, characterID, qid, min, max, groups, initial, model, children, nil, conditions)
}

func insertDependentQuests(ctx context.Context, tx *localQuestTx, characterID int64, parent uint16, children []QuestAcceptance) error {
	for _, child := range children {
		_, err := tx.Exec(ctx, `INSERT INTO character_quests(character_id,quest_id,status,progress,progress_model,config_version)
 VALUES(?1,?2,'accepted',?3,?4,'`+savecontract.Identity()+`') ON CONFLICT DO NOTHING`, characterID, child.ID, child.Initial, child.Model)
		if err != nil {
			return err
		}
		var status, model string
		var progress uint32
		if err = tx.QueryRow(ctx, `SELECT status,progress,progress_model FROM character_quests WHERE character_id=?1 AND quest_id=?2`, characterID, child.ID).Scan(&status, &progress, &model); err != nil {
			return err
		}
		if status != "accepted" || model != child.Model || progress > child.Initial {
			return fmt.Errorf("dependent quest %d requires migration", child.ID)
		}
		_, err = tx.Exec(ctx, `INSERT INTO character_quest_dependencies(character_id,main_quest,child_quest)
 VALUES(?1,?2,?3) ON CONFLICT DO NOTHING`, characterID, parent, child.ID)
		if err != nil {
			return err
		}
		var owner uint16
		if err = tx.QueryRow(ctx, `SELECT main_quest FROM character_quest_dependencies WHERE character_id=?1 AND child_quest=?2`, characterID, child.ID).Scan(&owner); err != nil {
			return err
		}
		if owner != parent {
			return fmt.Errorf("dependent quest has another owner")
		}
	}
	return nil
}

func (s *Store) OwnedDependentQuest(ctx context.Context, account, characterID int64, child, parent uint16) (QuestState, error) {
	q := QuestState{ID: child}
	err := s.localQuestQueryRow(ctx, `SELECT q.status,q.progress,q.progress_model,q.config_version FROM character_quests q
 JOIN character_quest_dependencies d ON d.character_id=q.character_id AND d.child_quest=q.quest_id
 JOIN character_quests p ON p.character_id=d.character_id AND p.quest_id=d.main_quest
 JOIN characters c ON c.id=q.character_id
 WHERE c.account_id=?1 AND c.id=?2 AND c.deleted_at IS NULL AND q.quest_id=?3 AND d.main_quest=?4
 AND p.status='accepted' AND q.status='accepted'`, account, characterID, child, parent).Scan(&q.Status, &q.Progress, &q.ProgressModel, &q.ConfigVersion)
	return q, err
}

// Recompute the main objective from durable, server-owned children. A missing
// child is an error, never implicit success. The character lock serializes this
// with accept, abandon, deaths and reward settlement.
func (s *Store) RefreshDependentQuest(ctx context.Context, account, characterID int64, parent uint16, model string, children []QuestAcceptance) error {
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var owned int64
	if err = tx.QueryRow(ctx, `SELECT id FROM characters WHERE account_id=?1 AND id=?2 AND deleted_at IS NULL`, account, characterID).Scan(&owned); err != nil {
		return err
	}
	var remaining uint32
	for _, child := range children {
		var status, storedModel string
		var progress uint32
		err = tx.QueryRow(ctx, `SELECT q.status,q.progress,q.progress_model FROM character_quests q
 JOIN character_quest_dependencies d ON d.character_id=q.character_id AND d.child_quest=q.quest_id
 WHERE q.character_id=?1 AND q.quest_id=?2 AND d.main_quest=?3`, characterID, child.ID, parent).Scan(&status, &progress, &storedModel)
		if err != nil {
			return err
		}
		if status != "accepted" || storedModel != child.Model || progress > child.Initial {
			return fmt.Errorf("invalid dependent quest state")
		}
		if progress > 0 {
			remaining++
		}
	}
	_, err = tx.Exec(ctx, `UPDATE character_quests SET progress=?4 WHERE character_id=?1 AND quest_id=?2 AND status='accepted' AND progress_model=?3`, characterID, parent, model, remaining)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) abandonQuestBundle(ctx context.Context, account, characterID int64, qid uint16) error {
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var owned int64
	if err = tx.QueryRow(ctx, `SELECT id FROM characters WHERE account_id=?1 AND id=?2 AND deleted_at IS NULL`, account, characterID).Scan(&owned); err != nil {
		return err
	}
	var child bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quest_dependencies WHERE character_id=?1 AND child_quest=?2)`, characterID, qid).Scan(&child); err != nil {
		return err
	}
	if child {
		return fmt.Errorf("abandon the owning main quest")
	}
	var status string
	if err = tx.QueryRow(ctx, `SELECT status FROM character_quests WHERE character_id=?1 AND quest_id=?2`, characterID, qid).Scan(&status); err != nil {
		return err
	}
	if status != "accepted" {
		return fmt.Errorf("quest is not active for this character")
	}
	_, err = tx.Exec(ctx, `DELETE FROM character_quests WHERE character_id=?1 AND status='accepted'
 AND (quest_id=?2 OR quest_id IN(SELECT child_quest FROM character_quest_dependencies WHERE character_id=?1 AND main_quest=?2))`, characterID, qid)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
