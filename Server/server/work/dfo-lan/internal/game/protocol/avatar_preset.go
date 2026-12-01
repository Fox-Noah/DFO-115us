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
// 0 表示该槽没有装扮。
//
// ★ 记录 50B 的字段偏移由 noti1585 handler 0x14335a230 逐字段读包钉死
// （读原语 0x146ea0ba0=u32 / 0x146ea1920=u16 / 0x146ea09f0=u8）：
//
//	[0]      u8   槽序号 0..11（官方帧 00..0B，handler 0x14335a498 读进 esi，
//	              0x14335a52e 写进槽位对象 +0x1c 参与排序/查找，**绝不能被模板号覆盖**）
//	[1:5]    u32  装扮模板号 → 槽位对象 +0x20 → 预览函数 0x1410c5744 读它取外观
//	[5:9]    u32  → 槽位对象 +0x24（官方 0 时 handler 自动填槽序号）
//	[9:11]   u16
//	[11:13]  u16
//	[13:17]  u32  → 槽位对象 +0x30
//	[17:47]  30B
//	[47:49]  u16  → 槽位对象 +0x4e
//	[49]     u8   → 槽位对象 +0x50
//
// handler 把记录 [1:17] 原样 movups 到槽位对象 +0x20；预览函数 0x1410c5630
// 在 0x1410c5744 读 [rbx+0x20] 作为模板号（>0 才传给外观构造器）。
// ⚠ 曾误把模板号写进 [0:4]，覆盖了槽序号，客户端按乱掉的 +0x1c 找不到槽位对象，
// 结果就是"所有预设装扮都看不到"。槽序号 [0] 必须恒等于 j。
func AvatarPresetListWithItems(pages byte, names map[string]string, items map[string][]uint32) ([]byte, error) {
	return AvatarPresetListWithItemsOnPage(pages, names, items, 1)
}

// AvatarPresetListWithItemsOnPage 与 AvatarPresetListWithItems 相同，但可指定首字节
// 的当前页索引（1 起）。改名/保存后即时刷新必须回显用户正在编辑的页；固定写 1
// 会把客户端切回预设1，随后 cmd1585 ACK 把新名字落到预设1，表现就是"改预设2却
// 看到预设1被改名，重选角色后预设1又没变"。
func AvatarPresetListWithItemsOnPage(pages byte, names map[string]string, items map[string][]uint32, current byte) ([]byte, error) {
	return AvatarPresetListWithDetailsOnPage(pages, names, items, nil, nil, current)
}

// AvatarPresetListWithDetailsOnPage 在 AvatarPresetListWithItemsOnPage 基础上把
// 保存时记录的来源容器/槽号也写进 50B 记录。
//
// ★ 为什么必须带来源（2026-12-01 实机确认）：客户端 0x1410c5630 重建预设页时
// 会把 12 个槽位对象的 +0x40/+0x41（来源容器/槽号）清空，只按记录的模板号
// 重建预览。玩家在预设2已有头部/帽子的情况下再加脸部并保存，cmd2064 载荷里
// 就只有脸部那一格有来源，其余 11 格全是 0xFFFFFFFF —— 服务端只能把新加的
// 那一件存下来。把来源写进记录 blob 的 object+0x40..+0x48 对应偏移，客户端
// 就能在保存前把老槽位的来源还原回槽位对象，2064 载荷恢复成完整的 12 槽。
//
// sources/kinds 的 key 与 items 一样是 1 起页号，value 下标 0..11；
// 传 nil 时保持旧的官方模板行为（测试与登录缺省路径零回归）。
func AvatarPresetListWithDetailsOnPage(pages byte, names map[string]string, items, sources, kinds map[string][]uint32, current byte) ([]byte, error) {
	return avatarPresetListWithItemsOnPage(pages, names, items, sources, kinds, current, false)
}

// AvatarPresetListWithItemsNoSelection 构造一帧“没有任何选中页”的 noti1585。
//
// 改名 ACK 的 UI 刷新依赖当前页属性 0x0F 发生变化：noti1585 连续两帧都带同一
// 个 current 时，属性 setter 认为值没变，不会把新页名刷到可见文本控件上，表现
// 就是“改名后要切到别的页再切回来”。先发一帧 current=0（客户端页对象数组里
// 找不到 0，属性被置 0），再发正常 current，就能强制触发一次真实的页变更。
func AvatarPresetListWithItemsNoSelection(pages byte, names map[string]string, items map[string][]uint32) ([]byte, error) {
	return AvatarPresetListWithDetailsNoSelection(pages, names, items, nil, nil)
}

