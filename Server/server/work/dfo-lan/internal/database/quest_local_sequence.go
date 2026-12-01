package database

import (
	"context"
	"dfolan/internal/quest"
	"dfolan/internal/savecontract"
	"errors"
	"fmt"

	"strings"
)

const QuestSequencePrefix = "sequential-quest-clear-v1:"
const QuestSeekMeetProgressModel = "seek-items-and-meet-npc-remaining-v1"

// Only the known flat pending1 -> two native 9-bit slots conversion is
// compatible. Child identity, ordering and progress semantics remain exact;
// reward source fingerprints are metadata, never completion eligibility.
func compatibleSeekMeetSequenceStep(stored, step QuestSequenceStep) bool {
	return stored.ID == step.ID && stored.Model == step.Model &&
		stored.Model == QuestSeekMeetProgressModel && stored.Initial == 1 && step.Initial == 1|(1<<9)
}

type QuestSequenceStep = quest.QuestSequenceStep

type QuestSequencePlan = quest.QuestSequencePlan

func validQuestSequencePlan(p QuestSequencePlan) bool {
	if p.Parent == 0 || p.Parent == 65535 || !strings.HasPrefix(p.Model, QuestSequencePrefix) || len(p.Steps) == 0 || len(p.Steps) > 1024 {
		return false
	}
	seen := map[uint16]bool{p.Parent: true}
	for _, s := range p.Steps {
		if s.ID == 0 || s.ID == 65535 || seen[s.ID] || s.Model == "" || s.RewardModel == "" || strings.HasPrefix(s.Model, QuestSequencePrefix) {
			return false
		}
		seen[s.ID] = true
	}
	return true
}

func (s *Store) AcceptSequentialQuest(ctx context.Context, account, id int64, min, max uint32, groups [][]uint32, plan QuestSequencePlan) (QuestState, error) {
	return s.AcceptSequentialQuestConditioned(ctx, account, id, min, max, groups, plan, nil)
}

func (s *Store) AcceptSequentialQuestConditioned(ctx context.Context, account, id int64, min, max uint32, groups [][]uint32, plan QuestSequencePlan, conditions *QuestAcceptanceConditions) (QuestState, error) {
	if !validQuestSequencePlan(plan) {
		return QuestState{}, fmt.Errorf("invalid sequential quest plan")
	}
	return s.acceptLocalQuestGroups(ctx, account, id, plan.Parent, min, max, groups, uint32(len(plan.Steps)), plan.Model, nil, &plan, conditions)
}

// The parent row owns the ordered plan. Future children are plan records, not
// accepted quests. Completed children retain their receipts across abandonment.
func initQuestSequence(ctx context.Context, tx *localQuestTx, id int64, p QuestSequencePlan) (uint32, error) {
	for i, step := range p.Steps {
		if _, err := tx.Exec(ctx, `INSERT INTO character_quest_sequence_steps(character_id,main_quest,ordinal,child_quest,initial,progress_model,reward_model) VALUES(?1,?2,?3,?4,?5,?6,?7) ON CONFLICT DO NOTHING`, id, p.Parent, i, step.ID, step.Initial, step.Model, step.RewardModel); err != nil {
			return 0, err
		}
	}
	return activateQuestSequence(ctx, tx, id, p)
}

