package main

import (
	"encoding/binary"
)

// CMD2423 UPDATE_NEW_COMBAT_VALUE 的正文是角色实体 +83920/+83928 两个 u64：
// 面板「装备分数」与「支援兵加成」。客户端组队申请弹窗并不重新算这两格，
// 而是从对方的 N2 basic（fixed160 +0x90/+0x98）读，再由 NOTI7 抄进 [24:40]。
// 服务端必须在收到上报后写回自己的档案并重新发布给同场景用户，否则弹窗恒为 0。
func (w *worldSession) observeCombatValues(body []byte, event func(map[string]any)) {
	if w == nil || len(body) != 16 {
		return
	}
	equip := binary.LittleEndian.Uint64(body)
	support := binary.LittleEndian.Uint64(body[8:])
	if equip == w.equipScore && support == w.supportBonus {
		return
	}
	w.equipScore, w.supportBonus = equip, support
	if w.characters == nil || w.peer == nil || w.hub == nil || w.role.ID == 0 {
		return
	}
	basic, err := w.characters.EntryBasicProbeWithScores(w.networkRole(), w.characters.ChannelContext, equip, support)
	if err != nil {
		if event != nil {
			event(map[string]any{"kind": "combat_values_basic_error", "character_id": w.role.ID, "error": err.Error()})
		}
		return
	}
	for _, peer := range w.hub.updatePeerInfo(w.peer, basic) {
		if peer.send != nil {
			peer.send(0, 2, basic)
		}
	}
	if event != nil {
		event(map[string]any{"kind": "combat_values_published", "character_id": w.role.ID, "equip_score": equip, "support_bonus": support})
	}
}

func (client *gameConnection) dispatchActorCombatValues(q *clientRequest) dispatchAction {
	if q.frame.Type != 1 || q.frame.ID != 2423 || !q.verified || !client.bootstrapped ||
		client.worldState == nil || len(q.plaintext) != 16 {
		return dispatchNext
	}
	client.worldState.observeCombatValues(q.plaintext, client.event)
	return dispatchNext
}
