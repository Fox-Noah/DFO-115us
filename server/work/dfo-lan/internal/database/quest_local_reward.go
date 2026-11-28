package database

import (
	"context"
	"dfolan/internal/quest"
	"dfolan/internal/savecontract"
	"encoding/json"
	"fmt"
	"strings"
)

type LocalQuestRewardCommit = quest.LocalQuestRewardCommit

func (s *Store) CommitLocalQuestReward(ctx context.Context, account, id int64, qid uint16, progressModel, rewardModel string, apply func(Character) (json.RawMessage, json.RawMessage, error), dependentIDs ...uint16) (LocalQuestRewardCommit, error) {
	return s.CommitLocalQuestRewardConditioned(ctx, account, id, qid, progressModel, rewardModel, nil, apply, dependentIDs...)
}

func (s *Store) CommitLocalQuestRewardConditioned(ctx context.Context, account, id int64, qid uint16, progressModel, rewardModel string, condition CharacterQuestCondition, apply func(Character) (json.RawMessage, json.RawMessage, error), dependentIDs ...uint16) (LocalQuestRewardCommit, error) {
	if apply == nil {
		return LocalQuestRewardCommit{}, fmt.Errorf("invalid quest reward request")
	}
	return s.commitLocalQuestReward(ctx, account, id, qid, progressModel, rewardModel, false,
		func(c Character, _ json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
			state, receipt, err := apply(c)
			return state, nil, receipt, err
		}, nil, condition, dependentIDs...)
}

// Collection quests spend shared cubes alongside bag stacks and their reward.
// The lock order is character, account materials, quest; every shared-material
// writer already locks its acting character before the account balance.
func (s *Store) CommitQuestRewardWithMaterials(ctx context.Context, account, id int64, qid uint16, progressModel, rewardModel string, apply func(Character, json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error)) (LocalQuestRewardCommit, error) {
	return s.CommitQuestRewardWithMaterialsConditioned(ctx, account, id, qid, progressModel, rewardModel, nil, apply)
}

func (s *Store) CommitQuestRewardWithMaterialsConditioned(ctx context.Context, account, id int64, qid uint16, progressModel, rewardModel string, condition CharacterQuestCondition, apply func(Character, json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error)) (LocalQuestRewardCommit, error) {
	return s.commitLocalQuestReward(ctx, account, id, qid, progressModel, rewardModel, true, apply, nil, condition)
}

// Reward, material consumption, child completion and activation of the next
// source step share one transaction. Independent hidden rewards are rejected.
func (s *Store) CommitLocalQuestSequenceReward(ctx context.Context, account, id int64, qid uint16, progressModel, rewardModel string, p QuestSequencePlan, apply func(Character, json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error)) (LocalQuestRewardCommit, error) {
	return s.CommitLocalQuestSequenceRewardConditioned(ctx, account, id, qid, progressModel, rewardModel, p, nil, apply)
}

func (s *Store) CommitLocalQuestSequenceRewardConditioned(ctx context.Context, account, id int64, qid uint16, progressModel, rewardModel string, p QuestSequencePlan, condition CharacterQuestCondition, apply func(Character, json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error)) (LocalQuestRewardCommit, error) {
	if !validQuestSequencePlan(p) {
		return LocalQuestRewardCommit{}, fmt.Errorf("invalid sequential reward plan")
	}
	return s.commitLocalQuestReward(ctx, account, id, qid, progressModel, rewardModel, true, apply, &p, condition)
}

