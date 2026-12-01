package dungeon

// Count base coordinates, not map identifiers, source alternatives or layers.
// This intentionally differs from the client's map-load event counter.
func (s *Session) occupiedBaseRooms() map[[2]byte]bool {
	out := map[[2]byte]bool{}
	if s != nil {
		for _, r := range s.Maze.Rooms {
			if r.Map > 0 {
				out[[2]byte{r.X, r.Y}] = true
			}
		}
	}
	return out
}

func (s *Session) OccupiedBaseRoomCount() int { return len(s.occupiedBaseRooms()) }

func (s *Session) ClearedBaseRoomCount() int {
	if s == nil {
		return 0
	}
	occupied := s.occupiedBaseRooms()
	count := 0
	current := [2]byte{s.Room.X, s.Room.Y}
	for coord := range occupied {
		// Existing completion owns the native boss auto-clear contract: after
		// confirmed boss death the client removes residual ordinary monsters.
		if s.clearedBase[coord] || coord == current && (s.RoomCleared() || s.Completed()) {
			count++
		}
	}
	return count
}

func (s *Session) copyClearedBaseRooms() map[[2]byte]bool {
	out := map[[2]byte]bool{}
	for coord, cleared := range s.clearedBase {
		out[coord] = cleared
	}
	coord := [2]byte{s.Room.X, s.Room.Y}
	if s.RoomCleared() && s.occupiedBaseRooms()[coord] {
		out[coord] = true
	}
	return out
}
