package character

import (
	"bytes"
	"context"
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"fmt"
	"strconv"
)

// FemaleMechanicUnspent returns the current source budget minus paid ranks.
// The Python stage uses the difference to refund paid starter ranks for
// G-1 and Transformation without replacing the page's SP balance.
func (s *Service) FemaleMechanicUnspent(role Character) [2]*int {
	var result [2]*int
	policy := s.talentPolicy()
	if role.Profession != 5 || policy == nil {
		return result
	}
	var saved struct {
		Level         byte            `json:"level"`
		Advancement   byte            `json:"advancement"`
		Awakening     byte            `json:"awakening"`
		InitialSkills []int32         `json:"initial_skill_cells"`
		LearnedSkills json.RawMessage `json:"learned_skills"`
	}
	if json.Unmarshal(role.State, &saved) != nil || saved.Advancement != 3 || saved.Level == 0 {
		return result
	}
	var pages []json.RawMessage
	var keyed map[string]json.RawMessage
	if json.Unmarshal(saved.LearnedSkills, &pages) != nil {
		if json.Unmarshal(saved.LearnedSkills, &keyed) != nil {
			return result
		}
	}
	st := State{Level: saved.Level, Advancement: saved.Advancement,
		Awakening: saved.Awakening, InitialSkills: saved.InitialSkills}
	for page := range result {
		raw := keyed[strconv.Itoa(page)]
		if page < len(pages) {
			raw = pages[page]
		}
		if json.Unmarshal(raw, &st.LearnedSkills[page]) != nil {
			continue
		}
		if ranks := st.LearnedSkills[page]; ranks[79] == 0 && ranks[247] == 0 {
			continue
		}
		if spent, err := s.advancementSpent(role, st, page); err == nil {
			unspent := int(policy.budget(saved.Level)) - spent
			result[page] = &unspent
		}
	}
	return result
}

// CompactSkillState applies each authored policy once. Version 4 and later reset
// paid allocations to the two-SP budget; versions 2/3 retain their old migrations.
// Equipment, quests,
// commands, currencies, shortcuts, VP choices and unknown JSON fields stay
// intact; each preset owns its budget as in ordinary level-up packets.
func (s *Service) CompactSkillState(role Character) (json.RawMessage, bool, error) {
	p := s.talentPolicy()
	if p == nil {
		return role.State, false, nil
	}
	var st State
	if err := json.Unmarshal(role.State, &st); err != nil {
		return nil, false, err
	}
	if st.TalentSkillVersion >= p.Version {
		return role.State, false, nil
	}
	prof, ok := s.Catalog.Professions[role.Profession]
	if !ok {
		return nil, false, fmt.Errorf("talent profession missing")
	}
	// Development revisions >=4 reset paid allocations at the current 2-SP
	// budget; configured price revisions can increment the policy version.
	if st.TalentSkillVersion >= 1 && p.Version < 4 {
		if st.TalentSkillVersion == 1 && p.Version >= 2 {
			if err := s.restoreTalentNativeGrants(role, &st, prof.InitialSkills); err != nil {
				return nil, false, err
			}
		}
		if p.Version >= 3 {
			if err := s.reviseTalentAllocation(role, &st); err != nil {
				return nil, false, err
			}
		}
		st.TalentSkillVersion = p.Version
		next, err := mergeSkillState(role.State, st)
		return next, true, err
	}
	st.InitialSkills = append([]int32(nil), prof.InitialSkills...)
	base, err := s.skillFloor(role, st, 0)
	if err != nil {
		return nil, false, err
	}
	for tree := range st.LearnedSkills {
		next := map[uint16]byte{}
		for id, rank := range st.LearnedSkills[tree] {
			if p.Version < 4 && !p.Managed[role.Profession][id] {
				next[id] = rank
			}
		}
		st.LearnedSkills[tree] = next
		for id := range st.SkillSlots[tree] {
			if (p.Version >= 4 || p.Managed[role.Profession][id]) && base[id] == 0 {
				delete(st.SkillSlots[tree], id)
			}
		}
		st.SkillPoints[tree] = p.budget(st.Level)
	}
	st.TalentSkillVersion = p.Version
	next, err := mergeSkillState(role.State, st)
	return next, true, err
}

