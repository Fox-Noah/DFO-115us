package dungeon

import (
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
)

func alignCombatRoster(d catalog.DungeonDefinition, rows []protocol.DungeonMonster) {
	if d.BasisLevel == 0 {
		return
	}
	for i := range rows {
		// The dungeon owns the encounter level, including special modes
		// above 100. Legacy MAP/MOB levels do not override this run's level.
		//
		// 2026-10-27：敌我双方都纳入对齐。
		// 此前 APC 被排除，导致 APC 当 BOSS 时仍按 MOB 源定义的固定等级结算
		// HP，而同副本普通怪随副本等级走 —— 两者等级脱节，APC 的血量
		// （按 Common 标准 HP 换算出的管数）会远高于同场普通怪。
		// 现在敌方与友方 APC 都跟随本次副本等级；只有 NonCombat 的
		// 剧情/装饰对象保持原等级，避免影响非战斗演出。
		if rows[i].NonCombat {
			continue
		}
		rows[i].Level = byte(d.BasisLevel)
	}
}
