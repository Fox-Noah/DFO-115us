package expertjob

import (
	"encoding/json"
	"fmt"
)

// StateModel tags the character-state subtree this package owns.
const StateModel = "expertjob-state-v1"

// JobEnchanter is the only profession the current catalog covers.
const JobEnchanter = "enchanter"

// State is the character-owned expert-job record, stored under
// "expert_job" in the character state JSON. An absent subtree means the
// character has no expert job.
type State struct {
	Model     string `json:"model"`
	Job       string `json:"job"`
	Exp       uint32 `json:"exp"`
	Endurance uint32 `json:"endurance"`
}

// ReadState decodes the subtree; a missing or empty field yields the zero
// state (no expert job). Corrupt subtrees are errors, not silent resets.
func ReadState(raw json.RawMessage) (State, error) {
	if len(raw) == 0 {
		return State{}, nil
	}
	var probe struct {
		ExpertJob json.RawMessage `json:"expert_job"`
	}
	if e := json.Unmarshal(raw, &probe); e != nil {
		return State{}, e
	}
	if len(probe.ExpertJob) == 0 || string(probe.ExpertJob) == "null" {
		return State{}, nil
	}
	var s State
	if e := json.Unmarshal(probe.ExpertJob, &s); e != nil {
		return State{}, e
	}
	if s.Model != StateModel {
		return State{}, fmt.Errorf("expert job state model mismatch")
	}
	return s, nil
}

// SaveState writes the subtree back without disturbing the rest of the
// character state document.
func SaveState(raw json.RawMessage, s State) (json.RawMessage, error) {
	var doc map[string]json.RawMessage
	if len(raw) != 0 {
		if e := json.Unmarshal(raw, &doc); e != nil {
			return nil, e
		}
	}
	if doc == nil {
		doc = map[string]json.RawMessage{}
	}
	if s.Model == "" {
		s.Model = StateModel
	}
	enc, e := json.Marshal(s)
	if e != nil {
		return nil, e
	}
	doc["expert_job"] = enc
	return json.Marshal(doc)
}
