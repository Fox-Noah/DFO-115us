package database

import (
	"context"
	"dfolan/internal/quest"
	"fmt"
)

// CharacterQuestCondition is a pure selector over the locked, current role.
// The transaction owner validates its returned server-owned completed quests.
type CharacterQuestCondition = quest.CharacterQuestCondition

type characterQuestQuerier interface {
	QueryRow(context.Context, string, ...any) localQuestRow
}

func checkCharacterQuestCondition(ctx context.Context, tx characterQuestQuerier, role Character, condition CharacterQuestCondition) error {
	if condition == nil {
		return nil
	}
	quests, err := condition(role)
	if err != nil {
		return err
	}
	for _, quest := range quests {
		if quest == 0 || quest == 65535 {
			return fmt.Errorf("invalid completed quest condition")
		}
		var completed bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quests WHERE character_id=?1 AND quest_id=?2 AND status='completed')`, role.ID, quest).Scan(&completed); err != nil {
			return err
		}
		if !completed {
			return fmt.Errorf("completed quest %d requirement not met", quest)
		}
	}
	return nil
}