// AvatarPresetListWithDetailsNoSelection 与 AvatarPresetListWithItemsNoSelection
// 相同，但保留 12 槽来源字段（改名强制刷页时不能把预设里已存的来源冲掉）。
func AvatarPresetListWithDetailsNoSelection(pages byte, names map[string]string, items, sources, kinds map[string][]uint32) ([]byte, error) {
	return avatarPresetListWithItemsOnPage(pages, names, items, sources, kinds, 0, true)
}

func avatarPresetListWithItemsOnPage(pages byte, names map[string]string, items, sources, kinds map[string][]uint32, current byte, allowNoSelection bool) ([]byte, error) {
	if pages == 0 || pages > MaxAvatarPresetPages {
		return nil, fmt.Errorf("invalid avatar preset pages %d", pages)
	}
	if current > pages || (current == 0 && !allowNoSelection) {
		current = 1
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
		// ★ 每页状态字节写**页号**（1 起），不能恒写 1。noti1585 handler
		// 0x14335a378/0x14335a7c0 会把这个字节写进页对象首 dword，再拿它和
		// 当前页索引逐页比较；改名 ACK handler 0x143358d81 也用同一 dword
		// 定位要写名字的页对象。官方只有 1 页所以"状态=1"和"页号=1"重合，
		// 多页时恒 1 会让第 2..10 页永远匹配不上 —— 表现就是只有预设1改名
		// 能实时刷新，其余页要切走再切回才显示新名字。
		page = append(page, i+1)
		page = append(page, add32(nil, uint32(len(name)))...)
		page = append(page, name...)
		page = append(page, OfficialAvatarPresetRecordsPerPage)
		saved := items[pageNo]
		savedSources := sources[pageNo]
		savedKinds := kinds[pageNo]
		withDetails := sources != nil && kinds != nil
		for j := byte(0); j < OfficialAvatarPresetRecordsPerPage; j++ {
			record := make([]byte, avatarPresetRecordSize)
			// [0] 是槽序号，官方帧 00..0B，客户端 handler 用它做槽位对象排序键，
			// 有装扮时也**必须保留**，不能拿模板号覆盖。
			record[0] = j
			hasItem := int(j) < len(saved) && saved[j] != 0
			if hasItem {
				// 模板号写 [1:5]：handler 把记录 [1:17] movups 到槽位对象 +0x20，
				// 预览函数 0x1410c5744 从 +0x20 读 u32 当模板号。
				// 同时写 [5:9] 与 [13:17]，覆盖 handler 里另外两个 u32 分支。
				binary.LittleEndian.PutUint32(record[1:5], saved[j])
				binary.LittleEndian.PutUint32(record[5:9], saved[j])
				binary.LittleEndian.PutUint32(record[13:17], saved[j])
			}
			if withDetails {
				// 记录 blob 的 30B 段整体 movups 到槽位对象 +0x30..+0x4f：
				// blob[16] -> 对象 +0x40（有效标志），blob[17:21] -> +0x41
				// （来源容器 kind），blob[21:25] -> +0x45（来源槽号）。
				// cmd2064 sender 0x1410c4e30 正是从 +0x40 起拷贝 9B 进载荷，
				// 这三项决定"保存的到底是原本那件还是新造的一件"。
				if hasItem {
					record[33] = 1
					kind := uint32(AvatarPresetSourceCloset)
					if int(j) < len(savedKinds) {
						kind = savedKinds[j]
					}
					source := uint32(0xFFFFFFFF)
					if int(j) < len(savedSources) {
						source = savedSources[j]
					}
					binary.LittleEndian.PutUint32(record[34:38], kind)
					binary.LittleEndian.PutUint32(record[38:42], source)
				} else {
					// 与客户端 0x1410c56de 的清空值一致：标志 0 + 来源全 1。
					for k := 34; k < 42; k++ {
						record[k] = 0xFF
					}
				}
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
	out = append(out, current, pages) // 当前页索引（1 起）、页数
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
// 230B 载荷 = 14B 头 + 2 组 × 12 槽 × 9B。DFO.exe 0x1410C4E30 sender 把
// 预设窗口里 12 个格对象（步长 0x38）的字段 +0x40/+0x48 与 +0x49/+0x51
// 写进载荷，所以 9B 组必须按 [u8][u32][u32] 拆：
//
//	group[0]          有效标志：1=槽位对象存在，0=客户端重建页时没回填来源
//	group[1:5]        sourceKind —— 0=预设格里的穿戴装扮，1=衣柜里的装扮
//	group[5:9]        sourceSlot —— sourceKind 对应容器里的槽号（0xFFFFFFFF=空）
//
// ★ group[0] 与 sourceSlot 必须一起看，否则无法区分两种"空"：
//   - group[0]=1, sourceSlot=0xFFFFFFFF：玩家**主动移除**了该槽的装扮（188
//     字节正文里是 `01 00000000 ffffffff`），保存时必须尊重，不能从旧记录复活；
//   - group[0]=0, sourceSlot=0xFFFFFFFF：客户端重建预设页时清空了来源字段，
//     服务端兜底可以按旧记录把没动的槽补回来（追加新装扮时保住老装扮）。
//
// 之前把 sourceKind 当目标页号、把 sourceSlot 一律当衣柜槽，导致点"保存预设"
// 时把衣柜里未穿戴的装扮写进预设，而预设格里真正选的穿戴装扮丢失。
// 目标页号不能只用载荷 +13：实机无论点哪一格它都恒为 1。服务端以 CMD1586
// 选中通知记录的会话当前页为准，+13 只作老帧回退。
const (
	AvatarPresetSourceWorn   uint32 = 0
	AvatarPresetSourceCloset uint32 = 1
)

type AvatarPresetSave struct {
	Page       byte     // 目标预设号（1 起），与 noti1585 当前页同口径
	Payload    []byte   // 230B，原样
	Sources    []uint32 // 下标 0..11 = 预设格，值 = 来源容器槽号；0xFFFFFFFF=空
	SourceKind []uint32 // 下标 0..11：AvatarPresetSourceWorn / AvatarPresetSourceCloset
	Cleared    []bool   // 下标 0..11：载荷明确标记该槽已被玩家移除，兜底不得复活
}

func DecodeAvatarPresetSave(p []byte) (AvatarPresetSave, error) {
	var out AvatarPresetSave
	const want = 14 + 2*12*9 // = 230
	if len(p) < want {
		return out, fmt.Errorf("short avatar preset save: %d < %d", len(p), want)
	}
	out.Sources = make([]uint32, OfficialAvatarPresetRecordsPerPage)
	out.SourceKind = make([]uint32, OfficialAvatarPresetRecordsPerPage)
	out.Cleared = make([]bool, OfficialAvatarPresetRecordsPerPage)
	for j := range out.Sources {
		out.Sources[j] = 0xFFFFFFFF
		out.SourceKind[j] = AvatarPresetSourceCloset
	}
	// 当前预设号（1 起）在载荷 +13；实机恒为 1，仅作老帧回退，0xFF 视为未选中。
	page := uint32(0xFFFFFFFF)
	if p[13] < MaxAvatarPresetPages {
		page = uint32(p[13])
	}
	for j := 0; j < int(OfficialAvatarPresetRecordsPerPage); j++ {
		group := p[14+9*j : 14+9*(j+1)]
		sourceKind := binary.LittleEndian.Uint32(group[1:5])
		sourceSlot := binary.LittleEndian.Uint32(group[5:9])
		if group[0] == 0 {
			// 有效标志=0：这个槽位对象已失效。客户端"撤下装扮"时只清标志，
			// kind/sourceSlot 可能还残留着原装扮的位置（实机 00 01000000
			// 12000000）。若继续采信残留来源，服务端会把刚撤下的装扮又
			// 从装扮栏取出来存回预设 —— 表现就是"撤下腰带保存后腰带还在"。
			// 残留来源按明确移除处理；完全没有来源的槽则是客户端重建页
			// 时没回填，留给服务端兜底从旧记录补回。
			if sourceSlot != 0xFFFFFFFF {
				out.Cleared[j] = true
			}
			continue
		}
		if sourceSlot == 0xFFFFFFFF {
			// 有效标志=1 且来源槽为空，是界面上明确清空的槽（玩家主动移除）。
			out.Cleared[j] = true
			continue
		}
		out.Sources[j] = sourceSlot
		if sourceKind == AvatarPresetSourceWorn || sourceKind == AvatarPresetSourceCloset {
			out.SourceKind[j] = sourceKind
		} else {
			out.SourceKind[j] = AvatarPresetSourceCloset
		}
		if page == 0xFFFFFFFF {
			// 老帧兼容：+13 无效时沿用原先口径（第一个有效格的 kind）。
			page = out.SourceKind[j]
		}
	}
	if page == 0xFFFFFFFF || page >= uint32(MaxAvatarPresetPages) {
		page = 0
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
//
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