// Character lock is held by acceptance or reward settlement. Every step and
// prior receipt is checked before selecting the first unfinished source child.
func activateQuestSequence(ctx context.Context, tx *localQuestTx, id int64, p QuestSequencePlan) (uint32, error) {
	if !validQuestSequencePlan(p) {
		return 0, fmt.Errorf("invalid sequential quest plan")
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM character_quest_sequence_steps WHERE character_id=?1 AND main_quest=?2`, id, p.Parent).Scan(&count); err != nil || count != len(p.Steps) {
		return 0, fmt.Errorf("sequential plan requires migration: %w", err)
	}
	for i, step := range p.Steps {
		var stored QuestSequenceStep
		if err := tx.QueryRow(ctx, `SELECT child_quest,initial,progress_model,reward_model FROM character_quest_sequence_steps WHERE character_id=?1 AND main_quest=?2 AND ordinal=?3`, id, p.Parent, i).Scan(&stored.ID, &stored.Initial, &stored.Model, &stored.RewardModel); err != nil {
			return 0, fmt.Errorf("sequential source step %d requires migration: %w", i, err)
		}
		if stored.ID != step.ID || stored.Model != step.Model || stored.Initial != step.Initial && !compatibleSeekMeetSequenceStep(stored, step) {
			return 0, fmt.Errorf("sequential source step %d structure or progress semantics require migration", i)
		}
		if stored.Initial != step.Initial || stored.RewardModel != step.RewardModel {
			tag, err := tx.Exec(ctx, `UPDATE character_quest_sequence_steps SET initial=?4,reward_model=?5 WHERE character_id=?1 AND main_quest=?2 AND ordinal=?3 AND child_quest=?6 AND progress_model=?7`, id, p.Parent, i, step.Initial, step.RewardModel, step.ID, step.Model)
			if err != nil || tag.RowsAffected() != 1 {
				return 0, fmt.Errorf("sequential source step %d metadata refresh failed: %w", i, err)
			}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE character_quests SET progress_model=?3 WHERE character_id=?1 AND quest_id=?2 AND status='accepted' AND progress_model LIKE ?4`, id, p.Parent, p.Model, QuestSequencePrefix+"%"); err != nil {
		return 0, err
	}
	first := -1
	for i, step := range p.Steps {
		var status, model string
		var progress uint32
		err := tx.QueryRow(ctx, `SELECT status,progress,progress_model FROM character_quests WHERE character_id=?1 AND quest_id=?2`, id, step.ID).Scan(&status, &progress, &model)
		if errors.Is(err, ErrNotFound) {
			if first < 0 {
				first = i
			}
			continue
		}
		if err != nil || model != step.Model || progress > step.Initial {
			return 0, fmt.Errorf("sequential child %d requires migration: %w", step.ID, err)
		}
		if status == "completed" {
			if first >= 0 || progress != 0 {
				return 0, fmt.Errorf("sequential child completed out of order")
			}
			var rewardModel string
			if err := tx.QueryRow(ctx, `SELECT model FROM character_quest_rewards WHERE character_id=?1 AND quest_id=?2`, id, step.ID).Scan(&rewardModel); err != nil {
				return 0, fmt.Errorf("sequential child receipt requires migration: %w", err)
			}
		} else if status == "accepted" && first < 0 {
			first = i
		} else {
			return 0, fmt.Errorf("more than one sequential child active")
		}
	}
	limit := first + 1
	if first < 0 {
		limit = len(p.Steps)
	}
	for _, step := range p.Steps[:limit] {
		if _, err := tx.Exec(ctx, `INSERT INTO character_quests(character_id,quest_id,status,progress,progress_model,config_version) VALUES(?1,?2,'accepted',?3,?4,'`+savecontract.Identity()+`') ON CONFLICT DO NOTHING`, id, step.ID, step.Initial, step.Model); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO character_quest_dependencies(character_id,main_quest,child_quest) VALUES(?1,?2,?3) ON CONFLICT DO NOTHING`, id, p.Parent, step.ID); err != nil {
			return 0, err
		}
		var owner uint16
		if err := tx.QueryRow(ctx, `SELECT main_quest FROM character_quest_dependencies WHERE character_id=?1 AND child_quest=?2`, id, step.ID).Scan(&owner); err != nil || owner != p.Parent {
			return 0, fmt.Errorf("sequential child has another owner: %w", err)
		}
	}
	remaining := uint32(0)
	if first >= 0 {
		remaining = uint32(len(p.Steps) - first)
	}
	_, err := tx.Exec(ctx, `UPDATE character_quests SET progress=?4 WHERE character_id=?1 AND quest_id=?2 AND status='accepted' AND progress_model=?3`, id, p.Parent, p.Model, remaining)
	return remaining, err
}

func requireSequenceChild(ctx context.Context, tx *localQuestTx, id int64, child uint16, p QuestSequencePlan) error {
	var status, model string
	if err := tx.QueryRow(ctx, `SELECT status,progress_model FROM character_quests WHERE character_id=?1 AND quest_id=?2`, id, p.Parent).Scan(&status, &model); err != nil || status != "accepted" || !strings.HasPrefix(model, QuestSequencePrefix) {
		return fmt.Errorf("sequential parent is not accepted under current source: %w", err)
	}
	remaining, err := activateQuestSequence(ctx, tx, id, p)
	if err != nil {
		return err
	}
	if child == p.Parent {
		if remaining != 0 {
			return fmt.Errorf("sequential main quest has unfinished steps")
		}
		return nil
	}
	if remaining == 0 || p.Steps[len(p.Steps)-int(remaining)].ID != child {
		return fmt.Errorf("sequential child is not the first unfinished step")
	}
	return nil
}

// RefreshQuestSequence validates the current ID/order plan under the character
// transaction before updating metadata. Completed parents are never reopened.
func (s *Store) RefreshQuestSequence(ctx context.Context, account, id int64, plan QuestSequencePlan) error {
	if !validQuestSequencePlan(plan) {
		return fmt.Errorf("invalid sequential quest plan")
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = lockCharacter(ctx, tx.txHandle, account, id); err != nil {
		return err
	}
	var status, model string
	if err = tx.QueryRow(ctx, `SELECT status,progress_model FROM character_quests WHERE character_id=?1 AND quest_id=?2`, id, plan.Parent).Scan(&status, &model); err != nil {
		return err
	}
	if status != "accepted" || !strings.HasPrefix(model, QuestSequencePrefix) {
		return fmt.Errorf("sequential parent is not accepted")
	}
	if _, err = activateQuestSequence(ctx, tx, id, plan); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
