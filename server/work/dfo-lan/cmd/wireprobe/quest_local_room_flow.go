package main

import (
	"context"
	"time"
)

func (w *worldSession) recordLocalRoomClear(source string) ([]outboundPacket, error) {
	if w.activeDungeon == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	companion, err := w.recordMonsterCompanionRoom(ctx)
	if err != nil || w.quests == nil || w.quests.Local == nil {
		return companion, err
	}
	advanced, err := w.quests.RoomClear(ctx, w.role, w.activeDungeon, source)
	if err != nil || !advanced {
		return companion, err
	}
	quest, err := w.actQuestRefresh(ctx)
	return append(companion, quest...), err
}
