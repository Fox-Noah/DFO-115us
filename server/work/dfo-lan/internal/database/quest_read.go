package database

import (
	"context"
	"dfolan/internal/database/sqlcgen"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

const (
	petGuideQuestID  uint16 = 9150
	retiredPetGuide  uint16 = 9151
	supplyGuideQuest uint16 = 24001
	rerollGuideQuest uint16 = 24002
)

// The local quest transaction serializes writers across characters. Existing
// completion rows count even when their character has been archived.
func checkAccountQuestCompletion(ctx context.Context, tx *localQuestTx, account int64, id uint16) error {
	switch id {
	case petGuideQuestID, supplyGuideQuest, rerollGuideQuest:
		var completed bool
		if err := tx.QueryRow(ctx, accountQuestCompletedSQL, account, id).Scan(&completed); err != nil {
			return err
		}
		if completed {
			return fmt.Errorf("account has completed town guide quest %d", id)
		}
		return nil
	default:
		return checkAdventureGuideAccount(ctx, tx, account, id)
	}
}

func (s *Store) Quests(ctx context.Context, account, id int64) ([]QuestState, error) {
	owned, e := s.queries.CharacterOwned(ctx, sqlcgen.CharacterOwnedParams{AccountID: account, CharacterID: id})
	if e != nil {
		return nil, e
	}
	if !owned {
		return nil, errors.New("character is not owned")
	}
	rows, e := s.queries.Quests(ctx, id)
	if e != nil {
		return nil, e
	}
	// Project just the three town guides into every role's quest snapshot.
	// The stored character rows and reward receipts remain owned by the
	// character that completed the quest.
	accountRows, e := s.localQuestQuery(ctx, `SELECT DISTINCT q.quest_id
		FROM character_quests q JOIN characters c ON c.id=q.character_id
		WHERE c.account_id=?1 AND q.status='completed' AND q.quest_id IN (?2,?3,?4)`,
		account, petGuideQuestID, supplyGuideQuest, rerollGuideQuest)
	if e != nil {
		return nil, e
	}
	defer accountRows.Close()
	completed := make(map[uint16]bool)
	for accountRows.Next() {
		var questID uint16
		if e = accountRows.Scan(&questID); e != nil {
			return nil, e
		}
		completed[questID] = true
	}
	if e = accountRows.Err(); e != nil {
		return nil, e
	}

	out := []QuestState{}
	for _, row := range rows {
		questID := uint16(row.QuestID)
		if questID == retiredPetGuide && row.Status == "accepted" {
			continue
		}
		state := QuestState{ID: questID, Status: row.Status, Progress: uint32(row.Progress), ConfigVersion: row.ConfigVersion, ProgressModel: row.ProgressModel}
		if completed[questID] {
			state.Status, state.Progress = "completed", 0
			delete(completed, questID)
		}
		out = append(out, state)
	}
	if len(completed) > 0 {
		for questID := range completed {
			out = append(out, QuestState{ID: questID, Status: "completed"})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	}
	return out, nil
}

// CompletedQuestIDs 批量读取本账号各角色的指定已完成任务，不将账号内其他角色的进度串给当前角色。
func (s *Store) CompletedQuestIDs(ctx context.Context, account int64, version string, ids []uint16) (map[int64][]uint16, error) {
	out := make(map[int64][]uint16)
	if len(ids) == 0 {
		return out, nil
	}
	questIDs := make([]int32, len(ids))
	for i, id := range ids {
		questIDs[i] = int32(id)
	}
	rows, err := s.queries.CompletedQuestIDs(ctx, sqlcgen.CompletedQuestIDsParams{AccountID: account, ConfigVersion: version, QuestIds: questIDs})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.CharacterID] = append(out[row.CharacterID], uint16(row.QuestID))
	}
	return out, nil
}

// HasCompletedQuest reports whether a character owns a completed record for
// one quest id — used by domains whose eligibility marker is a quest tail
// (the enchanter job-change chain ends at quest 11009).
func (s *Store) HasCompletedQuest(ctx context.Context, id int64, quest int64) (bool, error) {
	return s.queries.HasCompletedQuest(ctx, sqlcgen.HasCompletedQuestParams{CharacterID: id, QuestID: quest})
}

// Repair only the accepted, zero-valued records produced by the initial
// incomplete codec. A persisted before/after audit and compare-and-swap keep
// this operation idempotent and prevent overwriting newer objective progress.
func (s *Store) RepairLegacyQuest(ctx context.Context, account, id int64, before QuestState, initial uint32, model string) error {
	if before.Status != "accepted" || before.Progress != 0 || before.ProgressModel != "legacy-zero" || initial == 0 || model == "legacy-zero" || model == "" {
		return errors.New("not an eligible legacy quest")
	}
	tx, e := s.engine.begin(ctx)
	if e != nil {
		return e
	}
	defer tx.rollback(ctx)
	after := before
	after.Progress = initial
	after.ProgressModel = model
	oldJSON, _ := json.Marshal(before)
	newJSON, _ := json.Marshal(after)
	queries := tx.queries()
	changed, e := queries.RepairLegacyQuest(ctx, sqlcgen.RepairLegacyQuestParams{AccountID: account, CharacterID: id, QuestID: int32(before.ID), Progress: int64(initial), ProgressModel: model, ConfigVersion: before.ConfigVersion})
	if e != nil {
		return e
	}
	if changed != 1 {
		return fmt.Errorf("legacy quest changed; repair refused")
	}
	e = queries.RecordLegacyQuestRepair(ctx, sqlcgen.RecordLegacyQuestRepairParams{CharacterID: id, QuestID: int32(before.ID), BeforeState: oldJSON, AfterState: newJSON})
	if e != nil {
		return e
	}
	return tx.commit(ctx)
}
