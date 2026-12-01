package character

import (
	"dfolan/internal/game/protocol"

	"encoding/json"
	"fmt"
	"sort"
)

func (s *ProgressionService) odysseyCompleted(role Character) ([]uint32, error) {
	var state struct {
		Completed []uint32          `json:"odyssey_completed_dungeons"`
		Times     map[string]uint32 `json:"dungeon_best_times"`
	}
	if err := json.Unmarshal(role.State, &state); err != nil {
		return nil, err
	}
	seen := map[uint32]bool{}
	for _, id := range state.Completed {
		// A revised journal may omit an earlier encounter. Keep its stored
		// clear, but project only the current route to NOTI2856.
		if s.Odyssey.ClearLevels[id] != 0 {
			seen[id] = true
		}
	}
	// Earlier builds recorded clears only when the result screen was settled.
	for id := range s.Odyssey.ClearLevels {
		if state.Times[fmt.Sprintf("%d:normal:solo", id)] > 0 {
			seen[id] = true
		}
	}
	ids := make([]uint32, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

func (s *ProgressionService) OdysseyProgressPayload(role Character) ([]byte, error) {
	if s.Odyssey == nil || !OdysseyRole(role) {
		return nil, nil
	}

	ids, err := s.odysseyCompleted(role)
	if err != nil {
		return nil, err
	}
	return protocol.OdysseyCharacterProgress(ids)
}

func (s *ProgressionService) saveOdysseyCompletion(role Character, id uint32) (json.RawMessage, error) {
	if s.Odyssey.ClearLevels[id] == 0 {
		return nil, fmt.Errorf("unknown Odyssey completion")
	}
	active, err := s.odysseyCompleted(role)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(role.State, &fields); err != nil {
		return nil, err
	}
	var ids []uint32
	if raw := fields["odyssey_completed_dungeons"]; len(raw) > 0 {
		if err = json.Unmarshal(raw, &ids); err != nil {
			return nil, err
		}
	}
	seen := map[uint32]bool{}
	for _, saved := range ids {
		seen[saved] = true
	}
	// Carry forward legacy IDs as well as owned best-time records for the
	// current route. Adding one clear must never rewrite history as a view.
	for _, saved := range append(active, id) {
		if !seen[saved] {
			ids = append(ids, saved)
			seen[saved] = true
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	fields["odyssey_completed_dungeons"], err = json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}
