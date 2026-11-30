package main

// 换装后把新外观同步给同场景的其他玩家。
//
// 历史行为（bug）：CMD19 换装 / CMD1102 衣柜换装成功后，服务端只把 mode0
// 外观包（NOTI2）放进返回给**发起连接**的 outboundPacket plan，从不更新
// lanHub 里该角色的 peer.info，也不向同场景其他连接广播。于是其他玩家看到的
// 永远是进场时那份旧外观快照，只有换装者重选角色（重建 peer 并 announceSelf）
// 或重新进场才会刷新。
//
// 修复沿用 CMD2423 装备分数上报的既有范式（actor_combat_values.go）：
// EntryBasicProbeWithScores 生成含完整外观块的 N2 档案 → hub.updatePeerInfo
// 替换缓存 → 对每个同场景 peer.send(0, 2, basic)。
//
// ★ 只在城镇广播。副本内换装发 mode0 重建 actor 会卡住房间推进（见
// 修复记录-20260923-副本换装切图.md 的第二次修复），调用方必须自行门禁。
func (w *worldSession) publishAppearanceToScene(event func(map[string]any)) {
	if w == nil || w.characters == nil || w.peer == nil || w.hub == nil || w.role.ID == 0 {
		return
	}
	basic, err := w.characters.EntryBasicProbeWithScores(
		w.networkRole(), w.characters.ChannelContext, w.equipScore, w.supportBonus)
	if err != nil {
		if event != nil {
			event(map[string]any{"kind": "appearance_scene_publish_error",
				"character_id": w.role.ID, "error": err.Error()})
		}
		return
	}
	others := w.hub.updatePeerInfo(w.peer, basic)
	for _, peer := range others {
		if peer.send != nil {
			peer.send(0, 2, basic)
		}
	}
	if event != nil {
		event(map[string]any{"kind": "appearance_scene_published",
			"character_id": w.role.ID, "actor": w.peer.actorID, "other_players": len(others)})
	}
}
