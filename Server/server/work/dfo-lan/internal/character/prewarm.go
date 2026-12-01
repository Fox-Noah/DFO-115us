package character

import "encoding/json"

// PrepareRoleDetails warms the actual skill floors and learned dependencies,
// never every profession. It does not change a save or spend skill points.
func (s *Service) PrepareRoleDetails(role Character) error {
	if s.Learning == nil {
		return nil
	}
	var state State
	if err := json.Unmarshal(role.State, &state); err != nil {
		return err
	}
	for tree := range state.LearnedSkills {
		known, err := s.knownSkills(role, state, tree)
		if err != nil {
			return err
		}
		for id := range known {
			if _, _, err := s.Learning.Definition(role.Profession, id); err != nil {
				return err
			}
		}
	}
	return nil
}