// Version 1 charged native branch grants as purchases. Restore their free
// portion once, refund that portion on both presets, and retain paid upgrades.
func (s *Service) restoreTalentNativeGrants(role Character, st *State, initial []int32) error {
	previousFloor := map[uint16]byte{}
	for _, row := range initialSkills(*st) {
		previousFloor[row.ID] = row.Level
	}
	st.InitialSkills = append([]int32(nil), initial...)
	floor, err := s.skillFloor(role, *st, 0)
	if err != nil {
		return err
	}
	for tree := range st.LearnedSkills {
		refund := 0
		for id, rank := range st.LearnedSkills[tree] {
			if !s.talentPolicy().Managed[role.Profession][id] || floor[id] <= previousFloor[id] {
				continue
			}
			d, ok, sourceErr := s.Learning.Definition(role.Profession, id)
			if sourceErr != nil {
				return sourceErr
			}
			if !ok {
				return fmt.Errorf("native talent skill %d missing", id)
			}
			for lv := int(previousFloor[id]) + 1; lv <= int(rank) && lv <= int(floor[id]); lv++ {
				cost, err := s.previousTalentCost(role.Profession, id, d, *st, lv)
				if err != nil {
					return err
				}
				refund += cost
			}
			if rank <= floor[id] {
				delete(st.LearnedSkills[tree], id)
			}
		}
		total := int(st.SkillPoints[tree]) + refund
		if total > 65535 {
			return fmt.Errorf("SP refund overflow")
		}
		st.SkillPoints[tree] = uint16(total)
	}
	return nil
}

// Version 3 increases earned level points without replacing the saved balance,
// and returns only the paid portion removed by cheaper costs or a one-rank cap.
func (s *Service) reviseTalentAllocation(role Character, st *State) error {
	p := s.talentPolicy()
	floor, err := s.skillFloor(role, *st, 0)
	if err != nil {
		return err
	}
	levelGain := int(p.levelPoints()-1) * (int(st.Level) - 1)
	for tree := range st.LearnedSkills {
		refund := 0
		for id, revision := range p.Revisions[role.Profession] {
			rank := st.LearnedSkills[tree][id]
			if rank == 0 {
				continue
			}
			d, ok, sourceErr := s.Learning.Definition(role.Profession, id)
			if sourceErr != nil {
				return sourceErr
			}
			if !ok {
				return fmt.Errorf("revised talent skill %d missing", id)
			}
			retained := rank
			if revision.Cap != 0 && retained > revision.Cap {
				retained = revision.Cap
			}
			oldPaid, newPaid := 0, 0
			for lv := int(floor[id]) + 1; lv <= int(rank); lv++ {
				cost, err := s.previousTalentCost(role.Profession, id, d, *st, lv)
				if err != nil {
					return err
				}
				oldPaid += cost
			}
			for lv := int(floor[id]) + 1; lv <= int(retained); lv++ {
				cost, err := d.refundCostForState(*st, lv)
				if err != nil {
					return err
				}
				newPaid += cost
			}
			// A formerly free purchase is grandfathered rather than charged
			// retroactively; subsequent purchases/reset use the new source cost.
			if oldPaid > newPaid {
				refund += oldPaid - newPaid
			}
			if retained <= floor[id] {
				delete(st.LearnedSkills[tree], id)
			} else {
				st.LearnedSkills[tree][id] = retained
			}
		}
		total := int(st.SkillPoints[tree]) + levelGain + refund
		if total > 65535 {
			return fmt.Errorf("SP revision refund overflow")
		}
		st.SkillPoints[tree] = uint16(total)
	}
	return nil
}

func (s *Service) previousTalentCost(job byte, id uint16, definition LearningDefinition, state State, rank int) (int, error) {
	if revision, ok := s.talentPolicy().Revisions[job][id]; ok {
		fields := make(map[string][]pvf.Token, len(definition.Fields))
		for tag, values := range definition.Fields {
			fields[tag] = values
		}
		costs := make([]pvf.Token, len(revision.OldCosts))
		for i, cost := range revision.OldCosts {
			costs[i] = pvf.Token{Type: 0, Value: cost}
		}
		fields["[purchase cost]"] = costs
		definition.Fields = fields
	}
	return definition.refundCostForState(state, rank)
}

func (s *Service) ReconcileTalentSkills(ctx context.Context, role Character) (Character, bool, error) {
	next, needed, err := s.CompactSkillState(role)
	if err != nil || !needed {
		return role, false, err
	}
	return s.saveOfflineState(ctx, role, next)
}

// Pure corrections follow actual saved fields, not old event receipts.
func (s *Service) saveOfflineState(ctx context.Context, role Character, next json.RawMessage) (Character, bool, error) {
	writer, ok := s.Store.(interface {
		SaveCharacterState(context.Context, int64, int64, string, func(Character) (json.RawMessage, error)) (Character, error)
	})
	if !ok {
		return role, false, fmt.Errorf("offline state writer unavailable")
	}
	saved, err := writer.SaveCharacterState(ctx, role.AccountID, role.ID, role.ConfigVersion, func(current Character) (json.RawMessage, error) {
		if !bytes.Equal(current.State, role.State) {
			return nil, fmt.Errorf("character state changed during update")
		}
		return next, nil
	})
	saved.WireID = role.WireID
	return saved, err == nil, err
}
