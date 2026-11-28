package character

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/savecontract"
	"encoding/json"
	"fmt"
	"slices"
)

// OdysseyGraduationLevel identifies the historical fixture. Runtime eligibility
// uses OdysseyGraduationTarget and the current native targets/local cap.
const OdysseyGraduationLevel byte = 115

func (s *ProgressionService) OdysseyGraduationTarget() (byte, error) {
	if s == nil || s.Odyssey == nil || s.Rules.LevelCap < 2 {
		return 0, fmt.Errorf("Odyssey graduation targets or local level cap missing")
	}
	var level byte
	for _, target := range s.Odyssey.ClearLevels {
		level = max(level, target)
	}
	if level < 2 {
		return 0, fmt.Errorf("Odyssey graduation has no current native clear target")
	}
	return min(level, s.Rules.LevelCap), nil
}

// Level alone is not story completion: ordinary EXP can reach the cap before
// the final encounter. Already graduated saves retain their paid receipt.
func (s *ProgressionService) OdysseyGraduationReady(role Character) (bool, error) {
	target, err := s.OdysseyGraduationTarget()
	if err != nil {
		return false, err
	}
	var state State
	if err = json.Unmarshal(role.State, &state); err != nil {
		return false, err
	}
	if state.Level < target {
		return false, nil
	}
	if state.OdysseyGraduated {
		return true, nil
	}
	if s.Chapters == nil || len(s.Chapters.Chapters) == 0 {
		return false, fmt.Errorf("Odyssey graduation journal missing")
	}
	completed, err := s.odysseyCompleted(role)
	if err != nil {
		return false, err
	}
	for _, chapter := range s.Chapters.Chapters {
		for _, id := range chapter.Dungeons {
			if s.Odyssey.ClearLevels[id] == 0 {
				return false, fmt.Errorf("Odyssey graduation journal and growth route disagree")
			}
			if !slices.Contains(completed, id) {
				return false, nil
			}
		}
	}
	return true, nil
}

// OdysseyGraduationReceiptVersion is the persisted graduation rule version.
// Bumping it re-runs the graduation plan for characters that already carry an
// older receipt, so a source-scope correction reaches existing saves instead of
// only newly graduating ones. The receipt itself is what makes that re-run a
// missing-rows-only compensation; see database.CommitOdysseyGraduation.
const OdysseyGraduationReceiptVersion uint8 = 3

// OdysseyGraduated reports whether the persisted state carries the graduation
// mark. It never consults the create request, so the mark survives even if the
// original packet is unavailable.
func OdysseyGraduated(role Character) bool {
	var state State
	if e := json.Unmarshal(role.State, &state); e != nil {
		return false
	}
	return state.OdysseyGraduated
}

// OdysseyMember reports whether the character still lives the Arad Odyssey
// experience: created as one and not graduated yet. Town/world admission uses
// this so a graduated character is gated by the regular level rules.
func OdysseyMember(role Character) bool {
	return CreatedAsOdyssey(role) && !OdysseyGraduated(role)
}

// Project the named reward from the current indexed loot, including its actual
// kind, limits and script. The native reward need not be a booster box.
func OdysseyGraduateBoxCatalog(r *catalog.OdysseyGrowth, current catalog.LootCatalog) (catalog.LootCatalog, error) {
	c := current
	if r == nil || r.GraduateReward == 0 {
		return c, fmt.Errorf("Odyssey graduation reward template missing")
	}
	item, ok := current.Items[r.GraduateReward]
	if !ok || item.ID != r.GraduateReward || (item.Kind != "stackable" && item.Kind != "equipment") {
		return c, fmt.Errorf("Odyssey graduation reward %d has no supported current item binding", r.GraduateReward)
	}
	c.Items = map[uint32]catalog.LootItem{r.GraduateReward: item}
	return c, nil
}

