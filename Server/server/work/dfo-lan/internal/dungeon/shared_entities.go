package dungeon

import (
	"fmt"
	"sync"
)

// Personal drops reserve unique IDs; every member reuses the first room roster.
type SharedEntities struct {
	mu    sync.Mutex
	next  uint16
	rooms map[uint32][]uint16
}

func NewSharedEntities(s *Session) *SharedEntities {
	ids := make([]uint16, len(s.Monsters))
	for i, monster := range s.Monsters {
		ids[i] = monster.Entity
	}
	return &SharedEntities{next: s.NextEntity, rooms: map[uint32][]uint16{s.Room.Map: ids}}
}

func (a *SharedEntities) allocate(count int) ([]uint16, error) {
	if a.next == 0 || uint64(a.next)+uint64(count) >= 65535 {
		return nil, fmt.Errorf("shared entity identity exhausted")
	}
	ids := make([]uint16, count)
	for i := range ids {
		ids[i] = a.next
		a.next++
	}
	return ids, nil
}

func (a *SharedEntities) room(mapID uint32, count int) ([]uint16, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ids, ok := a.rooms[mapID]; ok {
		if len(ids) != count {
			return nil, fmt.Errorf("shared room roster differs")
		}
		return ids, nil
	}
	ids, err := a.allocate(count)
	if err != nil {
		return nil, err
	}
	a.rooms[mapID] = ids
	return ids, nil
}

func (s *Session) AllocateDropEntities(count int) ([]uint16, error) {
	if s.SharedEntities != nil {
		s.SharedEntities.mu.Lock()
		defer s.SharedEntities.mu.Unlock()
		return s.SharedEntities.allocate(count)
	}
	if s.NextEntity == 0 || uint64(s.NextEntity)+uint64(count) >= 65535 {
		return nil, fmt.Errorf("drop identity exhausted")
	}
	ids := make([]uint16, count)
	for i := range ids {
		ids[i] = s.NextEntity
		s.NextEntity++
	}
	return ids, nil
}
