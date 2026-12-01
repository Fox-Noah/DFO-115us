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
	Items      []uint32 `json:"items,omitempty"`       // 0..11 槽位的装扮模板，0=空
	Sources    []uint32 `json:"sources,omitempty"`     // 0..11 槽的来源槽号，0xFFFFFFFF=空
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
	// 页号一律以命令载荷为准。旧客户端 2064/1585 的页号恒为 1；打过
	// DNFLua 预设补丁的客户端会在发包前把真实页号写回同一字段。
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
	page := avatarPresetCommandPage(id, requestData.plaintext)
	// ★ noti1585 的 current 字段既决定当前页签，也是客户端"当前穿戴预设"的
	// 标记。保存（2064）只改编辑内容，不能把穿戴标记改成正在编辑的页，否则
	// 玩家只点了保存，界面却显示他穿戴了那一页（身上其实没换）。改名/穿戴/
	// 换位仍按命令页回显，保证 ACK 的页对象匹配与改名即时刷新不受影响。
	listCurrent := page
	if id == 2064 && client.worldState != nil && client.worldState.role.ID != 0 {
		listCurrent = client.avatarPresetWornPage(client.worldState.role.State)
	}
	client.refreshAvatarPresetList(listCurrent)
	if err := client.output.send(1, id, ack); err != nil {
		client.event(map[string]any{"kind": "avatar_preset_ack_error", "id": id, "error": err.Error()})
		return dispatchClose
	}
	// 改名 ACK handler（0x143358c90）只把新名字写进它按页号匹配到的页对象，
	// 并刷新 UI 属性 0xf（当前页）；noti1585 也会写同一个属性。连续几帧 current
	// 相同时 setter 认为没变化，不触发页名文本重绘——表现就是"改名后要切页再
	// 切回来才看到"。ACK 后先发一帧 current=0 强制把属性清掉，再发正常 current，
	// 形成一次真实的页切换，让新名字立刻显示。只对改名这样做。
	if id == 1585 {
		client.invalidateAvatarPresetListSelection()
		client.refreshAvatarPresetList(page)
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

// avatarPresetWornPage 读当前实际穿戴的预设页。穿戴预设时由 applyAvatarPreset
// 落库到 avatar_preset_selected；没穿戴过（或老档）回 1，与登录帧一致。
func (client *gameConnection) avatarPresetWornPage(state json.RawMessage) byte {
	selected, err := readAvatarPresetSelected(state)
	if err == nil {
		for _, page := range selected {
			if page > 0 {
				return page
			}
		}
	}
	return 1
}

// refreshAvatarPresetList 把当前角色存档里的预设页立即重发给客户端。
func (client *gameConnection) refreshAvatarPresetList(current byte) {
	client.sendAvatarPresetList(current, false)
}

// invalidateAvatarPresetListSelection 发一帧 current=0 的 noti1585，仅用于强制
// 客户端把当前页属性从真实页号改成 0，给紧接着的正常帧制造一次属性变化。
func (client *gameConnection) invalidateAvatarPresetListSelection() {
	client.sendAvatarPresetList(0, true)
}

func (client *gameConnection) sendAvatarPresetList(current byte, allowNoSelection bool) {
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
	sources := map[string][]uint32{}
	kinds := map[string][]uint32{}
	if records, err := readAvatarPresetRecords(state); err == nil {
		for k, rec := range records {
			if rec.Name != "" {
				names[k] = rec.Name
			}
			if len(rec.Items) > 0 {
				items[k] = rec.Items
				sources[k] = rec.Sources
				kinds[k] = rec.SourceKind
			}
		}
	}
	var list []byte
	var err error
	if allowNoSelection {
		list, err = protocol.AvatarPresetListWithDetailsNoSelection(pages, names, items, sources, kinds)
	} else {
		list, err = protocol.AvatarPresetListWithDetailsOnPage(pages, names, items, sources, kinds, current)
	}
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
		// 页号直接取载荷：DNFLua 预设补丁会在发包前写回真实页号。
		client.persistAvatarPresetRecord(save, raw)
		return protocol.AvatarPresetSaveSuccess(), nil, dispatchNext
	case 1585:
		page, name, err := protocol.DecodeAvatarPresetRename(p)
		if err != nil {
			client.event(map[string]any{"kind": "avatar_preset_rename_decode_error", "error": err.Error()})
			return protocol.AvatarPresetRenameSuccess(page, ""), nil, dispatchNext
		}
		// ACK 回载荷里的页号，让客户端把新名字写到玩家正在编辑的格子。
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
		// 应用预设：index 与存档 key 同口径（1 起）。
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
//
//	cmd1586 回包 handler 0x143359170 成功后只调用 0x1458dbc30(..., 0x10, index)，
//	后者 0x1458a4330 仅把预设记录写进本地 UI 对象、刷新装扮栏窗口，**不发任何
//	C→S 装备移动包、也不重建 actor**。所以客户端表现就是"提示已穿戴、模型没换"，
//	只有重选角色重新进场拿到新的 noti2 才更新。真正的模型换装与 CMD1102 衣柜换装
//	同一条最后一公里：服务端改 bag.Worn + 下发 noti13/14/2（见 avatar_closet_change.go）。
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
			// 这个表只记录"当前穿戴的预设页"，不能累积每次穿戴的页号，
			// 否则 avatarPresetWornPage 从 map 里取到的是先前穿过的旧页。
			selected = map[string]byte{}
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

// wearAvatarPresetItems 把预设里选的 12 槽装扮"搬"回 Worn，返回新 state 与实际替换槽数。
//
// ★ 这不是复制外观：保存时记录了来源槽/容器，应用时找到的必须是玩家背包里那一行
// 原物（保留 avatar_options 染色/徽章、耐久、CloneSource），并从原容器里移走。
// 之前只把行 append 进 Worn、没有从 Special[1] 删除，客户端于是同时持有
// "背包里的原件"和"穿戴栏里的新件"——表现就是脱下来的头部 A 再穿预设后
// 变出第二件，反复穿戴背包越来越多。现在按 CMD19 的语义做整槽置换：
//   - 来源在装扮栏(Special[1])：删该行，原槽优先接收换下来的旧穿戴件；
//   - 来源已在 Worn：只在 Worn 内移动；目标槽旧件进装扮栏空槽；
//   - 预设未覆盖到的旧穿戴装扮一律回收到装扮栏空槽，绝不凭空销毁；
//   - 装扮栏满时宁可把旧件留在 Worn，也不删除玩家资产。
func wearAvatarPresetItems(state json.RawMessage, rec avatarPresetRecord) (json.RawMessage, int, error) {
	bag, err := inventory.ReadBag(state)
	if err != nil {
		return nil, 0, err
	}
	const anySlot uint16 = 0xFFFF
	barRows := append([]inventory.BagEquipment(nil), bag.Special[protocol.AvatarContainerID]...)
	wornRows := append([]inventory.BagEquipment(nil), bag.Worn...)
	barUsed := make([]bool, len(barRows))
	wornUsed := make([]bool, len(wornRows))
	occupiedBar := make(map[uint16]bool, len(barRows))
	for _, row := range barRows {
		occupiedBar[row.Slot] = true
	}
	barAdds := make([]inventory.BagEquipment, 0, protocol.AvatarClosetSlotsPerSet)
	capacity := protocol.AvatarInventorySlots(bag.AvatarExpansion)

	addToBar := func(row inventory.BagEquipment, preferred uint16) bool {
		if row.Template == 0 {
			return false
		}
		slot := anySlot
		if preferred < capacity && !occupiedBar[preferred] {
			slot = preferred
		} else {
			for s := uint16(0); s < capacity; s++ {
				if !occupiedBar[s] {
					slot = s
					break
				}
			}
		}
		if slot == anySlot {
			return false
		}
		row.Slot = slot
		row.Group = 0 // Special[1] 里的行一律是未穿戴组
		occupiedBar[slot] = true
		barAdds = append(barAdds, row)
		return true
	}
	findRow := func(rows []inventory.BagEquipment, used []bool, slot uint16, template uint32) (int, bool) {
		if template == 0 {
			return 0, false
		}
		for i, row := range rows {
			if used[i] || row.Template != template {
				continue
			}
			if slot == anySlot || row.Slot == slot {
				return i, true
			}
		}
		return 0, false
	}
	// 目标槽原有的穿戴件回收到装扮栏；preferred 是来源行刚腾空的栏槽。
	recycleWornSlot := func(slot uint16, preferred uint16) {
		for i, row := range wornRows {
			if wornUsed[i] || row.Slot != slot || row.Slot >= uint16(protocol.AvatarClosetSlotsPerSet) {
				continue
			}
			wornUsed[i] = true
			if !addToBar(row, preferred) {
				wornUsed[i] = false // 栏满：保持穿戴，绝不丢件
			}
		}
	}

	nextWorn := make([]inventory.BagEquipment, 0, len(wornRows))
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
		srcSlot := anySlot
		if slot < len(rec.Sources) && rec.Sources[slot] != 0xFFFFFFFF && rec.Sources[slot] <= 0xFFFF {
			srcSlot = uint16(rec.Sources[slot])
		}

		var row inventory.BagEquipment
		index := 0
		fromBar := false
		found := false
		// 先按保存时的容器/槽号找原件；脱下来之后槽号可能变了，再按模板兜底。
		if srcSlot != anySlot {
			if kind == protocol.AvatarPresetSourceWorn {
				if index, found = findRow(wornRows, wornUsed, srcSlot, template); !found {
					if index, found = findRow(barRows, barUsed, srcSlot, template); found {
						fromBar = true
					}
				}
			} else {
				if index, found = findRow(barRows, barUsed, srcSlot, template); found {
					fromBar = true
				} else {
					index, found = findRow(wornRows, wornUsed, srcSlot, template)
				}
			}
		}
		if !found && kind == protocol.AvatarPresetSourceWorn {
			index, found = findRow(wornRows, wornUsed, anySlot, template)
		}
		if !found {
			if index, found = findRow(barRows, barUsed, anySlot, template); found {
				fromBar = true
			}
		}
		if !found {
			continue // 原件已经不在：不造假件
		}

		preferred := anySlot
		if fromBar {
			preferred = barRows[index].Slot
			barUsed[index] = true
			delete(occupiedBar, preferred)
			row = barRows[index]
		} else {
			wornUsed[index] = true
			row = wornRows[index]
		}
		recycleWornSlot(s, preferred)
		row.Slot = s
		// 装扮栏里的行是 Group 0；穿到身上时普通时装必须改成外观组 1。
		// 克隆外观带 CloneSource，仍留在底层组 0，避免破坏Clone共存语义。
		if row.CloneSource != nil {
			row.Group = 0
		} else {
			row.Group = 1
		}
		nextWorn = append(nextWorn, row)
		changed++
	}

	// 没被预设选中的旧穿戴件回收到装扮栏；非装扮槽（武器/首饰/宠物等）原样保留。
	for i, row := range wornRows {
		if wornUsed[i] {
			continue
		}
		if row.Slot < uint16(protocol.AvatarClosetSlotsPerSet) && row.Template != 0 {
			if addToBar(row, anySlot) {
				continue
			}
		}
		nextWorn = append(nextWorn, row)
	}
	nextBar := make([]inventory.BagEquipment, 0, len(barRows)+len(barAdds))
	for i, row := range barRows {
		if !barUsed[i] {
			nextBar = append(nextBar, row)
		}
	}
	nextBar = append(nextBar, barAdds...)
	bag.Worn = nextWorn
	if bag.Special == nil {
		bag.Special = map[byte][]inventory.BagEquipment{}
	}
	bag.Special[protocol.AvatarContainerID] = nextBar
	state, err = inventory.SaveBag(state, bag)
	return state, changed, err
}

// avatarPresetApplyPackets 生成应用预设后的回包：穿戴快照 + 装备槽位 + mode0 外观。
// 与 CMD19/CMD1102 换装同口径（client_dispatch_inventory.go / avatar_closet_change.go）。
func (client *gameConnection) avatarPresetApplyPackets(state json.RawMessage) ([]outboundPacket, error) {
	role := client.worldState.role
	role.State = state
	out := make([]outboundPacket, 0, 7)
	// 先把应用预设后的装扮栏整体快照推下去：被预设取走的原件必须从栏里消失，
	// 换下来的旧穿戴件要出现在栏里。少这一帧，客户端会同时保留原件和穿戴副本，
	// 表现就是"穿预设凭空多了一件"。走 avatarBarRestorePayload 而不是裸
	// Special[1]，避免把已寄存进衣柜的行重新塞回背包。
	if bar, e := avatarBarRestorePayload(state); e == nil && len(bar) > 0 {
		out = append(out, outboundPacket{"avatar_preset_avatar_bar_restored", 0, 13, bar})
	}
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
			// 客户端重建预设页时会清空槽位对象的来源字段，2064 载荷常常只带
			// 本次新增的那一格；反过来穿戴别的预设后，槽位对象又会残留 Worn
			// 来源。两者都会让老槽位存进错误的装扮。以旧记录的模板为准统一
			// 重建来源（模板是装扮身份，来源槽会随穿戴而失效）。整页清空时
			// 不复活旧条目，保留玩家的清空操作。
			reconcilePresetSources(current.State, rec, items, sources, kinds, save.Cleared)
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
//
// ★ 这份结果只对"新增槽"（旧记录该槽为空）有效：玩家刚放进去的装扮，
// 载荷来源就是它当前的位置。历史槽由 reconcilePresetSources 用旧记录模板
// 覆盖，不采信载荷槽号 —— 背包格子位置会变，模板号才是装扮身份。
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

// reconcilePresetSources 把 2064 载荷与旧记录对齐成"装扮身份优先"的预设。
//
// ★ 装扮身份 = 模板号，不是背包格子位置（2026-12-01 用户确认）：
//
//	背包里没有稳定的实例 UID，装扮可能被移动到任意格子、被别的装扮顶替。
//	2064 载荷只带"来源容器 + 槽号"，服务端若按槽号去背包取模板，格子一换
//	装扮就存错 —— 玩家把装扮栏第 18 格的头部 A 换成头部 B 后保存预设，
//	预设就变成了头部 B，这不是玩家想要的。
//
//	正确口径：预设槽里"原本那件装扮"由旧记录的模板号固定（它是身份），
//	每次保存只按模板号在当前 Worn / 装扮栏里重新定位它的位置。位置变了
//	能找到 → 更新来源；找不到（装扮真没了）→ 保留模板、来源置空，预览仍
//	显示那件装扮，穿戴时按模板兜底找，找不到就跳过，绝不拿别的装扮顶替。
//
// 新增槽（旧记录该槽为空）才采信载荷里的来源；玩家明确移除的槽（cleared）
// 保持空；整页清空时不复活旧条目。
//
// ★ 玩家在预设界面**直接替换**装扮时，预览模板与页记录不一致，客户端 hook
// 不回填旧来源，载荷来源变成新装扮的位置（与旧记录来源不同）。用这个差异
// 区分"背包格子被换"（来源不变，保持旧模板）和"玩家主动替换"（来源变了，
// 采信载荷新模板），两种操作都能正确保存。
func reconcilePresetSources(state json.RawMessage, old avatarPresetRecord,
	items, sources, kinds []uint32, cleared []bool) {
	if len(items) == 0 {
		return
	}
	// 1. 历史槽以旧记录模板为身份，来源交给第 3 步按模板重新定位。
	//    新增槽保留 presetItemsFromSources 从载荷取到的模板与来源。
	for slot, oldTemplate := range old.Items {
		if slot >= len(items) || oldTemplate == 0 {
			continue // 新增槽：采信载荷取到的模板/来源
		}
		if slot < len(cleared) && cleared[slot] {
			items[slot] = 0 // 玩家主动移除：保持空，不能用旧记录复活
			if slot < len(sources) {
				sources[slot] = 0xFFFFFFFF
			}
			continue
		}
		// ★ 区分"背包格子被换"与"玩家在预设界面直接替换"：
		//   - 客户端 hook 只在预览模板与页记录模板一致时回填旧记录来源。
		//     玩家只是把装扮栏某格换成别的装扮、没动预设界面 → 模板一致 →
		//     2064 载荷带的仍是旧记录来源 → 保持旧模板（装扮身份不变）。
		//   - 玩家在预设界面把皮肤 A 换成 B → 模板不一致 → hook 不回填 →
		//     载荷来源变成 B 所在的位置，与旧记录来源不同 → 采信载荷新模板。
		// 实测直接替换时 slot8 来源从 0x34 变 0x1f/0x1e，判据成立。
		loadSource := uint32(0xFFFFFFFF)
		if slot < len(sources) {
			loadSource = sources[slot]
		}
		oldSource := uint32(0xFFFFFFFF)
		if slot < len(old.Sources) {
			oldSource = old.Sources[slot]
		}
		if loadSource != 0xFFFFFFFF && oldSource != 0xFFFFFFFF && loadSource != oldSource {
			// 玩家主动替换：items[slot] 已是 presetItemsFromSources 从载荷
			// 新来源取到的模板，保留它，不做旧模板覆盖。
			continue
		}
		items[slot] = oldTemplate
		if slot < len(sources) {
			sources[slot] = 0xFFFFFFFF
		}
		if slot < len(kinds) {
			kinds[slot] = protocol.AvatarPresetSourceCloset
		}
	}
	// 2. 整页清空（没有任何装扮）时不复活旧条目，尊重玩家清空操作。
	hasAny := false
	for _, item := range items {
		if item != 0 {
			hasAny = true
			break
		}
	}
	if !hasAny {
		return
	}
	// 3. 按模板号在当前 Worn / 装扮栏里重新定位来源（不按格子位置）。
	bag, err := inventory.ReadBag(state)
	if err != nil {
		return
	}
	containers := []struct {
		rows []inventory.BagEquipment
		kind uint32
	}{
		{bag.Special[protocol.AvatarContainerID], protocol.AvatarPresetSourceCloset},
		{bag.Worn, protocol.AvatarPresetSourceWorn},
	}
	for slot, template := range items {
		if template == 0 || slot >= len(sources) || sources[slot] != 0xFFFFFFFF {
			continue // 新增槽已有载荷来源；空槽不用找
		}
		for _, container := range containers {
			for _, row := range container.rows {
				if row.Template != template {
					continue
				}
				sources[slot] = uint32(row.Slot)
				if slot < len(kinds) {
					kinds[slot] = container.kind
				}
				break
			}
			if sources[slot] != 0xFFFFFFFF {
				break
			}
		}
	}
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
