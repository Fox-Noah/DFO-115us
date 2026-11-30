package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
)

// 装扮预设（Avatar Preset）C→S 保存/改名/选中/换位（2026-12-01）。
//
// 上游服务端只实现了 S→C 的 noti1585 列表（页签数）和扩展券 +1 页，
// 四个真正让"保存"闭环的 C→S 命令从未实现，客户端点保存时命令落到
// dispatchNext 被静默吞掉 ⇒ 玩家看到的就是"装扮预设无法保存"。
//
// opcode / 载荷 / ACK 全部由 DFO.exe 反汇编得到（详见
// internal/game/protocol/avatar_preset.go 头注），参考项目无现成修复。
//
// 存档采用角色状态顶层键（与 avatar_closet_* 同范式，不动 inventory）：
//
//	avatar_preset_records: { "<页索引>": { "payload": <base64 230B>, "name": <页名> } }
//	avatar_preset_selected: { "<页索引>": <选中的预设序号> }
//
// 记录字段语义未定案，payload 原样保存，不做逐字段重编码；登录回显仍用官方
// noti1585 模板（页名已在 noti1585 里，页名改名走这里落库后由登录帧回显）。
//
// ★ 所有 C→S 一律回成功 ACK，落库失败只记事件、绝不阻塞 ACK（ACK 是生命线）。
const avatarPresetSaveModel = "avatar-preset-save-v1"

type avatarPresetRecord struct {
	Payload    string   `json:"payload"` // base64 原始 230B
	Name       string   `json:"name,omitempty"`
	Items      []uint32 `json:"items,omitempty"` // 0..11 槽位的装扮模板，0=空
	Sources    []uint32 `json:"sources,omitempty"` // 0..11 槽的来源槽号，0xFFFFFFFF=空
	SourceKind []uint32 `json:"source_kind,omitempty"` // 0=穿戴槽，1=衣柜槽；老档缺省按衣柜处理
}

