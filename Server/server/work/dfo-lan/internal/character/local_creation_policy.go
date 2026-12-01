package character

import (
	"encoding/json"
	"fmt"
	"os"
)

// LoadLocalCreationPolicy binds the formal local starter-equipment scope.
// Equipment identity and durability continue to come from current PVF data.
func (s *Service) LoadLocalCreationPolicy(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var policy struct {
		Model     string   `json:"model"`
		WearSlots []string `json:"wear_slots"`
	}
	if err = json.Unmarshal(data, &policy); err != nil {
		return err
	}
	if policy.Model != "ordinary-three-piece-creation-v1" || len(policy.WearSlots) != 3 {
		return fmt.Errorf("invalid local creation policy")
	}
	seen := map[string]bool{}
	for _, slot := range policy.WearSlots {
		if seen[slot] || slot != "[weapon]" && slot != "[coat]" && slot != "[pants]" {
			return fmt.Errorf("invalid local starter slot %s", slot)
		}
		seen[slot] = true
	}
	s.CreationWearSlots = append([]string(nil), policy.WearSlots...)
	return nil
}
