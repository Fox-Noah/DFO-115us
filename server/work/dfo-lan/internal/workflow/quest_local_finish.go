package workflow

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/quest"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

func (s *QuestService) localRewards(current character.Character) quest.FinishRewards {
	return quest.FinishRewards{Items: questItemRewards, Experience: func(d catalog.QuestDefinition, level byte) (uint32, error) {
		base, err := character.GrowthQuestExperience(s.Quest.Progression.Catalog, d, level)
		if err != nil {
			return 0, err
		}
		if s.Quest.NormalPacing != nil && !d.FollowsCharacterLevel() && !character.CreatedAsOdyssey(current) {
			return s.Quest.NormalPacing.ExperienceGain(d.ID, base)
		}
		return base, nil
	}, Gold: func(d catalog.QuestDefinition, level byte) (uint32, error) {
		return character.GrowthQuestGold(s.Quest.Progression.Catalog, d, level)
	}}
}
func (s *QuestService) finishLocal(ctx context.Context, role database.Character, r protocol.QuestSubmitRequest, sequence *quest.QuestSequencePlan) (quest.FinishResult, error) {
	var out quest.FinishResult
	plan, err := s.Quest.PlanFinish(r)
	if err != nil {
		return out, err
	}
	parent := quest.MainQuest(plan.Definition)
	if parent != 0 && (sequence == nil || uint32(sequence.Parent) != parent) {
		return out, fmt.Errorf("dependent objective settles with its main quest")
	}
	if err = s.Quest.RefreshFinishObjectives(ctx, role, r.ID); err != nil {
		return out, err
	}
	if sequence == nil && quest.IsSequence(plan.Model) {
		p, e := s.Quest.SequencePlan(plan.Definition)
		if e != nil {
			return out, e
		}
		sequence = &p
	}
	var guideAlreadyRegistered bool
	if r.ID == quest.AdventureGuideIntro && s.Quest.Collection != nil {
		if template, ok := s.Quest.Collection.RegisteredID(quest.AdventureGuideShoe); ok {
			guideAlreadyRegistered, err = s.Store.AdventureEquipmentRegistered(ctx, role.AccountID, role.ID, template)
			if err != nil {
				return out, err
			}
		}
	}
	growth, _ := s.Store.HasActivePremium(ctx, role.AccountID, database.PremiumGrowth, time.Now())
	apply := func(current database.Character, materials json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
		rewards := s.localRewards(current)
		if guideAlreadyRegistered {
			rewards.Items = func(cells []pvf.Token, profession, advancement byte) ([]quest.RewardItem, error) {
				items, err := questItemRewards(cells, profession, advancement)
				return slices.DeleteFunc(items, func(item quest.RewardItem) bool { return item.Template == quest.AdventureGuideShoe }), err
			}
		}
		return s.Quest.PrepareLocalFinish(current, plan, materials, func() bool { return growth }, rewards)
	}
	condition := s.Quest.FinishCondition(plan)
	var commit quest.LocalQuestRewardCommit
	if sequence != nil {
		rewardModel := s.Quest.Progression.Rules.Model
		for _, step := range sequence.Steps {
			if step.ID == r.ID {
				rewardModel = step.RewardModel
			}
		}
		commit, err = s.Store.CommitLocalQuestSequenceRewardConditioned(ctx, role.AccountID, role.ID, r.ID, plan.Model, rewardModel, *sequence, condition, apply)
	} else if _, material := s.Quest.LocalMaterialNeeds(plan); material {
		commit, err = s.Store.CommitQuestRewardWithMaterialsConditioned(ctx, role.AccountID, role.ID, r.ID, plan.Model, s.Quest.Progression.Rules.Model, condition, apply)
	} else {
		children, _ := quest.DependentQuests(plan.Definition)
		commit, err = s.Store.CommitLocalQuestRewardConditioned(ctx, role.AccountID, role.ID, r.ID, plan.Model, s.Quest.Progression.Rules.Model, condition, func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			raw, _, receipt, err := apply(current, nil)
			return raw, receipt, err
		}, children...)
	}
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(commit.Receipt, &out.Receipt); err != nil {
		return out, err
	}
	if out.Receipt.Quest != r.ID {
		return out, fmt.Errorf("quest reward receipt mismatch")
	}
	out.Role, out.Applied, out.AccountMaterials = commit.Character, commit.Applied, commit.AccountMaterials
	return out, nil
}

// AdvanceSequences settles one ready hidden step, leaving the next transition
// to the next owned event so it cannot reuse earlier room evidence.
func (s *QuestService) AdvanceSequences(ctx context.Context, role database.Character) ([]quest.FinishResult, error) {
	states, err := s.Store.Quests(ctx, role.AccountID, role.ID)
	if err != nil {
		return nil, err
	}
	for _, parent := range states {
		if parent.Status != "accepted" || !quest.IsSequence(parent.ProgressModel) {
			continue
		}
		d, err := s.Quest.Catalog.Definition(uint32(parent.ID))
		if err != nil {
			return nil, err
		}
		plan, err := s.Quest.SequencePlan(d)
		if err != nil {
			return nil, err
		}
		for _, step := range plan.Steps {
			completed := false
			present := false
			for _, q := range states {
				if q.ID == step.ID {
					present = true
					completed = q.Status == "completed"
					break
				}
			}
			if completed {
				continue
			}
			if !present {
				break
			}
			if err = s.Quest.RefreshFinishObjectives(ctx, role, step.ID); err != nil {
				return nil, err
			}
			owned, err := s.Quest.Local.OwnedDependentQuest(ctx, role.AccountID, role.ID, step.ID, parent.ID)
			if err != nil {
				return nil, err
			}
			if owned.Status == "completed" {
				continue
			}
			if owned.Progress != 0 {
				break
			}
			result, err := s.finishLocal(ctx, role, protocol.QuestSubmitRequest{ID: step.ID, RewardSelection: 65535, Option: 1}, &plan)
			if err != nil {
				return nil, err
			}
			if result.Applied {
				return []quest.FinishResult{result}, nil
			}
			break
		}
	}
	return nil, nil
}
