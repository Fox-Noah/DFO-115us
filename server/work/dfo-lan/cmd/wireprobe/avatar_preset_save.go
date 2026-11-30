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
	Payload string   `json:"payload"` // base64 原始 230B
	Name    string   `json:"name,omitempty"`
	Items   []uint32 `json:"items,omitempty"` // 0..11 槽位的装扮模板，0=空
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
	ack, action := client.commitAvatarPreset(id, requestData.plaintext, requestData.frame.Raw)
	if action != dispatchNext {
		return action
	}
	if err := client.output.send(1, id, ack); err != nil {
		client.event(map[string]any{"kind": "avatar_preset_ack_error", "id": id, "error": err.Error()})
		return dispatchClose
	}
	// 客户端收到 ACK 会立即退出编辑态并重建预设格；如果此时没有新的
	// noti1585，它只能按登录时那份空模板重绘 —— 表现就是"保存成功但全空"。
	// 每次成功写入后主动重发一帧完整列表，把刚落库的页名/装扮回显给客户端。
	client.refreshAvatarPresetList()
	return dispatchHandled
}

// refreshAvatarPresetList 把当前角色存档里的预设页立即重发给客户端。
func (client *gameConnection) refreshAvatarPresetList() {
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
	list, err := protocol.AvatarPresetListWithItems(pages, names, items)
	if err != nil {
		client.event(map[string]any{"kind": "avatar_preset_list_build_error", "error": err.Error()})
		return
	}
	if err := client.output.send(1, 1585, list); err != nil {
		client.event(map[string]any{"kind": "avatar_preset_list_send_error", "error": err.Error()})
	}
}

// commitAvatarPreset 落库并返回 ACK 正文；action != dispatchNext 表示解析失败需关闭。
func (client *gameConnection) commitAvatarPreset(id uint16, p, raw []byte) ([]byte, dispatchAction) {
	switch id {
	case 2064:
		save, err := protocol.DecodeAvatarPresetSave(p)
		if err != nil {
			client.event(map[string]any{"kind": "avatar_preset_save_decode_error", "error": err.Error()})
			return protocol.AvatarPresetSaveSuccess(), dispatchNext
		}
		client.persistAvatarPresetRecord(save, raw)
		return protocol.AvatarPresetSaveSuccess(), dispatchNext
	case 1585:
		page, name, err := protocol.DecodeAvatarPresetRename(p)
		if err != nil {
			client.event(map[string]any{"kind": "avatar_preset_rename_decode_error", "error": err.Error()})
			return protocol.AvatarPresetRenameSuccess(page, ""), dispatchNext
		}
		client.persistAvatarPresetName(page, name, raw)
		return protocol.AvatarPresetRenameSuccess(page, name), dispatchNext
	case 1586:
		index, remove, ok := protocol.DecodeAvatarPresetSelect(p)
		if !ok {
			client.event(map[string]any{"kind": "avatar_preset_select_decode_error", "bytes": len(p)})
			return protocol.AvatarPresetSelectSuccess(0), dispatchNext
		}
		client.persistAvatarPresetSelected(index, remove, raw)
		return protocol.AvatarPresetSelectSuccess(index), dispatchNext
	case 1587:
		src, dst, err := protocol.DecodeAvatarPresetExchange(p)
		if err != nil {
			client.event(map[string]any{"kind": "avatar_preset_exchange_decode_error", "error": err.Error()})
			return protocol.AvatarPresetExchangeSuccess(0, 0), dispatchNext
		}
		client.persistAvatarPresetExchange(src, dst, raw)
		return protocol.AvatarPresetExchangeSuccess(src, dst), dispatchNext
	}
	return []byte{1}, dispatchNext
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

// wornAvatarTemplates 取当前穿戴的 12 个装扮槽模板号。
//
// cmd2064 的 230B 载荷里那 24 个 9B 组是客户端槽位对象的附加字段（+0x40/+0x49），
// 不是模板号；官方 noti1585 的 50B 记录要的模板号得从角色当前穿戴取。
// 槽号 0..11 与客户端 presetBtn_0..9 + 两个特殊槽一致。
func wornAvatarTemplates(state json.RawMessage) []uint32 {
	out := make([]uint32, protocol.OfficialAvatarPresetRecordsPerPage)
	bag, err := inventory.ReadBag(state)
	if err != nil {
		return out
	}
	for _, item := range bag.Worn {
		if item.Slot < uint16(len(out)) && item.Template != 0 {
			out[item.Slot] = item.Template
		}
	}
	return out
}

// persistAvatarPresetRecord 保存一页的 230B 原始载荷与当前穿戴模板。
func (client *gameConnection) persistAvatarPresetRecord(save protocol.AvatarPresetSave, raw []byte) {
	pageKey := fmt.Sprintf("%d", save.Page)
	encoded := base64.StdEncoding.EncodeToString(save.Payload)
	client.commitPresetState("save", client.presetEventKey("avatar-preset-save", raw),
		func(current database.Character) (json.RawMessage, error) {
			records, err := readAvatarPresetRecords(current.State)
			if err != nil {
				return nil, err
			}
			items := wornAvatarTemplates(current.State)
			rec := records[pageKey]
			rec.Payload = encoded
			rec.Items = items
			records[pageKey] = rec
			return writeAvatarPresetRecords(current.State, records)
		})
}

// persistAvatarPresetName 保存页名（改名）。
func (client *gameConnection) persistAvatarPresetName(page byte, name string, raw []byte) {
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
func (client *gameConnection) persistAvatarPresetSelected(index byte, remove bool, raw []byte) {
	page, _, _, _ := client.currentAvatarPresetPage()
	pageKey := fmt.Sprintf("%d", page)
	client.commitPresetState("select", client.presetEventKey("avatar-preset-select", raw),
		func(current database.Character) (json.RawMessage, error) {
			selected, err := readAvatarPresetSelected(current.State)
			if err != nil {
				return nil, err
			}
			selected[pageKey] = index
			return writeAvatarPresetSelected(current.State, selected)
		})
	if remove {
		client.event(map[string]any{"kind": "avatar_preset_delete_seen", "page": page, "index": index})
	}
}

// persistAvatarPresetExchange 保存换位意图（选中表记录源→目标，供回显参考）。
func (client *gameConnection) persistAvatarPresetExchange(src, dst byte, raw []byte) {
	page, _, _, _ := client.currentAvatarPresetPage()
	pageKey := fmt.Sprintf("%d", page)
	client.commitPresetState("exchange", client.presetEventKey("avatar-preset-exchange", raw),
		func(current database.Character) (json.RawMessage, error) {
			selected, err := readAvatarPresetSelected(current.State)
			if err != nil {
				return nil, err
			}
			if selected[pageKey] == src {
				selected[pageKey] = dst
			}
			return writeAvatarPresetSelected(current.State, selected)
		})
}

// currentAvatarPresetPage 取会话内当前页（默认 1）。
func (client *gameConnection) currentAvatarPresetPage() (byte, map[string]avatarPresetRecord, map[string]byte, error) {
	if client.worldState == nil {
		return 1, nil, nil, nil
	}
	records, err := readAvatarPresetRecords(client.worldState.role.State)
	if err != nil {
		return 1, nil, nil, err
	}
	selected, err := readAvatarPresetSelected(client.worldState.role.State)
	if err != nil {
		return 1, records, nil, err
	}
	return 1, records, selected, nil
}
