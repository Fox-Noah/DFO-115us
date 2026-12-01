package quest

import (
	"context"
	"dfolan/internal/character"
	"dfolan/internal/inventory"
	"encoding/json"
)

// RefreshFinishObjectives rechecks reversible inventory conditions and parent
// ownership before settlement. SQL retains the final check under its lock.
func (s *Service) RefreshFinishObjectives(ctx context.Context, role character.Character, id uint16) error {
	if s.Local == nil {
		return nil
	}
	if err := s.refreshLocalSequences(ctx, role); err != nil {
		return err
	}
	if err := s.refreshDependentQuests(ctx, role); err != nil {
		return err
	}
	_, err := s.refreshSeeking(ctx, role, id)
	return err
}
func (s *Service) FinishCondition(plan FinishPlan) CharacterQuestCondition {
	return func(role character.Character) ([]uint16, error) {
		if err := s.roleEligibility(plan.Definition)(role); err != nil {
			return nil, err
		}
		if stage, ok := AwakeningReward(plan.Definition); ok {
			if s.Characters == nil {
				return nil, ErrRewardPending
			}
			return s.Characters.AwakeningQuestCondition(stage)(role)
		}
		return nil, nil
	}
}
func (s *Service) LocalMaterialNeeds(plan FinishPlan) ([]ItemNeed, bool) {
	if need, ok := Seeking(plan.Definition); ok {
		return need, true
	}
	need, _, ok := s.seekMeetStacks(plan.Definition)
	return need, ok
}

// PrepareLocalFinish spends bag and account stacks in the same locked reward
// transaction and emits the actual spent slots for the native CMD34 consumer.
func (s *Service) PrepareLocalFinish(current character.Character, plan FinishPlan, materials json.RawMessage, growth func() bool, rewards FinishRewards) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
	var spent []ConsumedItem
	sharedChanged := false
	if need, ok := s.LocalMaterialNeeds(plan); ok {
		var err error
		current.State, materials, spent, err = settleSeeking(current.State, materials, need)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, n := range need {
			if _, ok := inventory.AccountMaterialSlot(n.Template); ok {
				sharedChanged = true
			}
		}
		plan.Model = "" // The shared settlement above already owns all material spends.
	}
	raw, receipt, err := s.PrepareFinish(current, plan, growth, rewards)
	if err != nil {
		return nil, nil, nil, err
	}
	var r FinishReceipt
	if err = json.Unmarshal(receipt, &r); err != nil {
		return nil, nil, nil, err
	}
	r.ConsumedRows, r.SharedMaterialsChanged = spent, sharedChanged
	if stage, ok := AwakeningReward(plan.Definition); ok {
		r.Awakening = stage
	}
	receipt, err = json.Marshal(r)
	return raw, materials, receipt, err
}
