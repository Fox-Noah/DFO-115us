package main

import (
	"fmt"
	"sync"
)

// actorIDAllocator assigns unique actor ids to live client connections. Stored
// character WireIDs are per-account placeholders and cannot identify players
// in the shared LAN world.
type actorIDAllocator struct {
	mu   sync.Mutex
	next uint32
	used map[uint16]struct{}
	free []uint16
}

func (a *actorIDAllocator) Acquire() (uint16, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.used == nil {
		a.used = make(map[uint16]struct{})
	}
	if n := len(a.free); n > 0 {
		id := a.free[n-1]
		a.free = a.free[:n-1]
		a.used[id] = struct{}{}
		return id, nil
	}
	if a.next < 1 || a.next > 65534 {
		a.next = 1
	}
	for i := 0; i < 65534; i++ {
		id := uint16(a.next)
		a.next++
		if a.next > 65534 {
			a.next = 1
		}
		if _, exists := a.used[id]; exists {
			continue
		}
		a.used[id] = struct{}{}
		return id, nil
	}
	return 0, fmt.Errorf("all online actor server ids are in use")
}

func (a *actorIDAllocator) Release(id uint16) {
	if id == 0 || id == 65535 {
		return
	}
	a.mu.Lock()
	if _, exists := a.used[id]; !exists {
		a.mu.Unlock()
		return
	}
	delete(a.used, id)
	a.free = append(a.free, id)
	a.mu.Unlock()
}
