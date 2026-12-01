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
// 修复记录-20260923-副本换装切图.md 的第一次/第二次修复），调用方必须自行门禁。
//
// ★ 2026-12-01：N2 以 ActorServerID 为键；一旦广播包里的 id 不是**本连接
// 在 hub 中登记的 actorID**，客户端就会把我的新外观写到队友的 actor 上
// （实机症状：换装没落到自己身上，队员模型变成我的模型）。因此这里以
// w.peer.actorID 为唯一权威，并在错配时整批放弃广播；同时 basic 与 addition
// 成对下发——回城后 actor 被 N24 重建，只有 mode0 时装扮对象绑定不上。
func (w *worldSession) publishAppearanceToScene(event func(map[string]any)) {
	if w == nil || w.characters == nil || w.peer == nil || w.hub == nil || w.role.ID == 0 {
		return
	}
	// 会话归属守卫：绝不能用队友的 role/peer 拼自己的外观包。
	if w.peer.roleID != w.role.ID || w.peer.actorID == 0 || w.peer.actorID == 65535 {
		if event != nil {
			event(map[string]any{"kind": "appearance_scene_publish_rejected",
				"character_id": w.role.ID, "actor": w.peer.actorID, "peer_role": w.peer.roleID})
		}
		return
	}
	role := w.networkRole()
	if role.WireID != w.peer.actorID {
		if event != nil {
			event(map[string]any{"kind": "appearance_actor_id_mismatch",
				"character_id": w.role.ID, "actor": w.peer.actorID, "wire_id": role.WireID})
		}
		return
	}
	// 即便 networkRole 的回退分支拿到的是存档占位 id，也强制用 hub 登记的 actor id。
	role.WireID = w.peer.actorID
	basic, err := w.characters.EntryBasicProbeWithScores(role, w.characters.ChannelContext, w.equipScore, w.supportBonus)
	if err != nil {
		if event != nil {
			event(map[string]any{"kind": "appearance_scene_publish_error",
				"character_id": w.role.ID, "error": err.Error()})
		}
		return
	}
	// mode1 必须按换装后的角色重新生成：addition 里是带装扮槽位的对象绑定，
	// 沿用进场快照会让 B 端在新 mode0 之后立刻把旧装扮对象贴回来。
	// B 端 actor 上已有 ClearAvatar 实例（槽10 武器装扮），单包 mode1 会先挂旧
	// 图层后写新外观 ⇒ 技能动画双重错位。与本端换装同口径，先发省略装扮槽的
	// reset 让 48 槽核对循环卸载旧实例，再发全量 mode1 重建。
	reset, addition, ok, err := w.characters.AvatarReattachPackets(role, wornAvatarSlots(role.State, nil))
	if err == nil && !ok {
		addition, err = w.characters.EntryAddition(role)
	}
	if err != nil {
		if event != nil {
			event(map[string]any{"kind": "appearance_scene_addition_error",
				"character_id": w.role.ID, "error": err.Error()})
		}
		// 没拿到新 mode1 时仍把 mode0 与旧档案发布出去，至少和进场行为一致。
		others := w.hub.updatePeerInfo(w.peer, basic)
		_, stale := w.hub.presenceOf(w.peer)
		for _, peer := range others {
			if peer.send == nil || peer.send(0, 2, basic) != nil {
				continue
			}
			if len(stale) > 0 {
				peer.send(0, 2, stale)
			}
		}
		return
	}
	// 锁内同时替换 mode0/mode1，再取快照发给同场景玩家；回城后刚重建的
	// actor 必须同时收到两份档案，否则装扮对象没有绑定到新 actor。
	others := w.hub.updatePeerProfile(w.peer, basic, addition)
	_, addition = w.hub.presenceOf(w.peer)
	for _, peer := range others {
		if peer.send == nil {
			continue
		}
		if err := peer.send(0, 2, basic); err != nil {
			continue
		}
		if len(reset) > 0 {
			peer.send(0, 2, reset)
		}
		if len(addition) > 0 {
			peer.send(0, 2, addition)
		}
	}
	if event != nil {
		event(map[string]any{"kind": "appearance_scene_published",
			"character_id": w.role.ID, "actor": w.peer.actorID, "other_players": len(others)})
	}
}
