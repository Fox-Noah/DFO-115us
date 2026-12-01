package main

import "dfolan/internal/game/protocol"

// storyDifficultyContinuation belongs to one successful post-clear selection.
// The subsequent nonzero C15 identifies the automatic story target; ordinary
// map selection sends zero and discards this continuation.
type storyDifficultyContinuation struct {
	difficulty byte
	target     uint32
}

func (w *worldSession) markStoryContinuationGate(target uint32) {
	if w.storyContinuation == nil {
		return
	}
	if target == 0 || w.dungeons == nil {
		w.storyContinuation = nil
		return
	}
	d, ok := w.dungeons.Dungeons[target]
	if !ok || !d.WorldEquipment || d.Odyssey || d.Tutorial || d.Tower != nil {
		w.storyContinuation = nil
		return
	}
	w.storyContinuation.target = target
}

func (w *worldSession) inheritStoryContinuationDifficulty(r protocol.DungeonSelection) protocol.DungeonSelection {
	previous := w.storyContinuation
	if previous == nil || previous.target == 0 || previous.target != r.ID ||
		r.Quest == 0 || r.Difficulty != 0 || r.Mode != 0 || w.dungeons == nil {
		return r
	}
	d, ok := w.dungeons.Dungeons[r.ID]
	if ok && d.WorldEquipment && !d.Odyssey && !d.Tutorial && d.Tower == nil {
		// Preserve explicit nonzero choices and run the existing entry gates
		// afterwards; a continuation is never an authorization.
		r.Difficulty = previous.difficulty
	}
	return r
}
