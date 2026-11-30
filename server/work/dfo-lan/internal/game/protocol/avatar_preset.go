package protocol

import (
	"encoding/binary"
	"fmt"
)

// —— Avatar Preset（装扮预设 / ENUM_NOTIPACKET_AVATAR_PRESET_LIST, noti 1585）——
//
// 读包序列由反汇编客户端 handler（DFO.exe 0x14335A230，地址取自
// analysis/dumps/skin-noti/df7-registrar-table.json）得到：
//
//	ReadU8  -> 当前页索引（1 起）    官方 01
//	ReadU8  -> 页数                  官方 01
//	每页 {
//	  ReadU8               -> 页状态，官方 01
//	  ReadString(max 0x100)-> 页名（u32 长度 + 原始字节），官方 "New Presets"
//	  ReadU8               -> 本页条目数，官方 12
//	  每条目 50 字节 {
//	    u8  序号            官方 0..11
//	    u32 u32 u16 u16 u32
//	    30 字节             （官方样本全 0，内容未逆清）
//	    u16
//	    u8
//	  }
//	}
//	ReadU8 -> 弹窗标志：非 0 时客户端弹 UI2875 并显示 dstr 0x605AE13（0x14335a6eb）
//
// ★ "栏位"是**页**，不是条目：
//   - 编辑窗 `ui/inventory/avatarpresetedit/main.xui` 里 `preset_btn_slot.xui` 实例
//     **恰好 10 个**、静态 ID `presetBtn_0..presetBtn_9`，另有 `ID="STR:tab"` 以及
//     `preset_name` / `preset_name_change_btn`（页能改名 ⇒ 页是有名字的容器）。
//   - handler 收尾把**第 1 字节**写进 UI 属性 0x0F，并拿它与页对象数组逐个比对
//     （0x14335a7c0 `cmp dword [r9], r10d`，步长 0x38）⇒ 第 1 字节 = 当前页索引。
//     ⇒ 官方那 12 条是"每页条目数"，与 10 个按钮对不上；**页签数量由第 2 字节决定**。
//
// 官方帧 = 2 + (1+4+11+1+12*50) + 5 = 624，见 avatar_preset_test.go 的金标准。
const (
	// AvatarPresetPageName 是官方默认页名。
	AvatarPresetPageName = "New Presets"

	// OfficialAvatarPresetPages 是官方默认帧的**页数**（页签数）。
	OfficialAvatarPresetPages byte = 1

	// OfficialAvatarPresetRecordsPerPage 是官方默认帧里每页的条目数（12）。
	// 它与编辑窗那 10 个按钮对不上，语义未逆清，按官方原样转发、不参与解锁。
	OfficialAvatarPresetRecordsPerPage byte = 12

	// MaxAvatarPresetPages 是服务端允许下发的页数上限。客户端真实上限未逆清，
	// 先收口到一个有限值，避免存档被改坏时发出越界包。
	MaxAvatarPresetPages byte = 20

	avatarPresetRecordSize  = 50
	avatarPresetListTrailer = 5
)

// DefaultAvatarPresetPages 是存档里没有 AvatarPresetSlots 时下发的页数（1）。
func DefaultAvatarPresetPages() byte { return OfficialAvatarPresetPages }

// AvatarPresetList 构造 noti1585 ENUM_NOTIPACKET_AVATAR_PRESET_LIST 的包体。
//
// pages 是**页签数**（1..MaxAvatarPresetPages）。每页都用官方页名与官方条目数，
// 第 1 字节固定为第 1 页 —— 不做"自动跳到新解锁页"，免得改变客户端的选中态。
func AvatarPresetList(pages byte) ([]byte, error) {
	return AvatarPresetListNamed(pages, nil)
}

// AvatarPresetListNamed 与 AvatarPresetList 相同，但允许按页索引覆盖页名
// （names 的 key 是十进制页索引字符串，例如 "1"）。记录内容仍用官方模板：
// cmd2064 保存的 230B 载荷逐字段语义尚未定案，原样存档、不在此重编码，
// 避免写错字段让客户端崩溃。页名是 noti1585 里 100% 逆清的字段，可安全回显。
func AvatarPresetListNamed(pages byte, names map[string]string) ([]byte, error) {
	return AvatarPresetListWithItems(pages, names, nil)
}

