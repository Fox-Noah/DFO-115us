package main

import "time"

// Only the source room's progress is deferred. A crossing request is never
// retained or made to wait for this work.
func (w *worldSession) queueRoomClearSettlement() {
	retry := &monsterDeathRetry{run: w.activeDungeon.RunID, room: w.activeDungeon.Room.Map, roomOnly: true}
	w.queueMonsterDeathRetry(0, retry)
	retry.after = time.Now()
}
