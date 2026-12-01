package main

import (
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/loot"
)

func (w *worldSession) startMapPacket(s *dungeon.Session, state protocol.StartMapState) ([]byte, error) {
	if !state.ReuseRoom && w.dungeons != nil && w.loot != nil {
		items := w.loot.Catalog
		planned, err := loot.PlanMapObjectItems(s, w.dungeons, items, state.Seed)
		if err != nil {
			return nil, err
		}
		state.ObjectItems = planned
	}
	return protocol.StartMap(state)
}
