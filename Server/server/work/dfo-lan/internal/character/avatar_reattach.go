package character

import (
	"encoding/json"
)

// AvatarReattachPackets produces the two-packet mode-1 sequence required when
// an avatar slot already has a live CNClearAvatar instance (slot 10 weapon
// avatar included). The native reader sub_1452C1540 walks all 48 slots and
// unloads instances missing from the snapshot, but for an existing instance
// it attaches layers BEFORE writing the new +0x5C0 look. Re-sending a single
// full snapshot on a second wear therefore leaves the old instance running
// with its old animation, overlapping the new one a few frames later.
//
// The reset half omits the changed avatar rows so the old instance is
// unloaded; the full half recreates it from the saved state. Persisted
// equipment is untouched. The caller must re-feed non-avatar worn rows with
// NonAvatarWornSpaceUpdate afterwards, because mode-1 clears every omitted
// slot from the client's 48-slot table.
func (s *Service) AvatarReattachPackets(role Character, slots map[uint16]bool) (reset, full []byte, ok bool, err error) {
	if s == nil || !s.DetailedWornCandidate || s.Equipment == nil || len(slots) == 0 {
		return nil, nil, false, nil
	}
	var state State
	if e := json.Unmarshal(role.State, &state); e != nil {
		return nil, nil, false, e
	}
	stats, e := entryPackedStats(state)
	if e != nil {
		return nil, nil, false, e
	}
	reset, e = s.entryAdditionWithStats(role, state, stats, nil, false, slots)
	if e != nil {
		return nil, nil, false, e
	}
	full, e = s.entryAdditionWithStats(role, state, stats, nil, false, nil)
	if e != nil {
		return nil, nil, false, e
	}
	return reset, full, true, nil
}
