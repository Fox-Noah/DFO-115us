package character

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/savecontract"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"slices"
)

func OdysseyRole(role Character) bool {
	// Graduation wins over every launcher tier: a graduated character is a
	// regular character no matter what DFO_ODYSSEY_MODE says.
	if OdysseyGraduated(role) {
		return false
	}
	if mode := os.Getenv("DFO_ODYSSEY_MODE"); mode != "" {
		return mode == "1"
	}
	return CreatedAsOdyssey(role)
}

// CreatedAsOdyssey reports whether the character itself was created as an Arad
// Odyssey user (creation option[10] = 2), ignoring the DFO_ODYSSEY_MODE debug
// override. Town entry gating uses this: the client decides with the same
// per-character flag (XORSTR "[is arad odyssey user]"), so a launcher-forced
// mode must not make the server apply a different level gate than the one the
// client names in its own refusal message (DSTR 535).
func CreatedAsOdyssey(role Character) bool {
	r, e := protocol.DecodeCreateRequest(role.Request)
	return e == nil && len(r.Options) == 12 && r.Options[10] == 2
}

func applyOdysseySlotActions(role Character, r *catalog.OdysseyGrowth, reached byte) (Character, error) {
	var unlock byte
	for level, actions := range r.LevelActions {
		if level <= reached {
			unlock |= odysseySlotActionMask(actions)
		}
	}
	if unlock == 0 {
		return role, nil
	}
	raw, err := inventory.UnlockEquipSlots(role.State, unlock)
	if err != nil {
		return role, err
	}
	role.State = raw
	return role, nil
}

// Action names and saved bits are execution contracts. Levels and the dungeons
// that reach them remain source-defined rules.
func odysseySlotActionMask(actions []string) (mask byte) {
	for _, action := range actions {
		switch action {
		case "unlock support":
			mask |= inventory.ExpandSupport
		case "unlock magic stone":
			mask |= inventory.ExpandMagicStone
		case "unlock earring":
			mask |= inventory.ExpandEarring
		}
	}
	return mask
}

// ApplyOdysseyStage awards the configured entry-to-clear interval, independent
// of the character's current EXP or the next quest's acceptance level. An owned
// earlier clear already paid its growth and never receives the new award again.
func (s *ProgressionService) ApplyOdysseyStage(role Character, id uint32) (Character, uint64, error) {
	if s.Odyssey == nil || !OdysseyRole(role) {
		return role, 0, fmt.Errorf("invalid Odyssey stage role/source")
	}
	entry, target := s.Odyssey.EntryLevels[id], s.Odyssey.ClearLevels[id]
	if entry < 1 || target <= entry || target > s.Rules.LevelCap || int(target)-2 >= len(s.Catalog.Thresholds) {
		return role, 0, fmt.Errorf("invalid Odyssey stage interval for dungeon %d", id)
	}
	var state State
	if err := json.Unmarshal(role.State, &state); err != nil {
		return role, 0, err
	}
	if state.Level < entry {
		return role, 0, fmt.Errorf("Odyssey stage %d requires level %d", id, entry)
	}
	completed, err := s.odysseyCompleted(role)
	if err != nil {
		return role, 0, err
	}
	if slices.Contains(completed, id) {
		next, err := applyOdysseySlotActions(role, s.Odyssey, state.Level)
		return next, 0, err
	}
	floor := uint64(0)
	if entry > 1 {
		floor = s.Catalog.Thresholds[int(entry)-2]
	}
	ceiling := s.Catalog.Thresholds[int(target)-2]
	if ceiling <= floor {
		return role, 0, fmt.Errorf("invalid Odyssey stage experience interval")
	}
	gain := ceiling - floor
	next, advanced, err := s.ApplyGain(role, gain)
	if err != nil {
		return role, 0, err
	}
	next, err = applyOdysseySlotActions(next, s.Odyssey, advanced.Level)
	return next, gain, err
}

// Completion owns this transaction, before notifying the client that the exit
// portal is available. Stage EXP is keyed by dungeon, ordinary result EXP by run.
func (s *ProgressionService) OdysseyClear(ctx context.Context, role Character, run *dungeon.Session) (Character, bool, error) {
	if s.Odyssey == nil || run == nil || !run.Definition.Odyssey || !run.Loaded || !run.Completed() || !OdysseyRole(role) {
		return role, false, fmt.Errorf("Odyssey growth requires owned completed run")
	}
	id, e := hex.DecodeString(run.RunID)
	if e != nil || len(id) != 16 {
		return role, false, fmt.Errorf("invalid Odyssey run")
	}
	target := s.Odyssey.ClearLevels[run.Definition.ID]
	key, model := "odyssey-growth:"+run.RunID, "odyssey-source-growth-v1"
	if target != 0 {
		key, model = fmt.Sprintf("odyssey-stage-reward:%d", run.Definition.ID), "odyssey-fixed-stage-v1"
	}
	// Non-route Odyssey scenes still complete without an invented growth award.
	return s.Store.CommitCharacterEvent(ctx, role.AccountID, role.ID, savecontract.Identity(), key, model, func(current Character) (json.RawMessage, json.RawMessage, error) {
		next := current
		var gain uint64
		if target != 0 {
			var e error
			next, gain, e = s.ApplyOdysseyStage(current, run.Definition.ID)
			if e != nil {
				return nil, nil, e
			}
			if next.State, e = s.saveOdysseyCompletion(next, run.Definition.ID); e != nil {
				return nil, nil, e
			}
		}
		proof, e := json.Marshal(map[string]any{"dungeon": run.Definition.ID, "entry_level": s.Odyssey.EntryLevels[run.Definition.ID], "target_level": target, "experience": gain, "source": savecontract.Identity()})
		return next.State, proof, e
	})
}
