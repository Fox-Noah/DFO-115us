package database

import (
	"context"
	"dfolan/internal/savecontract"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func (s *Store) AcceptLocalQuestGroups(ctx context.Context, account, characterID int64, qid uint16, minLevel, maxLevel uint32, groups [][]uint32, initial uint32, model string) (QuestState, error) {
	return s.acceptLocalQuestGroups(ctx, account, characterID, qid, minLevel, maxLevel, groups, initial, model, nil, nil, nil)
}

func (s *Store) acceptLocalQuestGroups(ctx context.Context, account, characterID int64, qid uint16, minLevel, maxLevel uint32, groups [][]uint32, initial uint32, model string, children []QuestAcceptance, sequence *QuestSequencePlan, conditions *QuestAcceptanceConditions) (QuestState, error) {
	out := QuestState{ID: qid, Status: "accepted", ConfigVersion: savecontract.Identity(), Progress: initial, ProgressModel: model}
	if qid == 0 || qid == 65535 || model == "" || model == "legacy-zero" {
		return out, errors.New("invalid quest")
	}
	tx, e := s.beginLocalQuest(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	var raw []byte
	role := Character{ID: characterID, AccountID: account}
	if e = tx.QueryRow(ctx, `SELECT state,profession FROM characters WHERE id=?2 AND account_id=?1 AND deleted_at IS NULL`, account, characterID).Scan(&raw, &role.Profession); e != nil {
		return out, e
	}
	role.State = raw
	if e = checkAccountQuestCompletion(ctx, tx, account, qid); e != nil {
		return out, e
	}
	if e = checkQuestAcceptance(ctx, tx, role, conditions); e != nil {
		return out, e
	}
	var state struct {
		Level uint32 `json:"level"`
	}
	if e = json.Unmarshal(raw, &state); e != nil {
		return out, e
	}
	if state.Level < minLevel || state.Level > maxLevel {
		return out, errors.New("quest level condition not met")
	}
	e = tx.QueryRow(ctx, `SELECT status,progress,progress_model FROM character_quests WHERE character_id=?1 AND quest_id=?2`, characterID, qid).Scan(&out.Status, &out.Progress, &out.ProgressModel)
	if e == nil {
		if out.Status != "accepted" || out.ProgressModel != model && (sequence == nil || !strings.HasPrefix(out.ProgressModel, QuestSequencePrefix)) && !(strings.HasPrefix(out.ProgressModel, QuestQuestionPrefix) && strings.HasPrefix(model, QuestQuestionPrefix)) {
			return out, errors.New("quest is completed or requires configuration migration")
		}
		if strings.HasPrefix(out.ProgressModel, QuestQuestionPrefix) && strings.HasPrefix(model, QuestQuestionPrefix) && out.ProgressModel != model {
			if _, e = tx.Exec(ctx, `UPDATE character_quests SET progress_model=?3 WHERE character_id=?1 AND quest_id=?2`, characterID, qid, model); e != nil {
				return out, e
			}
			out.ProgressModel = model
		}
		if e = insertDependentQuests(ctx, tx, characterID, qid, children); e != nil {
			return out, e
		}
		if sequence != nil {
			if out.Progress, e = initQuestSequence(ctx, tx, characterID, *sequence); e != nil {
				return out, e
			}
		}
		if sequence != nil {
			out.ProgressModel = model
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, ErrNotFound) {
		return out, e
	}
	if len(groups) > 0 {
		matched := false
		for _, group := range groups {
			if len(group) == 0 {
				return out, errors.New("empty prerequisite group")
			}
			complete := true
			for _, pre := range group {
				var done bool
				if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quests WHERE character_id=?1 AND quest_id=?2 AND status='completed')`, characterID, pre).Scan(&done); e != nil {
					return out, e
				}
				if !done {
					complete = false
					break
				}
			}
			if complete {
				matched = true
				break
			}
		}
		if !matched {
			return out, fmt.Errorf("quest prerequisite alternatives incomplete")
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO character_quests(character_id,quest_id,status,progress,progress_model,config_version) VALUES(?1,?2,'accepted',?3,?4,'`+savecontract.Identity()+`')`, characterID, qid, initial, model)
	if e != nil {
		return out, e
	}
	if e = insertDependentQuests(ctx, tx, characterID, qid, children); e != nil {
		return out, e
	}
	if sequence != nil {
		if out.Progress, e = initQuestSequence(ctx, tx, characterID, *sequence); e != nil {
			return out, e
		}
	}
	return out, tx.Commit(ctx)
}

// AbandonLocalQuest removes the accepted main and its owned active children atomically.
func (s *Store) AbandonLocalQuest(ctx context.Context, account, characterID int64, qid uint16) error {
	return s.abandonQuestBundle(ctx, account, characterID, qid)
}
