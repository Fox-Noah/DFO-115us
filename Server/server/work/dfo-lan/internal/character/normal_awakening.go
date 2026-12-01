package character

import (
	"bytes"
	"dfolan/internal/catalog"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

const NormalAwakeningModel = "ordinary-story-awakening-v1"
const NormalLevelAwakeningModel = "ordinary-level-awakening-v1"

type NormalAwakeningStage struct {
	Stage        byte   `json:"stage"`
	MinimumLevel byte   `json:"minimum_level"`
	Quest        uint16 `json:"quest,omitempty"`
	Path         string `json:"path,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
}

// Separate from XP policy: these bindings authorize a state transition, not
// an experience award. Story rules bind anchors to the active normal story;
// level-only rules do not acquire a mainline prerequisite.
type NormalAwakeningRules struct {
	Model       string                 `json:"model"`
	IndexSHA256 string                 `json:"index_sha256,omitempty"`
	Stages      []NormalAwakeningStage `json:"stages"`
}

func LoadNormalAwakeningRules(path string, quests catalog.QuestCatalog, normalQuestIDs []uint32) (*NormalAwakeningRules, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rules NormalAwakeningRules
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(&rules); err != nil {
		return nil, err
	}
	var trailing any
	if err = d.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("ordinary awakening rules must contain one JSON object")
	}
	if len(rules.Stages) != 3 {
		return nil, fmt.Errorf("ordinary awakening requires three stages")
	}
	switch rules.Model {
	case NormalAwakeningModel:
		if quests.Index.Path != "list/quest.lst" {
			return nil, fmt.Errorf("ordinary awakening quest index binding mismatch")
		}
	case NormalLevelAwakeningModel:
	default:
		return nil, fmt.Errorf("ordinary awakening model or quest index binding mismatch")
	}
	normal := make(map[uint32]bool, len(normalQuestIDs))
	for _, id := range normalQuestIDs {
		normal[id] = true
	}
	seen := map[uint16]bool{}
	var previous byte
	for i, stage := range rules.Stages {
		if stage.Stage != byte(i+1) || stage.MinimumLevel == 0 || stage.MinimumLevel > 115 || stage.MinimumLevel < previous {
			return nil, fmt.Errorf("ordinary awakening stage %d has invalid level or sequence", stage.Stage)
		}
		previous = stage.MinimumLevel
		if rules.Model == NormalLevelAwakeningModel {
			if stage.Quest != 0 || stage.Path != "" {
				return nil, fmt.Errorf("level-only awakening stage %d must not bind a quest anchor", stage.Stage)
			}
			continue
		}
		q, sourceErr := quests.Definition(uint32(stage.Quest))
		found := sourceErr == nil
		if stage.Quest == 0 || stage.Quest == 65535 || seen[stage.Quest] || !found || !normal[uint32(stage.Quest)] ||
			uint32(stage.MinimumLevel) != q.MinimumLevel || stage.Path != q.Script.Path {
			return nil, fmt.Errorf("ordinary awakening stage %d has invalid level or anchor binding", stage.Stage)
		}
		seen[stage.Quest] = true
	}
	return &rules, nil
}

// AwakeningRequirement is a pure, shared domain gate. A nonzero returned quest
// must be checked by the persistence owner in the same locked transaction before
// calling ApplyAwakening. Existing stages remain idempotent without a new gate.
func (s *Service) AwakeningRequirement(role Character, stage byte) (byte, uint16, error) {
	var state State
	if err := json.Unmarshal(role.State, &state); err != nil {
		return 0, 0, err
	}
	if stage < 1 || stage > 3 || stage > state.Awakening+1 {
		return 0, 0, fmt.Errorf("awakening must progress sequentially")
	}
	if stage <= state.Awakening {
		return 0, 0, nil
	}
	minimum, anchor := defaultAwakeningLevels[stage], uint16(0)
	if s.NormalAwakening != nil && !CreatedAsOdyssey(role) {
		if len(s.NormalAwakening.Stages) != 3 || s.NormalAwakening.Stages[stage-1].Stage != stage {
			return 0, 0, fmt.Errorf("ordinary awakening policy is not bound")
		}
		rule := s.NormalAwakening.Stages[stage-1]
		minimum, anchor = rule.MinimumLevel, rule.Quest
		if minimum == 0 || minimum > 115 {
			return 0, 0, fmt.Errorf("ordinary awakening policy is not bound")
		}
		switch s.NormalAwakening.Model {
		case NormalAwakeningModel:
			if anchor == 0 || anchor == 65535 {
				return 0, 0, fmt.Errorf("ordinary awakening policy is not bound")
			}
		case NormalLevelAwakeningModel:
			if anchor != 0 || rule.Path != "" {
				return 0, 0, fmt.Errorf("level-only awakening must not bind a quest anchor")
			}
		default:
			return 0, 0, fmt.Errorf("ordinary awakening model is unsupported")
		}
	}
	if state.Level < minimum {
		return 0, 0, fmt.Errorf("awakening level requirement not met")
	}
	return minimum, anchor, nil
}

// Called against the latest role under the existing reward/event lock. The
// storage owner reads completed state; this selector never reads a database.
func (s *Service) AwakeningQuestCondition(stage byte) func(Character) ([]uint16, error) {
	return func(role Character) ([]uint16, error) {
		_, anchor, err := s.AwakeningRequirement(role, stage)
		if err != nil || anchor == 0 {
			return nil, err
		}
		return []uint16{anchor}, nil
	}
}
