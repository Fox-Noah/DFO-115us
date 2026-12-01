package database

import (
	"context"
	"dfolan/internal/database/sqlcgen"
	"dfolan/internal/quest"
	"encoding/json"
	"fmt"
)

// 登录时读取账号完整登记集合；旧账号缺省为空，不创建或改写任何进度。
func (s *Store) AdventureCollectionEquipment(ctx context.Context, account, character int64) (map[uint32]bool, error) {
	raw, err := s.queries.AdventureCollectionEquipment(ctx, sqlcgen.AdventureCollectionEquipmentParams{AccountID: account, CharacterID: character})
	if err != nil {
		return nil, storageError(err)
	}
	var equipment map[uint32]bool
	err = json.Unmarshal(raw, &equipment)
	return equipment, err
}

// 从账号收藏真源恢复任务进度，扣物提交后即使掉线也不要求重新登记。
func (s *Store) AdventureEquipmentRegistered(ctx context.Context, account, character int64, template uint32) (bool, error) {
	registered, err := s.queries.AdventureEquipmentRegistered(ctx, sqlcgen.AdventureEquipmentRegisteredParams{AccountID: account, CharacterID: character, Template: int64(template)})
	return registered, storageError(err)
}

const accountQuestCompletedSQL = `SELECT EXISTS (
		SELECT 1 FROM characters c JOIN character_quests q ON q.character_id=c.id
		WHERE c.account_id=?1 AND q.quest_id=?2 AND q.status='completed'
	)`

func (s *Store) AccountQuestCompleted(ctx context.Context, account int64, questID uint16) (bool, error) {
	var completed bool
	err := s.localQuestQueryRow(ctx, accountQuestCompletedSQL, account, questID).Scan(&completed)
	return completed, err
}

func checkAdventureGuideAccount(ctx context.Context, tx *localQuestTx, account int64, questID uint16) error {
	if !quest.IsAdventureGuideQuest(questID) {
		return nil
	}
	var completed bool
	if err := tx.QueryRow(ctx, accountQuestCompletedSQL, account, quest.AdventureGuideFinal).Scan(&completed); err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("account has completed the adventure collection guide")
	}
	return nil
}
