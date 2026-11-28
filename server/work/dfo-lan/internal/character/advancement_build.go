package character

import (
	"dfolan/internal/game/protocol"
	"fmt"
)

// The character row owns both pages for every advancement. Character level,
// earned awakening, inventory and the second-page entitlement stay global.
type AdvancementSkillBuild struct {
	LearnedSkills   [2]map[uint16]byte     `json:"learned_skills"`
	SkillSlots      [2]map[uint16]uint16   `json:"skill_slots"`
	SkillVariations [2]SkillVariationState `json:"skill_variations"`
	SkillCommands   []byte                 `json:"skill_commands"`
	SkillPreset     []byte                 `json:"skill_preset"`
	ComboSkillInfo  []byte                 `json:"combo_skill_info"`
}

func advancementBuild(st State) AdvancementSkillBuild {
	return AdvancementSkillBuild{LearnedSkills: st.LearnedSkills, SkillSlots: st.SkillSlots,
		SkillVariations: st.SkillVariations, SkillCommands: st.SkillCommands,
		SkillPreset: st.SkillPreset, ComboSkillInfo: st.ComboSkillInfo}
}

func restoreAdvancementBuild(st *State, b AdvancementSkillBuild) {
	st.LearnedSkills, st.SkillSlots = b.LearnedSkills, b.SkillSlots
	st.SkillVariations = b.SkillVariations
	// The unlocked pages and current native page stay character-wide. NOTI19
	// restores both builds without injecting an unsolicited CMD260 switch.
	st.SkillCommands, st.SkillPreset, st.ComboSkillInfo = b.SkillCommands, b.SkillPreset, b.ComboSkillInfo
	if len(st.SkillPreset) == 0 {
		// NOTI2758 must also clear the previous profession's four-skill preset.
		st.SkillPreset = make([]byte, protocol.SkillPresetConfigBytes)
	}
}

func (s *Service) advancementSpent(role Character, st State, tree int) (int, error) {
	floor, err := s.skillFloor(role, st, tree)
	if err != nil {
		return 0, err
	}
	spent := 0
	for id, rank := range st.LearnedSkills[tree] {
		if rank <= floor[id] {
			continue
		}
		if s.Learning == nil {
			return 0, fmt.Errorf("advancement learning source unavailable")
		}
		d, ok, err := s.Learning.Definition(role.Profession, id)
		if err != nil {
			return 0, err
		}
		if !ok {
			continue
		} // Retired definitions remain in the legacy snapshot.
		for lv := int(floor[id]) + 1; lv <= int(rank); lv++ {
			cost, err := d.refundCostForState(st, lv)
			if err != nil {
				return 0, err
			}
			spent += cost
		}
	}
	return spent, nil
}

func (s *Service) filterAdvancementBuild(role Character, st *State) error {
	for tree := 0; tree < 2; tree++ {
		known, err := s.knownSkills(role, *st, tree)
		if err != nil {
			return err
		}
		learned := map[uint16]byte{}
		slots := map[uint16]uint16{}
		for id, rank := range st.LearnedSkills[tree] {
			if known[id] != 0 {
				learned[id] = rank
			}
		}
		for id, slot := range st.SkillSlots[tree] {
			if known[id] != 0 {
				slots[id] = slot
			}
		}
		st.LearnedSkills[tree], st.SkillSlots[tree] = learned, slots
		v := st.SkillVariations[tree]
		// Own both slices: the saved branch is an immutable snapshot until the
		// next successful departure, including when this transaction fails.
		v.Intensions = append([]protocol.SkillVariation(nil), v.Intensions...)
		v.Options = append([]protocol.SkillVariation(nil), v.Options...)
		for group, rows := range [][]protocol.SkillVariation{v.Intensions, v.Options} {
			for i, row := range rows {
				if row.ID == 0 || known[row.ID] != 0 {
					continue
				}
				rows[i] = protocol.SkillVariation{Choice: 3, Status: 2}
				if group == 1 {
					rows[i] = protocol.SkillVariation{Choice: 3, Empty: 1}
				}
			}
		}
		if variationUnlocked(st) {
			fillVariationSlots(&v)
		}
		st.SkillVariations[tree] = v
	}
	return nil
}

func (s *Service) switchAdvancementBuild(role Character, st *State, target byte) error {
	// Refund the active allocation only to measure the earned SP pool. Nothing
	// is awarded here: destination purchases spend that same pool, even after
	// levelling or awakening in a different profession.
	var budget [2]int
	for tree := 0; tree < 2; tree++ {
		spent, err := s.advancementSpent(role, *st, tree)
		if err != nil {
			return err
		}
		budget[tree] = int(st.SkillPoints[tree]) + spent
		if budget[tree] > 65535 {
			return fmt.Errorf("advancement SP budget overflow")
		}
	}
	if st.AdvancementBuilds == nil {
		st.AdvancementBuilds = map[byte]AdvancementSkillBuild{}
	}
	outgoing := advancementBuild(*st)
	st.AdvancementBuilds[st.Advancement] = outgoing
	if st.LegacyAdvancementBuild == nil {
		// Old versions kept other branches' learned rows in one shared ledger.
		// Retain that exact first snapshot so first visits can recover those
		// matching ranks without deleting the original legacy evidence.
		legacy := outgoing
		st.LegacyAdvancementBuild = &legacy
	}
	next, saved := st.AdvancementBuilds[target]
	if !saved {
		next = *st.LegacyAdvancementBuild
		next.SkillPreset = nil
		next.ComboSkillInfo = nil
	}
	st.Advancement = target
	restoreAdvancementBuild(st, next)
	if err := s.filterAdvancementBuild(role, st); err != nil {
		return err
	}
	for tree := 0; tree < 2; tree++ {
		spent, err := s.advancementSpent(role, *st, tree)
		if err != nil {
			return err
		}
		if spent > budget[tree] {
			return fmt.Errorf("saved advancement build exceeds earned SP")
		}
		st.SkillPoints[tree] = uint16(budget[tree] - spent)
	}
	st.TechniquePoints = techniquePointBalances(st)
	return nil
}
