package quest

import (
	"context"
	"dfolan/internal/character"
	"encoding/json"
	"errors"
	"fmt"
)

func (s *Service) acceptLocal(ctx context.Context, role character.Character, id uint16) (QuestState, error) {
	d, err := s.Catalog.Definition(uint32(id))
	ok := err == nil
	if !ok {
		return QuestState{}, errors.New("quest absent from source index")
	}
	if len(d.Pending) > 0 {
		return QuestState{}, fmt.Errorf("quest data unresolved: %s", d.Pending[0])
	}
	if parent := mainQuest(d); parent != 0 {
		return s.Local.OwnedDependentQuest(ctx, role.AccountID, role.ID, id, uint16(parent))
	}
	job := s.Professions.Professions[role.Profession].Job
	if !jobAllowed(d.Jobs, job) {
		return QuestState{}, errors.New("quest profession requirement not met")
	}
	var charState character.State
	if e := json.Unmarshal(role.State, &charState); e != nil {
		return QuestState{}, e
	}
	if !characterTargetAllows(d, job, charState) {
		return QuestState{}, errors.New("quest target character requirement not met")
	}
	for _, g := range cells(d.Script.Cells, "[grow type]") {
		if g.Type != 0 || g.Value >= 0 && g.Value != int32(charState.Advancement) {
			return QuestState{}, errors.New("quest advancement requirement not met")
		}
	}
	initial, model, e := InitialProgress(d)
	if e != nil {
		return QuestState{}, e
	}
	if !s.adventureEquipmentSupported(d) {
		return QuestState{}, errors.New("quest equipment collection consumer unavailable")
	}
	if template, ok := AdventureCollectionObjective(d); ok {
		registered, err := s.Store.AdventureEquipmentRegistered(ctx, role.AccountID, role.ID, s.collectionTarget(template))
		if err != nil {
			return QuestState{}, err
		}
		if registered {
			initial = 0
		}
	}
	groups := d.PrerequisiteGroups
	if len(groups) == 0 && len(d.Prerequisites) > 0 {
		groups = [][]uint32{d.Prerequisites}
	}
	conditions, e := s.acceptanceConditions(d)
	if e != nil {
		return QuestState{}, e
	}
	if isSequence(model) {
		plan, err := s.sequencePlan(d)
		if err != nil {
			return QuestState{}, err
		}
		return s.Local.AcceptSequentialQuestConditioned(ctx, role.AccountID, role.ID, d.MinimumLevel, d.MaximumLevel, groups, plan, conditions)
	}
	var children []QuestAcceptance
	if model == QuestClear {
		children, e = s.dependentAcceptances(d)
		if e != nil {
			return QuestState{}, e
		}
	}
	return s.Local.AcceptQuestBundleConditioned(ctx, role.AccountID, role.ID, id, d.MinimumLevel, d.MaximumLevel, groups, initial, model, children, conditions)
}