// readAvatarPresetRecords 读整张预设表（顶层键），缺失返回空表。
func readAvatarPresetRecords(state json.RawMessage) (map[string]avatarPresetRecord, error) {
	out := map[string]avatarPresetRecord{}
	var probe struct {
		Records json.RawMessage `json:"avatar_preset_records"`
	}
	if err := json.Unmarshal(state, &probe); err != nil {
		return nil, err
	}
	if len(probe.Records) > 0 {
		if err := json.Unmarshal(probe.Records, &out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// writeAvatarPresetRecords 把预设表写回角色存档顶层键（不动 inventory）。
func writeAvatarPresetRecords(state json.RawMessage, records map[string]avatarPresetRecord) (json.RawMessage, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(state, &root); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(records)
	if err != nil {
		return nil, err
	}
	root["avatar_preset_records"] = encoded
	return json.Marshal(root)
}

// readAvatarPresetSelected 读选中表，缺失返回空表。
func readAvatarPresetSelected(state json.RawMessage) (map[string]byte, error) {
	out := map[string]byte{}
	var probe struct {
		Selected json.RawMessage `json:"avatar_preset_selected"`
	}
	if err := json.Unmarshal(state, &probe); err != nil {
		return nil, err
	}
	if len(probe.Selected) > 0 {
		if err := json.Unmarshal(probe.Selected, &out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// writeAvatarPresetSelected 把选中表写回角色存档顶层键。
func writeAvatarPresetSelected(state json.RawMessage, selected map[string]byte) (json.RawMessage, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(state, &root); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(selected)
	if err != nil {
		return nil, err
	}
	root["avatar_preset_selected"] = encoded
	return json.Marshal(root)
}

// dispatchAvatarPreset 处理四条 C→S 命令。返回 dispatchHandled 表示已消费，
// 其余命令交回通用链。只在 type=1 / verified / 已选角时接管。
func (client *gameConnection) dispatchAvatarPreset(requestData *clientRequest) dispatchAction {
	if requestData.frame.Type != 1 || !requestData.verified || !client.bootstrapped ||
		client.worldState == nil || client.worldState.role.ID == 0 {
		return dispatchNext
	}
	id := requestData.frame.ID
	if id != 2064 && id != 1585 && id != 1586 && id != 1587 {
		return dispatchNext
	}
	// CMD1586 flag=0 是客户端点选预设格子/页签时发来的选中通知（反汇编
	// 0x1410bd480 / 0x1410ca380：15B 载荷 p[13]=页号、p[14]=0）；flag=1
	// 才是删除。先记会话当前页，随后 2064 保存 / 1585 改名都按它落库。
	if id == 1586 {
		if index, remove, ok := protocol.DecodeAvatarPresetSelect(requestData.plaintext); ok && !remove {
			client.avatarPresetCurrentPage = index
		}
	}
	ack, packets, action := client.commitAvatarPreset(id, requestData.plaintext, requestData.frame.Raw)
	if action != dispatchNext {
		return action
	}
	// 先把刚落库的预设列表以 noti1585（kind=0）推给客户端，再回 ACK。
	// 客户端的几个 preset C→S 回包 handler 在收到 ACK 后立即退出编辑态、按
	// 本地列表对象重绘格子；列表通知必须在 ACK 之前到达，否则重绘用的是
	// 登录时那份空模板，表现就是"保存成功但预设1全是空格子"，要重选角色
	// 拿到登录帧 noti1585 才正常。kind 必须是 0：kind=1 会被当成命令响应
	// 消费掉（改名 cmd1585 的 ACK 也是 1585），不会走列表 handler。
	// 即时列表必须保留用户正在编辑的页；固定回第 1 页会让改名 ACK 落到预设1。
	client.refreshAvatarPresetList(client.avatarPresetTargetPage(avatarPresetCommandPage(id, requestData.plaintext)))
	if err := client.output.send(1, id, ack); err != nil {
		client.event(map[string]any{"kind": "avatar_preset_ack_error", "id": id, "error": err.Error()})
		return dispatchClose
	}
	// 应用预设（1586 非删除）的换装帧：ACK 之后立刻下发，让角色模型跟着换。
	// 客户端 1586 回包 handler 只做本地 UI 刷新（0x143359170 → 0x1458dbc30
	// case 0x10），不会重建 actor；模型换装完全依赖服务端 noti13/14/2。
	if len(packets) > 0 {
		if e := client.sendPlan(packets, client.logWorldResponseBody); e != nil {
			client.event(map[string]any{"kind": "avatar_preset_apply_send_error", "id": id, "error": e.Error()})
			return dispatchClose
		}
	}
	return dispatchHandled
}

// avatarPresetCommandPage 取命令对应的 1 起页号，用于即时 noti1585 的当前页字段。
//
// ★ 2064/1585/1586/1587 载荷里的页号已经是 1 起（实机 p=1 表示"预设1"），
// 存档 key 与 noti1585 的页号同口径。之前一律 +1，导致玩家在预设1/3..10
// 保存或改名时都落到 records["2"]、回显也跳到预设2 —— 表现就是"只有预设2
// 被写"、"预设1莫名穿上背包装扮"。这里必须用载荷原值。
func avatarPresetCommandPage(id uint16, p []byte) byte {
	switch id {
	case 2064:
		if save, err := protocol.DecodeAvatarPresetSave(p); err == nil {
			return save.Page
		}
	case 1585:
		if page, _, err := protocol.DecodeAvatarPresetRename(p); err == nil {
			return page
		}
	case 1586:
		if index, _, ok := protocol.DecodeAvatarPresetSelect(p); ok {
			return index
		}
	case 1587:
		if src, _, err := protocol.DecodeAvatarPresetExchange(p); err == nil {
			return src
		}
	}
	return 1
}

// avatarPresetTargetPage 返回本次写操作真正要落的预设页（1 起）。
// CMD2064/1585 的载荷页号实机恒为 1，只有 CMD1586 选中通知能区分玩家
// 当前点的是哪一格；没收到过选中帧时回退到载荷页号，兼容老客户端。
func (client *gameConnection) avatarPresetTargetPage(fallback byte) byte {
	if client != nil && client.avatarPresetCurrentPage > 0 {
		return client.avatarPresetCurrentPage
	}
	if fallback == 0 {
		return 1
	}
	return fallback
}

// refreshAvatarPresetList 把当前角色存档里的预设页立即重发给客户端。
func (client *gameConnection) refreshAvatarPresetList(current byte) {
	if client == nil || client.worldState == nil || client.worldState.role.ID == 0 {
		return
	}
	state := client.worldState.role.State
	pages := protocol.DefaultAvatarPresetPages()
	if bag, err := inventory.ReadBag(state); err == nil && bag.AvatarPresetPages > 0 {
		pages = bag.AvatarPresetCount()
	}
	names := map[string]string{}
	items := map[string][]uint32{}
	if records, err := readAvatarPresetRecords(state); err == nil {
		for k, rec := range records {
			if rec.Name != "" {
				names[k] = rec.Name
			}
			if len(rec.Items) > 0 {
				items[k] = rec.Items
			}
		}
	}
	list, err := protocol.AvatarPresetListWithItemsOnPage(pages, names, items, current)
	if err != nil {
		client.event(map[string]any{"kind": "avatar_preset_list_build_error", "error": err.Error()})
		return
	}
	// kind=0 是通知（登录帧同款），客户端列表 handler 才会消费；kind=1 会
	// 被当成命令响应（改名 ACK 也是 opcode 1585）走掉，格子仍是空的。
	if err := client.sendPlan([]outboundPacket{{"avatar_preset_list", 0, 1585, list}}, client.logWorldResponseBody); err != nil {
		client.event(map[string]any{"kind": "avatar_preset_list_send_error", "error": err.Error()})
	}
}

// commitAvatarPreset 落库并返回 ACK 正文 + 需要立即下发的换装帧；
// action != dispatchNext 表示解析失败需关闭。
func (client *gameConnection) commitAvatarPreset(id uint16, p, raw []byte) ([]byte, []outboundPacket, dispatchAction) {
	switch id {
	case 2064:
		save, err := protocol.DecodeAvatarPresetSave(p)
		if err != nil {
			client.event(map[string]any{"kind": "avatar_preset_save_decode_error", "error": err.Error()})
			return protocol.AvatarPresetSaveSuccess(), nil, dispatchNext
		}
		// 保存目标页以客户端选中通知为准，不用载荷里恒为 1 的页号。
		save.Page = client.avatarPresetTargetPage(save.Page)
		client.persistAvatarPresetRecord(save, raw)
		return protocol.AvatarPresetSaveSuccess(), nil, dispatchNext
	case 1585:
		page, name, err := protocol.DecodeAvatarPresetRename(p)
		if err != nil {
			client.event(map[string]any{"kind": "avatar_preset_rename_decode_error", "error": err.Error()})
			return protocol.AvatarPresetRenameSuccess(page, ""), nil, dispatchNext
		}
		// 改名目标页同样以选中通知为准；ACK 也回这个页，让客户端把新名字
		// 写到玩家正在编辑的那一格，而不是载荷里恒为 1 的页。
		page = client.avatarPresetTargetPage(page)
		client.persistAvatarPresetName(uint16(page), name, raw)
		return protocol.AvatarPresetRenameSuccess(page, name), nil, dispatchNext
	case 1586:
		index, remove, ok := protocol.DecodeAvatarPresetSelect(p)
		if !ok {
			client.event(map[string]any{"kind": "avatar_preset_select_decode_error", "bytes": len(p)})
			return protocol.AvatarPresetSelectSuccess(0), nil, dispatchNext
		}
		if remove {
			client.persistAvatarPresetSelected(uint16(index), remove, raw)
			return protocol.AvatarPresetSelectSuccess(index), nil, dispatchNext
		}
		// 应用预设：index 与存档 key 同口径（1 起）。应用本身也等价于
		// 一次选中，后续保存/改名都跟着这一页走。
		client.avatarPresetCurrentPage = index
		packets := client.applyAvatarPreset(uint16(index), raw)
		return protocol.AvatarPresetSelectSuccess(index), packets, dispatchNext
	case 1587:
		src, dst, err := protocol.DecodeAvatarPresetExchange(p)
		if err != nil {
			client.event(map[string]any{"kind": "avatar_preset_exchange_decode_error", "error": err.Error()})
			return protocol.AvatarPresetExchangeSuccess(0, 0), nil, dispatchNext
		}
		client.persistAvatarPresetExchange(uint16(src), uint16(dst), raw)
		return protocol.AvatarPresetExchangeSuccess(src, dst), nil, dispatchNext
	}
	return []byte{1}, nil, dispatchNext
}

// applyAvatarPreset 把一页装扮预设"穿到身上"，并生成换装回包。
//
// ★ 为什么必须服务端换装（2026-12-01 反汇编 DFO.exe 钉死）：
//   cmd1586 回包 handler 0x143359170 成功后只调用 0x1458dbc30(..., 0x10, index)，
//   后者 0x1458a4330 仅把预设记录写进本地 UI 对象、刷新装扮栏窗口，**不发任何
//   C→S 装备移动包、也不重建 actor**。所以客户端表现就是"提示已穿戴、模型没换"，
//   只有重选角色重新进场拿到新的 noti2 才更新。真正的模型换装与 CMD1102 衣柜换装
//   同一条最后一公里：服务端改 bag.Worn + 下发 noti13/14/2（见 avatar_closet_change.go）。
//
// 存档口径：items 下标 0..11 是穿戴槽，值是模板号（0=空）。装扮实例优先从装扮栏
// （space 1）取完整行（保留染色/徽章/耐久），没有则用当前 Worn 里同槽同模板的行；
// 都没有就按模板造最小行。非装扮槽（武器/首饰/宠物等）原样保留。
func (client *gameConnection) applyAvatarPreset(page uint16, raw []byte) []outboundPacket {
	if client == nil || client.gameStore == nil || client.worldState == nil ||
		client.characters == nil || client.worldState.role.ID == 0 {
		return nil
	}
	role := client.worldState.role
	pageKey := fmt.Sprintf("%d", page)
	key := client.presetEventKey("avatar-preset-apply", raw)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var packets []outboundPacket
	saved, applied, err := client.gameStore.CommitCharacterEvent(ctx, role.AccountID, role.ID, role.ConfigVersion,
		key, avatarPresetSaveModel,
		func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			records, e := readAvatarPresetRecords(current.State)
			if e != nil {
				return nil, nil, e
			}
			rec, ok := records[pageKey]
			if !ok || len(rec.Items) == 0 {
				return nil, nil, fmt.Errorf("avatar preset %s has no saved items", pageKey)
			}
			state, changed, e := wearAvatarPresetItems(current.State, rec)
			if e != nil {
				return nil, nil, e
			}
			selected, e := readAvatarPresetSelected(current.State)
			if e != nil {
				return nil, nil, e
			}
			selected[pageKey] = byte(page)
			state, e = writeAvatarPresetSelected(state, selected)
			if e != nil {
				return nil, nil, e
			}
			packets, e = client.avatarPresetApplyPackets(state)
			if e != nil {
				return nil, nil, e
			}
			receipt, _ := json.Marshal(map[string]any{"kind": "apply", "page": pageKey, "changed": changed})
			return state, receipt, nil
		})
	if err != nil {
		client.event(map[string]any{"kind": "avatar_preset_apply_refused", "page": pageKey, "reason": err.Error()})
		return nil
	}
	if !applied {
		client.event(map[string]any{"kind": "avatar_preset_apply_replayed", "page": pageKey})
		return nil
	}
	if saved.ID != 0 {
		saved.WireID = role.WireID
		client.worldState.role = saved
	}
	client.event(map[string]any{"kind": "avatar_preset_apply_saved", "page": pageKey, "packets": len(packets)})
	// 城镇内广播新外观给同场景玩家（副本内不动，避免 mode0 重建卡房间推进）。
	if client.worldState.activeDungeon == nil {
		client.worldState.publishAppearanceToScene(client.event)
	}
	return packets
}

// wearAvatarPresetItems 把预设里选的 12 槽装扮写回 Worn。返回新 state 与实际替换槽数。
//
// ★ 保存时记录了来源容器：0=预设格里的穿戴装扮（Worn），1=衣柜未穿戴装扮
// （Special[1]）。应用时按同一容器、同一槽号取原件行，保留 avatar_options
// 染色/徽章、耐久、CloneSource；拿模板号造新行就是"又复制一套新的穿上"。
// 老存档没有 source_kind 时按衣柜处理，保持旧行为。
func wearAvatarPresetItems(state json.RawMessage, rec avatarPresetRecord) (json.RawMessage, int, error) {
	bag, err := inventory.ReadBag(state)
	if err != nil {
		return nil, 0, err
	}
	bar := bag.Special[protocol.AvatarContainerID]
	findBySlot := func(rows []inventory.BagEquipment, slot uint16, template uint32) (inventory.BagEquipment, bool) {
		for _, row := range rows {
			if row.Slot == slot && row.Template == template && row.Template != 0 {
				return row, true
			}
		}
		return inventory.BagEquipment{}, false
	}
	findByTemplate := func(rows []inventory.BagEquipment, template uint32) (inventory.BagEquipment, bool) {
		for _, row := range rows {
			if row.Template == template && row.Template != 0 {
				return row, true
			}
		}
		return inventory.BagEquipment{}, false
	}

	next := make([]inventory.BagEquipment, 0, len(bag.Worn))
	for _, row := range bag.Worn {
		if row.Slot >= uint16(protocol.AvatarClosetSlotsPerSet) {
			next = append(next, row) // 武器/首饰/宠物等原样保留
		}
	}
	changed := 0
	for slot, template := range rec.Items {
		if slot >= int(protocol.AvatarClosetSlotsPerSet) || template == 0 {
			continue
		}
		s := uint16(slot)
		kind := protocol.AvatarPresetSourceCloset
		if slot < len(rec.SourceKind) {
			kind = rec.SourceKind[slot]
		}
		primary := bar
		if kind == protocol.AvatarPresetSourceWorn {
			primary = bag.Worn
		}
		var row inventory.BagEquipment
		found := false
		if slot < len(rec.Sources) && rec.Sources[slot] != 0xFFFFFFFF && rec.Sources[slot] <= 0xFFFF {
			row, found = findBySlot(primary, uint16(rec.Sources[slot]), template)
			if !found {
				row, found = findBySlot(bar, uint16(rec.Sources[slot]), template)
			}
		}
		if !found && kind == protocol.AvatarPresetSourceWorn {
			row, found = findByTemplate(bag.Worn, template)
		}
		if !found {
			row, found = findByTemplate(bar, template)
		}
		if !found {
			continue // 原件已经不在：不造假件
		}
		row.Slot = s
		// 原件可能是衣柜 Group 0（未穿戴），穿到身上必须是 Group 1。
		row.Group = 1
		next = append(next, row)
		changed++
	}
	bag.Worn = next
	state, err = inventory.SaveBag(state, bag)
	return state, changed, err
}

// avatarPresetApplyPackets 生成应用预设后的回包：穿戴快照 + 装备槽位 + mode0 外观。
// 与 CMD19/CMD1102 换装同口径（client_dispatch_inventory.go / avatar_closet_change.go）。
func (client *gameConnection) avatarPresetApplyPackets(state json.RawMessage) ([]outboundPacket, error) {
	role := client.worldState.role
	role.State = state
	out := make([]outboundPacket, 0, 6)
	if worn, e := inventory.WornPayload(state); e == nil && len(worn) > 0 {
		out = append(out, outboundPacket{"avatar_preset_worn_restored", 0, 13, worn})
	}
	if slots, e := inventory.WornSpaceUpdate(state); e == nil && len(slots) > 0 {
		out = append(out, outboundPacket{"avatar_preset_equipment_slots", 0, 14, slots})
	}
	// mode0 重建 actor 会卡住副本房间推进（CMD45 后停止），与
	// shouldSendEquipmentAppearanceRebuild 同一门禁：副本内不发 mode0，
	// AppearanceProbe 留给 next town/entry refresh。
	if client.worldState.activeDungeon == nil {
		if visual, e := client.characters.AppearanceProbe(role, [2]byte{}); e == nil && len(visual) > 0 {
			out = append(out, outboundPacket{"avatar_preset_appearance", 0, 2, visual})
		}
	}
	// mode1 详情：装扮对象（槽10 武器装扮等 ClearAvatar）的 setter 只在这里
	// 调用，mode0 只写模型索引。两包口径：先省略变化的装扮槽卸载旧实例，
	// 再按新存档重建 —— 单包全量快照遇到已存在的 ClearAvatar 实例会先挂旧
	// 图层再写新外观，技能动画因此双重错位。用 networkRole 与进场 actor 同源。
	detailRole := client.worldState.networkRole()
	detailRole.State = state
	if slots := wornAvatarSlots(state, nil); len(slots) > 0 {
		if reset, addition, ok, e := client.characters.AvatarReattachPackets(detailRole, slots); ok && e == nil {
			out = append(out,
				outboundPacket{"avatar_preset_appearance_reset", 0, 2, reset},
				outboundPacket{"avatar_preset_appearance_detail", 0, 2, addition})
		} else if e == nil {
			if addition, e := client.characters.EntryAddition(detailRole); e == nil && len(addition) > 0 {
				out = append(out, outboundPacket{"avatar_preset_appearance_detail", 0, 2, addition})
			}
		}
	}
	// 两包 mode1 之后必须补非装扮槽：48 槽核对会清掉包里没列到的普通装备，
	// 城镇同样会中招（实机：应用预设后装备栏整片空白，直到手动穿脱一次）。
	// 与入场末帧、副本 Clone 重建同口径，放在所有 mode1 之后。
	if restore, e := inventory.NonAvatarWornSpaceUpdate(state); e == nil && len(restore) > 0 {
		out = append(out, outboundPacket{"avatar_preset_nonavatar_worn_restored", 0, 14, restore})
	}
	return out, nil
}

// presetEventKey 生成幂等键：会话 nonce + 帧摘要（与装备线同口径）。
func (client *gameConnection) presetEventKey(model string, raw []byte) string {
	sum := sha256.Sum256(raw)
	return fmt.Sprintf("%s:%x", model, sum)
}

// commitPresetState 走角色事件事务写入新的角色状态；失败只记事件。
func (client *gameConnection) commitPresetState(kind string, key string, apply func(database.Character) (json.RawMessage, error)) {
	role := client.worldState.role
	if client.gameStore == nil || role.ID == 0 || role.AccountID == 0 {
		// 客户端已经收到成功 ACK，这里若静默不落库，重登后预设就"消失"且
		// 日志没有线索。留一条明确的诊断事件（不是探针，只是既有事件流）。
		client.event(map[string]any{"kind": "avatar_preset_" + kind + "_not_persisted",
			"character_id": role.ID, "account_id": role.AccountID})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saved, _, err := client.gameStore.CommitCharacterEvent(ctx, role.AccountID, role.ID, role.ConfigVersion,
		key, avatarPresetSaveModel,
		func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			state, e := apply(current)
			if e != nil {
				return nil, nil, e
			}
			receipt, _ := json.Marshal(map[string]any{"kind": kind})
			return state, receipt, nil
		})
	if err != nil {
		client.event(map[string]any{"kind": "avatar_preset_" + kind + "_error", "error": err.Error()})
		return
	}
	// 刷新会话内角色状态，避免同一会话连改两次被事件层当重发吞掉。
	if saved.ID != 0 {
		saved.WireID = role.WireID
		client.worldState.role = saved
	}
	client.event(map[string]any{"kind": "avatar_preset_" + kind + "_saved"})
}

// persistAvatarPresetRecord 保存一个预设的 230B 原始载荷与窗口里选中的装扮。
//
// ★ save.Page 是客户端 0 起预设号，存档 key 与 noti1585 都是 1 起，必须 +1。
// 装扮来源是 2064 载荷里每个预设格记录的（容器类型, 槽号）：0=穿戴槽 Worn，
// 1=衣柜槽 Special[1]。预设格里从身上登记的就取穿戴槽，从衣柜拖进去的才取
// 衣柜；二者不能混用，否则会把未穿戴的背包装扮写进预设。
func (client *gameConnection) persistAvatarPresetRecord(save protocol.AvatarPresetSave, raw []byte) {
	pageKey := fmt.Sprintf("%d", save.Page)
	encoded := base64.StdEncoding.EncodeToString(save.Payload)
	client.commitPresetState("save", client.presetEventKey("avatar-preset-save", raw),
		func(current database.Character) (json.RawMessage, error) {
			records, err := readAvatarPresetRecords(current.State)
			if err != nil {
				return nil, err
			}
			items, sources, kinds := presetItemsFromSources(current.State, save.Sources, save.SourceKind)
			rec := records[pageKey]
			rec.Payload = encoded
			rec.Items = items
			rec.Sources = sources
			rec.SourceKind = kinds
			records[pageKey] = rec
			return writeAvatarPresetRecords(current.State, records)
		})
}

// presetItemsFromSources 把 2064 载荷里的来源槽映射成模板号。
// sourceKind=0 表示预设格里放的是当前穿戴装扮，去 Worn 按槽号取；
// sourceKind=1 才去衣柜 Special[1]。取不到时该槽留 0，不造新行。
func presetItemsFromSources(state json.RawMessage, sources, kinds []uint32) ([]uint32, []uint32, []uint32) {
	items := make([]uint32, protocol.OfficialAvatarPresetRecordsPerPage)
	kept := make([]uint32, protocol.OfficialAvatarPresetRecordsPerPage)
	keptKind := make([]uint32, protocol.OfficialAvatarPresetRecordsPerPage)
	for j := range kept {
		kept[j] = 0xFFFFFFFF
		keptKind[j] = protocol.AvatarPresetSourceCloset
	}
	bag, err := inventory.ReadBag(state)
	if err != nil {
		return items, kept, keptKind
	}
	for j, src := range sources {
		if j >= len(items) || src == 0xFFFFFFFF || src > 0xFFFF {
			continue
		}
		kind := protocol.AvatarPresetSourceCloset
		if j < len(kinds) {
			kind = kinds[j]
		}
		rows := bag.Special[protocol.AvatarContainerID]
		if kind == protocol.AvatarPresetSourceWorn {
			rows = bag.Worn
		}
		for _, row := range rows {
			if uint32(row.Slot) == src && row.Template != 0 {
				items[j] = row.Template
				kept[j] = src
				keptKind[j] = kind
				break
			}
		}
	}
	return items, kept, keptKind
}

// persistAvatarPresetName 保存页名（改名）。
func (client *gameConnection) persistAvatarPresetName(page uint16, name string, raw []byte) {
	pageKey := fmt.Sprintf("%d", page)
	client.commitPresetState("rename", client.presetEventKey("avatar-preset-rename", raw),
		func(current database.Character) (json.RawMessage, error) {
			records, err := readAvatarPresetRecords(current.State)
			if err != nil {
				return nil, err
			}
			rec := records[pageKey]
			rec.Name = name
			records[pageKey] = rec
			return writeAvatarPresetRecords(current.State, records)
		})
}

// persistAvatarPresetSelected 保存选中序号。删除标志当前只记事件：删除需要
// 重建整张表，字段语义未定案，贸然删会把别的预设一起弄丢。
func (client *gameConnection) persistAvatarPresetSelected(index uint16, remove bool, raw []byte) {
	client.commitPresetState("select", client.presetEventKey("avatar-preset-select", raw),
		func(current database.Character) (json.RawMessage, error) {
			selected, err := readAvatarPresetSelected(current.State)
			if err != nil {
				return nil, err
			}
			selected[fmt.Sprintf("%d", index)] = byte(index)
			return writeAvatarPresetSelected(current.State, selected)
		})
	if remove {
		client.event(map[string]any{"kind": "avatar_preset_delete_seen", "page": index, "index": index})
	}
}

// persistAvatarPresetExchange 交换两个预设的记录（src/dst 已是 1 起存档 key）。
func (client *gameConnection) persistAvatarPresetExchange(src, dst uint16, raw []byte) {
	client.commitPresetState("exchange", client.presetEventKey("avatar-preset-exchange", raw),
		func(current database.Character) (json.RawMessage, error) {
			records, err := readAvatarPresetRecords(current.State)
			if err != nil {
				return nil, err
			}
			srcKey, dstKey := fmt.Sprintf("%d", src), fmt.Sprintf("%d", dst)
			a, hasA := records[srcKey]
			b, hasB := records[dstKey]
			if hasA {
				records[dstKey] = a
			} else {
				delete(records, dstKey)
			}
			if hasB {
				records[srcKey] = b
			} else {
				delete(records, srcKey)
			}
			return writeAvatarPresetRecords(current.State, records)
		})
}
