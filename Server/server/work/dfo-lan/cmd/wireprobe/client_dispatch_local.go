package main

import (
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
)

// dispatchLocalExtras 本地独立修复移植批：上游缺位的零散协议应答。
//
//   - CMD1499 SEARCH_GUILD_RANKING：官方应答是同 id 的 zlib 体+帧头压缩标志，
//     {u8 result, u8 page, u16 ?, u16 count, count×records}。本端无公会排行数据，
//     按本地裁定回 count=0 的空表（如实而非占位）；标志必须随 zlib 体置位，
//     否则客户端按原文解析 zlib 流崩 reader（live 20260926 实证）。
//   - CMD120 REQUEST_BLACKLIST：空体请求，答 {result=1, u16 count=0} 空黑名单。
//
// 注册在 dispatchFixtureResponse 之前（commandDispatch 尾部）。
func (client *gameConnection) dispatchLocalExtras(requestData *clientRequest) dispatchAction {
	if !client.bootstrapped || requestData.frame.Type != 1 {
		return dispatchNext
	}
	switch requestData.frame.ID {
	case 1499:
		if !requestData.verified {
			client.event(map[string]any{"kind": "guild_ranking_rejected", "reason": "payload decode failed"})
			return dispatchHandled
		}
		payload, err := protocol.ZlibCompress(protocol.GuildRankingList())
		if err != nil {
			client.event(map[string]any{"kind": "guild_ranking_rejected", "reason": err.Error()})
			return dispatchHandled
		}
		if err := client.output.sendCompressed(1, requestData.frame.ID, payload); err != nil {
			return dispatchClose
		}
		client.event(map[string]any{"kind": "guild_ranking_response", "id": requestData.frame.ID, "bytes": len(payload)})
		return dispatchHandled
	case 120:
		if !requestData.verified {
			client.event(map[string]any{"kind": "blacklist_query_rejected", "reason": "payload decode failed"})
			return dispatchHandled
		}
		payload, err := protocol.EmptyBlacklist(requestData.plaintext)
		if err != nil {
			client.event(map[string]any{"kind": "blacklist_query_rejected", "reason": err.Error()})
			return dispatchHandled
		}
		if err := client.output.send(1, requestData.frame.ID, payload); err != nil {
			return dispatchClose
		}
		client.event(map[string]any{"kind": "blacklist_query_response", "id": requestData.frame.ID})
		return dispatchHandled
	case 1759:
		if !requestData.verified {
			client.event(map[string]any{"kind": "return_system_rejected", "reason": "payload decode failed"})
			return dispatchHandled
		}
		plan, err := client.cmd1759Packets(requestData.plaintext)
		if err != nil {
			client.event(map[string]any{"kind": "return_system_refused", "reason": err.Error()})
			if err := client.output.send(1, requestData.frame.ID, protocol.ReturnSystemRefused(protocol.ReturnSystemRequest{})); err != nil {
				return dispatchClose
			}
			return dispatchHandled
		}
		if client.sendPlan(plan, client.logWorldResponseBody) != nil {
			return dispatchClose
		}
		return dispatchHandled
	case achievementCommand: // CMD409 ACHIEVEMENT_TRIGGER（只读权威值应答）
		if !requestData.verified {
			client.event(map[string]any{"kind": "achievement_trigger_rejected", "reason": "payload decode failed"})
			return dispatchHandled
		}
		plan, tracked, err := client.achievementTriggerPackets(requestData.plaintext)
		if err != nil {
			client.event(map[string]any{"kind": "achievement_trigger_refused", "id": requestData.frame.ID, "reason": err.Error()})
			if err := client.output.send(1, requestData.frame.ID, protocol.Refusal(4)); err != nil {
				return dispatchClose
			}
			return dispatchHandled
		}
		if client.sendPlan(plan, client.logWorldResponseBody) != nil {
			return dispatchClose
		}
		_ = tracked
		return dispatchHandled
	case 1983, 1984: // 成就书 / 声望查询
		if !requestData.verified {
			client.event(map[string]any{"kind": "achievement_book_rejected", "reason": "payload decode failed"})
			return dispatchHandled
		}
		var plan []outboundPacket
		var err error
		if requestData.frame.ID == 1983 {
			plan, err = client.achievementBookRequest(requestData.plaintext)
		} else {
			plan, err = client.reputationRequest(requestData.plaintext)
		}
		if err != nil {
			client.event(map[string]any{"kind": "achievement_book_refused", "id": requestData.frame.ID, "reason": err.Error()})
			return dispatchHandled
		}
		if client.sendPlan(plan, client.logWorldResponseBody) != nil {
			return dispatchClose
		}
		return dispatchHandled
	case 2023, 2024: // 怪物图鉴升级 / 组奖励领取
		if !requestData.verified {
			client.event(map[string]any{"kind": "monster_collection_rejected", "id": requestData.frame.ID, "reason": "payload decode failed"})
			return dispatchHandled
		}
		if client.worldState == nil {
			return dispatchNext
		}
		var plan []outboundPacket
		var err error
		if requestData.frame.ID == 2023 {
			plan, err = client.worldState.monsterCollectionUpgrade(client.gameStore, requestData.plaintext)
		} else {
			var awarder *inventory.Awarder
			if client.questService != nil {
				awarder = client.questService.Inventory
			}
			plan, err = client.worldState.monsterCollectionReward(client.gameStore, awarder, requestData.plaintext)
		}
		if err != nil {
			client.event(map[string]any{"kind": "monster_collection_refused", "id": requestData.frame.ID, "reason": err.Error()})
			return dispatchHandled
		}
		if client.sendPlan(plan, client.logWorldResponseBody) != nil {
			return dispatchClose
		}
		return dispatchHandled
	}
	// 本地 auxiliaryReply 批：gf115_20261006-165615 逐对取证的会话小应答
	// （PING/登录检查/活动横幅等），不拥有模拟器状态。上游已有真实业务
	// 实现的 id（1421/2420/782/680）不在这里，不会重复应答。
	if reply, ok := auxiliaryReply(requestData.frame.ID, requestData.plaintext); ok {
		if !requestData.verified {
			client.event(map[string]any{"kind": "aux_reply_rejected", "id": requestData.frame.ID, "reason": "payload decode failed"})
			return dispatchHandled
		}
		if err := client.output.send(1, requestData.frame.ID, reply); err != nil {
			return dispatchClose
		}
		client.event(map[string]any{"kind": "aux_reply", "id": requestData.frame.ID})
		return dispatchHandled
	}
	return dispatchNext
}