// AvatarPresetListWithItems 在 AvatarPresetListNamed 基础上把每页 12 条记录
// 的装扮模板写回 noti1585。
//
// items 的 key 与 names 一样是**1 起**的页号；value 下标是 0..11 的穿戴槽，
// 0 表示该槽没有装扮。客户端 0x1410c5630 从记录的 u32[1]/u32[5]/u32[13]
// 取模板号初始化 12 个槽位对象；官方默认帧这三处全 0，所以只存 230B 原始
// 载荷、回包仍用空模板时，玩家看到的就是"保存成功但全是空预设"。
func AvatarPresetListWithItems(pages byte, names map[string]string, items map[string][]uint32) ([]byte, error) {
	if pages == 0 || pages > MaxAvatarPresetPages {
		return nil, fmt.Errorf("invalid avatar preset pages %d", pages)
	}
	pageBytes := make([][]byte, 0, pages)
	for i := byte(0); i < pages; i++ {
		pageNo := fmt.Sprintf("%d", i+1)
		name := AvatarPresetPageName
		if names != nil {
			if saved, ok := names[pageNo]; ok && saved != "" && len(saved) <= 0x100 {
				name = saved
			}
		}
		page := make([]byte, 0, 1+4+len(name)+1+int(OfficialAvatarPresetRecordsPerPage)*avatarPresetRecordSize)
		page = append(page, 1) // 页状态，官方定值
		page = append(page, add32(nil, uint32(len(name)))...)
		page = append(page, name...)
		page = append(page, OfficialAvatarPresetRecordsPerPage)
		saved := items[pageNo]
		for j := byte(0); j < OfficialAvatarPresetRecordsPerPage; j++ {
			record := make([]byte, avatarPresetRecordSize)
			record[0] = j // 穿戴槽序号（官方 0..11）
			if int(j) < len(saved) && saved[j] != 0 {
				binary.LittleEndian.PutUint32(record[1:5], saved[j])
				binary.LittleEndian.PutUint32(record[5:9], saved[j])
				binary.LittleEndian.PutUint32(record[13:17], saved[j])
			}
			page = append(page, record...)
		}
		pageBytes = append(pageBytes, page)
	}
	size := 2 + avatarPresetListTrailer
	for _, p := range pageBytes {
		size += len(p)
	}
	out := make([]byte, 0, size)
	out = append(out, 1, pages) // 当前页索引=1、页数
	for _, p := range pageBytes {
		out = append(out, p...)
	}
	// 官方尾部 5 字节：弹窗标志 + 4 字节未消费字段，原样补 0。
	return append(out, make([]byte, avatarPresetListTrailer)...), nil
}

// —— 以下为 C→S 载荷解码与 ACK（2026-12-01）——
//
// 这些 opcode 的发送函数由客户端 DFO.exe .text 段反汇编定位（写包原语
// 0x146D746E0 的全部 3370 个调用点扫描），载荷形状来自各 sender 尾部：
//
//	cmd 2064 SAVE_AVATAR_PRESET           sender 0x1410C4E30  固定 230B(0xE6)
//	cmd 1585 CHANGE_AVATAR_PRESET_NAME    sender 0x14345F530  u8 页索引 + u32 长度 + 名字
//	cmd 1586 SELECT_OR_DELETE_AVATAR_PRESET（4 处 sender）取 p[13] 索引 / p[14] 标志
//	cmd 1587 EXCHANGE_AVATAR_PRESET_POSITION sender 0x1410CB950 u8 源 + u8 目标
//	cmd 1588 SELECT_AVATAR_PRESET 只有 S→C handler（0x143352040），客户端不发上行
//
// 命令回包统一：通用分发先消费一个「成功字节」，非 0 即成功；随后是各 handler
// 自己读的字段（见 df33c_cmd_dispatch / 各 ACK handler 反汇编）。失败时成功字节
// 写成 0，客户端按 r8w 错误码弹 dstr；本项目一律回成功，正文原样回填。

// AvatarPresetSave 是 cmd2064 的持久化部分。
//
// 230B 载荷 = 14B 头 + 2 组 × 12 槽 × 9B。实机（DFO.exe 0x1410C4E30 sender）
// 每个 9B 槽组已解出：
//
//	u8  有效标志（1=该槽在预设窗口里放了装扮，0/0xFF=空）
//	u32 presetIndex —— 目标预设号（**0 起**，与 cmd1586 的 index 同口径）
//	u32 sourceSlot  —— 装扮栏（space1）槽号，0xFFFFFFFF=空
//
// 前 12 组是 12 个穿戴槽，后 12 组是对应的第二组附加字段（实机同为 sourceSlot）。
// 载荷里没有装扮模板号：预设窗口里放的是玩家从装扮栏挑的装扮，服务端必须按
// sourceSlot 去 Special[1] 取模板与染色/徽章，不能用"当前穿在身上的装扮"。
type AvatarPresetSave struct {
	Page    byte     // 目标预设号（0 起），持久化时 +1 转存档 key
	Payload []byte   // 230B，原样
	Sources []uint32 // 下标 0..11 = 穿戴槽，值 = 装扮栏槽号；0xFFFFFFFF=空
}

