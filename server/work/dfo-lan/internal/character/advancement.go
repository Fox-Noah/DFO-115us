package character

import (
	"encoding/json"
	"fmt"
)

// ApplyAdvancement moves a town character to one of its profession's
// advancement branches (CMD1881 change grow-type). The branch must exist in
// the source catalog ([growtype N] growth block). A job change retains the
// earned awakening stage; the new branch's corresponding skills are
// granted at read time by automaticSkills/knownSkills from the new branch, so
// the outgoing skill build is saved and the destination build restored in the
// same character transaction as the advancement/awakening fields.
func (s *Service) ApplyAdvancement(role Character, advancement byte) (json.RawMessage, error) {
	var state State
	if err := json.Unmarshal(role.State, &state); err != nil {
		return nil, err
	}
	if _, err := state.WireAdvancement(); err != nil {
		return nil, err
	}
	if advancement == 0 || advancement > 15 {
		return nil, fmt.Errorf("invalid advancement target")
	}
	// Idempotent at the domain level: selecting the branch the character is
	// already on is a no-op, which also covers a retransmitted request.
	if advancement == state.Advancement {
		return role.State, nil
	}
	prof, ok := s.Catalog.Professions[role.Profession]
	// Profession ID resolves the current source; saved provenance is audit metadata.
	if !ok {
		return nil, fmt.Errorf("advancement source mismatch")
	}
	if len(prof.AdvancementGrowth[advancement]) == 0 {
		return nil, fmt.Errorf("profession cannot advance to that branch")
	}
	if err := s.switchAdvancementBuild(role, &state, advancement); err != nil {
		return nil, err
	}
	if state.AdvancementRevision == ^uint64(0) {
		return nil, fmt.Errorf("advancement revision exhausted")
	}
	state.AdvancementRevision++
	if _, err := state.WireAdvancement(); err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(role.State, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	fields["advancement"], _ = json.Marshal(state.Advancement)
	fields["awakening"], _ = json.Marshal(state.Awakening)
	fields["advancement_revision"], _ = json.Marshal(state.AdvancementRevision)
	buildFields := map[string]any{
		"advancement_skill_builds":       state.AdvancementBuilds,
		"legacy_advancement_skill_build": state.LegacyAdvancementBuild,
		"learned_skills":                 state.LearnedSkills, "skill_slots": state.SkillSlots,
		"skill_points": state.SkillPoints, "technique_points": state.TechniquePoints,
		"skill_variations": state.SkillVariations, "skill_tree_type": state.SkillTreeType,
		"skill_commands": state.SkillCommands, "skill_preset": state.SkillPreset,
		"combo_skill_info": state.ComboSkillInfo,
	}
	for key, value := range buildFields {
		// Explicit null/empty arrays clear the outgoing branch's optional data.
		fields[key], _ = json.Marshal(value)
	}
	return json.Marshal(fields)
}
