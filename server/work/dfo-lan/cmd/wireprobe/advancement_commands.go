package main

import (
	"dfolan/internal/character"
	"dfolan/internal/database"
	"encoding/json"
)

// The native job-change sender schedules CMD332 and, outside trial mode,
// CMD331 synchronously. The second request is optional, never a restore barrier.
type advancementCommandReset struct {
	Character int64
	Revision  uint64
	Phase     byte // 1: waiting for332; 2: waiting for its331 snapshot
}

func (r *advancementCommandReset) beforeRequest(id uint16) {
	if (r.Phase == 1 && id != 332) || (r.Phase == 2 && id != 331) {
		*r = advancementCommandReset{}
	}
}

func (r *advancementCommandReset) matches(role database.Character) bool {
	if r.Phase == 0 || r.Character != role.ID {
		return false
	}
	var st character.State
	return json.Unmarshal(role.State, &st) == nil && st.AdvancementRevision == r.Revision
}

func (r *advancementCommandReset) begin(role database.Character) {
	var st character.State
	if json.Unmarshal(role.State, &st) != nil {
		*r = advancementCommandReset{}
		return
	}
	*r = advancementCommandReset{Character: role.ID, Revision: st.AdvancementRevision, Phase: 1}
}

func (r *advancementCommandReset) receiveDefault(role database.Character) bool {
	if !r.matches(role) || r.Phase != 1 {
		*r = advancementCommandReset{}
		return false
	}
	r.Phase = 2
	return true
}

func (r *advancementCommandReset) consumeSnapshot(role database.Character) bool {
	automatic := r.matches(role) && r.Phase == 2
	// One native pair only; a later manual save/reset keeps ordinary semantics.
	*r = advancementCommandReset{}
	return automatic
}