func DecodeAvatarPresetSave(p []byte) (AvatarPresetSave, error) {
	var out AvatarPresetSave
	const want = 14 + 2*12*9 // = 230
	if len(p) < want {
		return out, fmt.Errorf("short avatar preset save: %d < %d", len(p), want)
	}
	out.Sources = make([]uint32, OfficialAvatarPresetRecordsPerPage)
	for j := range out.Sources {
		out.Sources[j] = 0xFFFFFFFF
	}
	page := uint32(0xFFFFFFFF)
	for j := 0; j < 2*12; j++ {
		group := p[14+9*j : 14+9*(j+1)]
		if group[0] == 0 {
			continue
		}
		presetIndex := binary.LittleEndian.Uint32(group[1:5])
		sourceSlot := binary.LittleEndian.Uint32(group[5:9])
		if presetIndex != 0xFFFFFFFF && page == 0xFFFFFFFF {
			page = presetIndex
		}
		if j < len(out.Sources) && sourceSlot != 0xFFFFFFFF {
			out.Sources[j] = sourceSlot
		}
	}
	if page == 0xFFFFFFFF || page > 0xFF {
		page = 0 // 全空或异常时回退到第 1 个预设，不丢保存
	}
	out.Page = byte(page)
	out.Payload = append([]byte(nil), p[:want]...)
	return out, nil
}

// DecodeAvatarPresetRename 解 cmd1585：u8 页索引 + u32 字节长度 + 名字（max 0x100）。
func DecodeAvatarPresetRename(p []byte) (page byte, name string, err error) {
	if len(p) < 5 {
		return 0, "", fmt.Errorf("short avatar preset rename")
	}
	page = p[0]
	n := binary.LittleEndian.Uint32(p[1:5])
	if n > 0x100 || uint64(len(p)-5) < uint64(n) {
		return 0, "", fmt.Errorf("invalid avatar preset rename name length %d", n)
	}
	return page, string(p[5 : 5+int(n)]), nil
}

// DecodeAvatarPresetSelect 解 cmd1586 的两种形状：
//   - 15B 变体：客户端栈残留前 13 字节，索引在 p[13]、标志在 p[14]；
//   - 6B 变体：u32 0 | u8 值 | u8 0，索引在 p[4]。
// 返回 (索引, 删除标志, 是否解析成功)。标志非 0 表示删除，0 表示选中。
func DecodeAvatarPresetSelect(p []byte) (index byte, remove bool, ok bool) {
	if len(p) >= 15 {
		return p[13], p[14] != 0, true
	}
	if len(p) >= 6 {
		return p[4], p[5] != 0, true
	}
	return 0, false, false
}

// DecodeAvatarPresetExchange 解 cmd1587：u8 源索引 + u8 目标索引。
func DecodeAvatarPresetExchange(p []byte) (src, dst byte, err error) {
	if len(p) < 2 {
		return 0, 0, fmt.Errorf("short avatar preset exchange")
	}
	return p[0], p[1], nil
}

// AvatarPresetSaveSuccess 是 cmd2064 的成功 ACK。该 handler 不读任何字段。
func AvatarPresetSaveSuccess() []byte { return []byte{1} }

// AvatarPresetRenameSuccess 是 cmd1585 的成功 ACK：成功字节 + 页索引 + u32 长度 + 名字。
func AvatarPresetRenameSuccess(page byte, name string) []byte {
	out := []byte{1, page}
	out = append(out, add32(nil, uint32(len(name)))...)
	return append(out, name...)
}

// AvatarPresetSelectSuccess 是 cmd1586 的成功 ACK：成功字节 + 6 字节（前 4=0、[4]=索引、[5]=0）。
func AvatarPresetSelectSuccess(index byte) []byte {
	return []byte{1, 0, 0, 0, 0, index, 0}
}

// AvatarPresetExchangeSuccess 是 cmd1587 的成功 ACK：成功字节 + 源 + 目标。
func AvatarPresetExchangeSuccess(src, dst byte) []byte {
	return []byte{1, src, dst}
}
