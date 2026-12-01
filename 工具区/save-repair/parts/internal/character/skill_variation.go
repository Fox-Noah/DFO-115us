package character

import (
	"context"

	"encoding/json"
)

// ReconcileTechniquePoints explicitly backfills missing earned VP and preserves higher saved balances.
func (s *Service) ReconcileTechniquePoints(ctx context.Context, role Character) (Character, bool, error) {
	var state State
	if e := json.Unmarshal(role.State, &state); e != nil {
		return role, false, e
	}
	if !variationUnlocked(&state) {
		return role, false, nil
	}
	want := techniquePointBalances(&state)
	for i := range want {
		want[i] = max(want[i], state.TechniquePoints[i])
	}
	if state.TechniquePoints == want {
		return role, false, nil
	}
	state.TechniquePoints = want
	next, e := mergeSkillState(role.State, state)
	if e != nil {
		return role, false, e
	}
	return s.saveOfflineState(ctx, role, next)
}
