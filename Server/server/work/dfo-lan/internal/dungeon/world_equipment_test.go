package dungeon

import (
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"testing"
)

func TestCombatRosterUsesRunLevel(t *testing.T) {
	rows := []protocol.DungeonMonster{{Level: 15, Team: 100}, {Level: 23, Team: 100}, {Level: 1, Team: 0}, {Level: 1, Team: 100, NonCombat: true}, {Level: 1, Team: 100, APC: true}}
	alignCombatRoster(catalog.DungeonDefinition{WorldEquipment: true, BasisLevel: 20}, rows)
	// 2026-10-27：敌我双方都随副本等级；只有 NonCombat 剧情对象保持原等级。
	for i, want := range []byte{20, 20, 20, 1, 20} {
		if rows[i].Level != want {
			t.Fatalf("row %d got %d want %d", i, rows[i].Level, want)
		}
	}
	for _, level := range []uint32{120, 200} {
		alignCombatRoster(catalog.DungeonDefinition{BasisLevel: level}, rows)
		if rows[0].Level != byte(level) || rows[1].Level != byte(level) {
			t.Fatal("special mode did not retain its encounter level")
		}
	}
}