// ApplyOdysseyGraduation flips a max-level Odyssey character into a regular
// one: the persisted creation options lose the Odyssey marker (the original
// create request packet stays untouched history) and the graduation mark is
// recorded. Persisted-mode rewrite + mark land atomically in one receipt.
func (s *ProgressionService) ApplyOdysseyGraduation(role Character) (json.RawMessage, json.RawMessage, error) {
	if s.Odyssey == nil || !CreatedAsOdyssey(role) {
		return nil, nil, fmt.Errorf("invalid Odyssey graduation role")
	}
	var state State
	if e := json.Unmarshal(role.State, &state); e != nil {
		return nil, nil, e
	}
	target, e := s.OdysseyGraduationTarget()
	if e != nil {
		return nil, nil, e
	}
	ready, e := s.OdysseyGraduationReady(role)
	if e != nil {
		return nil, nil, e
	}
	if !ready {
		return nil, nil, fmt.Errorf("Odyssey graduation requires level %d and completed journal", target)
	}
	if state.OdysseyGraduated {
		return nil, nil, fmt.Errorf("Odyssey graduation already recorded")
	}
	state.OdysseyGraduated = true
	state.CreationMode = 0
	if len(state.CreationOptions) == 12 {
		state.CreationOptions[10] = 0
	}
	// Other domains own fields not represented by State, including inventory.
	var document map[string]json.RawMessage
	if e := json.Unmarshal(role.State, &document); e != nil {
		return nil, nil, e
	}
	document["odyssey_graduated"] = json.RawMessage(`true`)
	document["creation_mode"] = json.RawMessage(`0`)
	if len(state.CreationOptions) == 12 {
		document["creation_options"], _ = json.Marshal(state.CreationOptions)
	}
	raw, e := json.Marshal(document)
	if e != nil {
		return nil, nil, e
	}
	proof, e := json.Marshal(map[string]any{"level": state.Level, "graduation_target": target, "reward_template": s.Odyssey.GraduateReward, "source": s.Odyssey.Source})
	return raw, proof, e
}

// OdysseyGraduate commits the graduation receipt exactly once.
func (s *ProgressionService) OdysseyGraduate(ctx context.Context, role Character) (Character, bool, error) {
	if s.Odyssey == nil {
		return role, false, nil
	}
	return s.Store.CommitCharacterEvent(ctx, role.AccountID, role.ID, savecontract.Identity(), "odyssey-graduate-v1", "odyssey-graduate-v1", func(current Character) (json.RawMessage, json.RawMessage, error) {
		return s.ApplyOdysseyGraduation(current)
	})
}

// ApplyOdysseyGraduationReward grants the graduation booster box. The receipt
// is keyed by the graduation mark instead of the Odyssey membership, so a full
// bag only owes the box; it can never block the graduation itself.
func (s *ProgressionService) ApplyOdysseyGraduationReward(role Character) (json.RawMessage, json.RawMessage, error) {
	if s.Odyssey == nil || !OdysseyGraduated(role) {
		return nil, nil, fmt.Errorf("invalid Odyssey graduation reward role")
	}
	id := s.Odyssey.GraduateReward
	if id == 0 {
		return nil, nil, fmt.Errorf("missing Odyssey graduation reward template")
	}
	if s.CompletionAwarder == nil {
		return nil, nil, fmt.Errorf("Odyssey graduation reward %d current award source missing", id)
	}
	c, e := OdysseyGraduateBoxCatalog(s.Odyssey, s.CompletionAwarder.Catalog)
	if e != nil {
		return nil, nil, e
	}
	a := *s.CompletionAwarder
	a.Catalog = c
	raw, receipt, e := a.Grant(role.State, id, 1)
	if e != nil {
		return nil, nil, e
	}
	proof, e := json.Marshal(receipt)
	return raw, proof, e
}

// OdysseyGraduationReward commits the graduation box receipt exactly once.
func (s *ProgressionService) OdysseyGraduationReward(ctx context.Context, role Character) (Character, bool, error) {
	if s.Odyssey == nil {
		return role, false, nil
	}
	return s.Store.CommitCharacterEvent(ctx, role.AccountID, role.ID, savecontract.Identity(), "odyssey-graduate-reward-v1", "odyssey-graduate-reward-v1", func(current Character) (json.RawMessage, json.RawMessage, error) {
		return s.ApplyOdysseyGraduationReward(current)
	})
}
