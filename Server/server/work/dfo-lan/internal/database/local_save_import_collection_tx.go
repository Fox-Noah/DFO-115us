package database

import (
	"context"
	"dfolan/internal/database/sqlcgen"
	"fmt"
)

type AdventureCollectionObjective struct {
	Quest uint16
	Item  uint32
}

func (t *Tx) AdventureCollectionQuestOpen(ctx context.Context, quest uint16, state uint32) (bool, error) {
	if state == 2 {
		return true, nil
	}
	if state > 2 {
		return false, fmt.Errorf("unsupported adventure collection quest state %d", state)
	}
	row, err := t.queries.Quest(ctx, sqlcgen.QuestParams{CharacterID: t.characterID, QuestID: int32(quest)})
	if isNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return row.Status == "completed" || state == 0 && row.Status == "accepted", nil
}

func (t *Tx) CompleteAdventureCollectionObjectives(ctx context.Context, registered map[uint32]bool, objectives []AdventureCollectionObjective, model string) error {
	rows, err := t.queries.Quests(ctx, t.characterID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Status != "accepted" || row.ProgressModel != model {
			continue
		}
		for _, objective := range objectives {
			if uint16(row.QuestID) != objective.Quest || !registered[objective.Item] {
				continue
			}
			_, err = t.queries.CompleteQuestObjective(ctx, sqlcgen.CompleteQuestObjectiveParams{AccountID: t.accountID, CharacterID: t.characterID, QuestID: row.QuestID, ConfigVersion: row.ConfigVersion, ProgressModel: model})
			if err != nil {
				return err
			}
		}
	}
	return nil
}