func (s *Store) commitLocalQuestReward(ctx context.Context, account, id int64, qid uint16, progressModel, rewardModel string, withMaterials bool, apply func(Character, json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error), sequence *QuestSequencePlan, condition CharacterQuestCondition, dependentIDs ...uint16) (LocalQuestRewardCommit, error) {
	var out LocalQuestRewardCommit
	if qid == 0 || qid == 65535 || progressModel == "" || rewardModel == "" || apply == nil {
		return out, fmt.Errorf("invalid quest reward request")
	}
	tx, e := s.beginLocalQuest(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	r := &out.Character
	locked, lockErr := lockCharacter(ctx, tx.txHandle, account, id)
	*r = locked
	e = lockErr
	if e != nil {
		return out, e
	}
	if withMaterials {
		if out.AccountMaterials, e = lockAccountMaterials(ctx, tx, account); e != nil {
			return out, e
		}
	}
	var q QuestState
	e = tx.QueryRow(ctx, `SELECT status,progress,progress_model FROM character_quests WHERE character_id=?1 AND quest_id=?2`, id, qid).Scan(&q.Status, &q.Progress, &q.ProgressModel)
	if e != nil {
		return out, e
	}
	if sequence != nil && qid == sequence.Parent && strings.HasPrefix(q.ProgressModel, QuestSequencePrefix) {
		if q.Status == "accepted" {
			remaining, err := activateQuestSequence(ctx, tx, id, *sequence)
			if err != nil {
				return out, err
			}
			q.Progress = remaining
		}
		q.ProgressModel = progressModel
	}
	if strings.HasPrefix(progressModel, QuestQuestionPrefix) && strings.HasPrefix(q.ProgressModel, QuestQuestionPrefix) {
		if q.Status == "accepted" {
			if _, e = tx.Exec(ctx, `UPDATE character_quests SET progress_model=?3 WHERE character_id=?1 AND quest_id=?2`, id, qid, progressModel); e != nil {
				return out, e
			}
		}
		q.ProgressModel = progressModel
	}
	if q.ProgressModel != progressModel || q.Progress != 0 {
		return out, fmt.Errorf("quest objective not ready under current source")
	}
	if strings.HasPrefix(progressModel, QuestQuestionPrefix) {
		var selected bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quest_answers WHERE character_id=?1 AND quest_id=?2 AND progress_model LIKE ?3)`, id, qid, QuestQuestionPrefix+"%").Scan(&selected); e != nil {
			return out, e
		}
		if !selected {
			return out, fmt.Errorf("question requires a persisted source choice")
		}
	}
	if q.Status == "completed" {
		e = tx.QueryRow(ctx, `SELECT receipt FROM character_quest_rewards WHERE character_id=?1 AND quest_id=?2`, id, qid).Scan(&out.Receipt)
		if e != nil {
			return out, e
		}
		return out, tx.Commit(ctx)
	}
	if q.Status != "accepted" {
		return out, fmt.Errorf("quest is not accepted")
	}
	if e = checkAccountQuestCompletion(ctx, tx, account, qid); e != nil {
		return out, e
	}
	if sequence != nil {
		if e = requireSequenceChild(ctx, tx, id, qid, *sequence); e != nil {
			return out, e
		}
	}
	for _, child := range dependentIDs {
		var ready bool
		childStatus := "accepted"
		if strings.HasPrefix(progressModel, QuestSequencePrefix) {
			childStatus = "completed"
		}
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quest_dependencies d
 JOIN character_quests q ON q.character_id=d.character_id AND q.quest_id=d.child_quest
 WHERE d.character_id=?1 AND d.main_quest=?2 AND d.child_quest=?3 AND q.status=?4 AND q.progress=0)`, id, qid, child, childStatus).Scan(&ready)
		if e != nil {
			return out, e
		}
		if !ready {
			return out, fmt.Errorf("dependent quest is not ready")
		}
	}
	if e = checkCharacterQuestCondition(ctx, tx, *r, condition); e != nil {
		return out, e
	}
	state, materials, receipt, e := apply(*r, out.AccountMaterials)
	if e != nil {
		return out, e
	}
	if !json.Valid(state) || !json.Valid(receipt) || withMaterials && !json.Valid(materials) {
		return out, fmt.Errorf("invalid quest reward JSON")
	}
	if _, e = tx.Exec(ctx, `INSERT INTO character_quest_rewards(character_id,quest_id,model,receipt,source_version) VALUES(?1,?2,?3,?4,'`+savecontract.Identity()+`')`, id, qid, rewardModel, receipt); e != nil {
		return out, e
	}
	if e = s.commitAdventureExperience(ctx, tx.txHandle, *r, state); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE characters SET state=?2 WHERE id=?1`, id, state); e != nil {
		return out, e
	}
	if withMaterials {
		if _, e = tx.Exec(ctx, `UPDATE account_material_storage SET counts=?2,updated_at=(CAST((julianday('now') - 2440587.5) * 86400000000 AS INTEGER)) WHERE account_id=?1`, account, materials); e != nil {
			return out, e
		}
		out.AccountMaterials = materials
	}
	if _, e = tx.Exec(ctx, `UPDATE character_quests SET status='completed',completed_at=(CAST((julianday('now') - 2440587.5) * 86400000000 AS INTEGER)) WHERE character_id=?1 AND quest_id=?2`, id, qid); e != nil {
		return out, e
	}
	for _, child := range dependentIDs {
		if _, e = tx.Exec(ctx, `UPDATE character_quests SET status='completed',completed_at=(CAST((julianday('now') - 2440587.5) * 86400000000 AS INTEGER)) WHERE character_id=?1 AND quest_id=?2`, id, child); e != nil {
			return out, e
		}
	}
	if sequence != nil && qid != sequence.Parent {
		if _, e = activateQuestSequence(ctx, tx, id, *sequence); e != nil {
			return out, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	r.State = state
	out.Receipt = receipt
	out.Applied = true
	return out, nil
}
