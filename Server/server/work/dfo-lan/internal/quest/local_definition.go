package quest

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"strings"
)

func (s *Service) definition(id uint32) catalog.QuestDefinition {
	d, _ := s.Catalog.Definition(id)
	return d
}
func ClearMapObjective(d catalog.QuestDefinition) (uint32, bool) {
	c := d.ObjectiveCells
	if len(d.Pending) != 0 || d.Kind != "[clear map]" || len(c) < 1 || len(c) > 2 || c[0].Type != 0 || c[0].Value <= 0 {
		return 0, false
	}
	if len(c) == 2 && (c[1].Type != 0 || c[1].Value != -1) {
		return 0, false
	}
	return uint32(c[0].Value), true
}
func (s *Service) SequencePlan(d catalog.QuestDefinition) (QuestSequencePlan, error) {
	return s.sequencePlan(d)
}
func MainQuest(d catalog.QuestDefinition) uint32                 { return mainQuest(d) }
func DependentQuests(d catalog.QuestDefinition) ([]uint16, bool) { return dependentQuests(d) }
func IsSequence(model string) bool                               { return isSequence(model) }

func (s *Service) completeObjective(ctx context.Context, role character.Character, id uint16, model string) (bool, error) {
	if s.Local != nil {
		return s.Local.CompleteLocalQuestObjective(ctx, role.AccountID, role.ID, id, model)
	}
	return s.Store.CompleteQuestObjective(ctx, role.AccountID, role.ID, id, s.Catalog.Source.SaveIdentity(), model)
}
func (s *Service) recordMapClear(ctx context.Context, role character.Character, run string, mapID uint32, model string, matching []uint16) (bool, error) {
	if s.Local != nil {
		return s.Local.RecordLocalQuestMapClear(ctx, role.AccountID, role.ID, run, mapID, model, matching)
	}
	return s.Store.RecordQuestMapClear(ctx, role.AccountID, role.ID, run, mapID, s.Catalog.Source.SaveIdentity(), model, matching)
}

func compatibleProgressModel(stored, current string) bool {
	return stored == current || strings.HasPrefix(stored, QuestQuestionPrefix) && strings.HasPrefix(current, QuestQuestionPrefix)
}
