package protocol

// 回归系统（RETURN SYSTEM）编解码。
//
// 证据批次：gf115-20260921-longflow（国服 115 长流程）。
// 明文包体取自 packets.jsonl 的 plaintext_hex；NOTI1800 / NOTI1802 在链路上
// 是 zlib 流（首字节 78 9c），解压后才是本文件处理的布局，因此"1200 字节"
// 与"576 字节"指解压后的业务体，不是线上帧长。
//
// 编号消歧（必须按传输头第 0 字节判断，2026-09-21 复核）：
// cmd 与 noti 是两张独立的号表，同一 id 可能两张表都有名字。抓包里所有
// S2C 包用 header_hex 第 0 字节区分：0x00 = noti 通道，0x01 = cmd 应答通道。
// 对"两张表都有名字"的每一个 id（1/3/19/22/26/28/29/31/34/37/782/1759），
// 抓包里都同时出现了第 0 字节为 0x00 与 0x01 的包，本模块只处理后者：
//   - id 1759 第 0 字节 0x01，32 字节 → ENUM_CMDPACKET_RETURN_SYSTEM 应答（本文件）
//   - id 1759 第 0 字节 0x00，48 字节 → ENUM_NOTIPACKET_SELECT_CHARACVIEW_BG，
//     与回归系统无关，不得当成本模块的响应模板
//
// 所有未被当前 EXE reader 或至少两组包体证明的字段，一律保留为显式字段并
// 在注释里标注"未知"，不按位置臆造业务名。

import (
	"encoding/binary"
	"fmt"
)

// 回归系统包体尺寸常量。全部由包体自身整除关系证明。
const (
	// ReturnSystemMissionRecordSize 是 NOTI1800 单条任务记录的字节数。
	// 1200 % 12 == 0，且三份样本都在 12 字节边界上对齐出 u32 任务 id。
	ReturnSystemMissionRecordSize = 12
	// ReturnSystemMissionSlots 是 NOTI1800 的任务槽位数：1200 / 12 == 100。
	// 三份样本只用了前 20 个槽，其余整槽为零填充。
	ReturnSystemMissionSlots = 100
	// ReturnSystemMissionPayloadSize 是 NOTI1800 解压后的业务体长度。
	ReturnSystemMissionPayloadSize = ReturnSystemMissionRecordSize * ReturnSystemMissionSlots // 1200
	// ReturnSystemGuidePayloadSize 是 NOTI1802 解压后的业务体长度（576 字节标志位图）。
	ReturnSystemGuidePayloadSize = 576
	// ReturnSystemRequestSize 是 CMD1759 请求正文长度。
	ReturnSystemRequestSize = 16
	// ReturnSystemResponseSize 是 CMD1759 成功响应正文长度。
	ReturnSystemResponseSize = 32
	// ReturnSystemClearRewardSize 是 NOTI1970 正文长度。
	ReturnSystemClearRewardSize = 32
	// ReturnSystemClearRewardFlagValue 是 NOTI1970 偏移 2/6/10 三个标志位的
	// 下发值。三份样本（t=38.013 / 256.761 / 598.319）全部为 1，语义未知；
	// 这里作为观测到的协议常量下发，不代表已证明的业务含义。
	ReturnSystemClearRewardFlagValue uint32 = 1
)

// ReturnSystemMissionRecord 是 NOTI1800 的一条任务记录。
//
// 字段宽度与顺序由三份独立样本（t=38.013 / 256.761 / 598.319）一致性证明：
//
//	偏移 0   u32 LE  任务 id（已证：样本内单调出现 331..355 的固定 id 集合，
//	                 同一 id 在三份样本中位置不变；未达成时两个标志同时为 0）
//	偏移 4   u32 LE  标志 A（已证取值 {0,1}，与标志 B 在三份样本中始终相等）
//	偏移 8   u32 LE  标志 B（已证取值 {0,1}）
//
// 未知：标志 A 与标志 B 的业务语义无法区分。候选为「已达成 / 已领取」或
// 「当前进度 / 目标计数」。三份样本只出现 (0,0) 与 (1,1) 两种组合，没有出现
// (0,1) 或 (1,0)，因此无法判定；本包按「达成 / 已领取」建模，因为 NOTI1970
// 的计数等于标志 A 为 1 的条数（见 ReturnSystemMissionClearReward）。
type ReturnSystemMissionRecord struct {
	ID      uint32
	Cleared bool
	Claimed bool
}

// DecodeReturnSystemMission 解析 NOTI1800 解压后的业务体。
func DecodeReturnSystemMission(p []byte) ([]ReturnSystemMissionRecord, error) {
	if len(p) != ReturnSystemMissionPayloadSize {
		return nil, fmt.Errorf("return system mission payload must be %d bytes, got %d", ReturnSystemMissionPayloadSize, len(p))
	}
	out := make([]ReturnSystemMissionRecord, 0, ReturnSystemMissionSlots)
	for i := 0; i < ReturnSystemMissionSlots; i++ {
		off := i * ReturnSystemMissionRecordSize
		out = append(out, ReturnSystemMissionRecord{
			ID:      binary.LittleEndian.Uint32(p[off : off+4]),
			Cleared: binary.LittleEndian.Uint32(p[off+4:off+8]) != 0,
			Claimed: binary.LittleEndian.Uint32(p[off+8:off+12]) != 0,
		})
	}
	return out, nil
}

// EncodeReturnSystemMission 生成 NOTI1800 业务体。不足 100 条的尾部按样本
// 同样零填充，长度恒为 1200。
func EncodeReturnSystemMission(records []ReturnSystemMissionRecord) ([]byte, error) {
	if len(records) > ReturnSystemMissionSlots {
		return nil, fmt.Errorf("too many return system missions: %d", len(records))
	}
	p := make([]byte, ReturnSystemMissionPayloadSize)
	for i, r := range records {
		off := i * ReturnSystemMissionRecordSize
		binary.LittleEndian.PutUint32(p[off:off+4], r.ID)
		if r.Cleared {
			binary.LittleEndian.PutUint32(p[off+4:off+8], 1)
		}
		if r.Claimed {
			binary.LittleEndian.PutUint32(p[off+8:off+12], 1)
		}
	}
	return p, nil
}

// DecodeReturnSystemGuide 解析 NOTI1802 解压后的 576 字节引导标志位图。
// 每个字节取值为 0 或 1（两份样本全部字节均落在 {0,1}）。
func DecodeReturnSystemGuide(p []byte) ([]byte, error) {
	if len(p) != ReturnSystemGuidePayloadSize {
		return nil, fmt.Errorf("return system guide payload must be %d bytes, got %d", ReturnSystemGuidePayloadSize, len(p))
	}
	for _, b := range p {
		if b > 1 {
			return nil, fmt.Errorf("return system guide flag out of range: %d", b)
		}
	}
	out := make([]byte, len(p))
	copy(out, p)
	return out, nil
}

// EncodeReturnSystemGuide 生成 NOTI1802 业务体，长度恒为 576。
func EncodeReturnSystemGuide(flags []byte) ([]byte, error) {
	p := make([]byte, ReturnSystemGuidePayloadSize)
	if len(flags) > len(p) {
		return nil, fmt.Errorf("too many return system guide flags: %d", len(flags))
	}
	for _, b := range flags {
		if b > 1 {
			return nil, fmt.Errorf("return system guide flag out of range: %d", b)
		}
	}
	copy(p, flags)
	return p, nil
}

// ReturnSystemRequest 是 CMD1759 请求正文（16 字节）。
//
//	偏移 0   u32 LE  选择子 A（唯一样本 0x00000900；语义未知）
//	偏移 4   u32 LE  选择子 B（唯一样本 0x00006100；语义未知）
//	偏移 8   u32 LE  零（样本）
//	偏移 12  u32 LE  零（样本）
//
// 「不是空请求」的证据：偏移 0 与偏移 4 都是非零 id，且 32 字节应答在偏移
// 4..7 / 8..11 原样回显了它们。偏移 4 的 0x6100 在 DFO.exe 全 .text 里只
// 作为 mov r32,imm32 出现一次（0x1478c209d），位于函数 0x1478c1510..0x1478c2164
// 内的一处分支表：每个分支把 ebx 置为该编码族的一个值后跳向同一出口
// （mov eax,ebx; ret）。同族值为
// {0x60a0,0x60a4,0x60b6,0x60c6,0x60ca,0x60ce,0x60d2,0x60d6,0x60f4,0x60f8,
//  0x60fc,0x6100,0x6104,0x6124,0x6128,0x608b,0x60df,0x60e6}。
// 结论：0x61xx 是客户端内部一套编码值，偏移 4 属于该编码族，因此它携带的是
// 参数而不是"打开面板"布尔量。该函数是这套编码的**生成点**，不是 1759 请求
// 的 reader —— 不得据此断定偏移 4 一定由它解析。
//
// 未知：两个选择子分别代表什么业务对象；它们与 NOTI1802 第 161 字节翻转的
// 因果关系只有 1 组样本（见 returnsys.Config.GuideSelectors）。
type ReturnSystemRequest struct {
	SelectorA uint32
	SelectorB uint32
	ReservedA uint32
	ReservedB uint32
}

func DecodeReturnSystemRequest(p []byte) (ReturnSystemRequest, error) {
	var r ReturnSystemRequest
	if len(p) != ReturnSystemRequestSize {
		return r, fmt.Errorf("return system request must be %d bytes, got %d", ReturnSystemRequestSize, len(p))
	}
	r.SelectorA = binary.LittleEndian.Uint32(p[0:4])
	r.SelectorB = binary.LittleEndian.Uint32(p[4:8])
	r.ReservedA = binary.LittleEndian.Uint32(p[8:12])
	r.ReservedB = binary.LittleEndian.Uint32(p[12:16])
	return r, nil
}

// ReturnSystemResponse 是 CMD1759 成功响应正文（32 字节）。
//
//	偏移 0   u32 LE  结果（1 = 受理；0 = 无资格/拒绝）
//	偏移 4   u32 LE  回显请求选择子 A（已证：等于请求偏移 0..3 的 u32）
//	偏移 8   u32 LE  回显请求选择子 B（已证：等于请求偏移 4..7 的 u32）
//	偏移 12  u32 LE  未知（唯一样本 0xde492000）
//	偏移 16  u32 LE  未知（唯一样本 0x00004039）
//	偏移 20  u32 LE  零（样本）
//	偏移 24  u32 LE  零（样本）
//	偏移 28  u32 LE  零（样本）
//
// 证据强度说明：本批次只有 1 份 32 字节应答样本（t=716.3318，紧邻 C2S
// t=716.3113 之后 20ms），偏移 12/16 没有第二组样本可交叉验证，因此
// EncodeReturnSystemResponse 对未赋值字段写 0，**不回放**这两处样本常量。
// 未知：它们是不是时间戳、序号或校验量。
type ReturnSystemResponse struct {
	Result    uint32
	SelectorA uint32
	SelectorB uint32
	UnknownA  uint32
	UnknownB  uint32
}

// ReturnSystemResponse 明文长度：32 = 8 × u32，其中最后 3 个 u32 固定为 0。
func EncodeReturnSystemResponse(r ReturnSystemResponse) []byte {
	p := make([]byte, ReturnSystemResponseSize)
	binary.LittleEndian.PutUint32(p[0:4], r.Result)
	binary.LittleEndian.PutUint32(p[4:8], r.SelectorA)
	binary.LittleEndian.PutUint32(p[8:12], r.SelectorB)
	binary.LittleEndian.PutUint32(p[12:16], r.UnknownA)
	binary.LittleEndian.PutUint32(p[16:20], r.UnknownB)
	return p
}

// ReturnSystemRefused 生成 CMD1759 拒绝响应：结果位为 0，其余回显请求。
// 不使用固定成功包；无资格时只回 0，不回推 1800/1802/1970。
func ReturnSystemRefused(req ReturnSystemRequest) []byte {
	return EncodeReturnSystemResponse(ReturnSystemResponse{Result: 0, SelectorA: req.SelectorA, SelectorB: req.SelectorB})
}

// ReturnSystemMissionClearReward 是 NOTI1970 正文（32 字节）。
//
//	偏移 0   u16 LE  已完成（已领取）回归任务数 —— 已证。三份样本分别为
//	                 9 / 10 / 11，与同一时刻 NOTI1800 中标志 A 为 1 的条数
//	                 逐次相等（9/10/11，3/3 命中）。
//	偏移 2   u32 LE  未知标志（三份样本均为 1）
//	偏移 6   u32 LE  未知标志（三份样本均为 1）
//	偏移 10  u32 LE  未知标志（三份样本均为 1）
//	偏移 14  u32 LE  零
//	偏移 18  u32 LE  零
//	偏移 22  u32 LE  零
//	偏移 26  6 字节  未知（三份样本各不相同：36489b4f3c00 / 145ab05f4200 /
//	                 74b4520a4400，末字节恒 0，疑似服务端随机量或校验量）
//
// 语义判定：这是「任务达成奖励通知」，不是「领奖回执」。理由：它总是在
// NOTI1800 之后同帧下发，计数等于该时刻快照中的达成条数；抓包里没有对应的
// 客户端领奖请求（CMD1759 只出现一次，且带的是选择子而非任务 id）。
// 奖励内容不在这个包里（32 字节内没有任何物品/货币字段），"奖励是谁给的"
// 无法从本批次证明 —— 未知。
type ReturnSystemMissionClearReward struct {
	ClearedCount uint16
	Flags        [3]uint32
	Tail         [6]byte
}

func EncodeReturnSystemMissionClearReward(r ReturnSystemMissionClearReward) []byte {
	p := make([]byte, ReturnSystemClearRewardSize)
	binary.LittleEndian.PutUint16(p[0:2], r.ClearedCount)
	binary.LittleEndian.PutUint32(p[2:6], r.Flags[0])
	binary.LittleEndian.PutUint32(p[6:10], r.Flags[1])
	binary.LittleEndian.PutUint32(p[10:14], r.Flags[2])
	copy(p[26:32], r.Tail[:])
	return p
}

func DecodeReturnSystemMissionClearReward(p []byte) (ReturnSystemMissionClearReward, error) {
	var r ReturnSystemMissionClearReward
	if len(p) != ReturnSystemClearRewardSize {
		return r, fmt.Errorf("return system clear reward must be %d bytes, got %d", ReturnSystemClearRewardSize, len(p))
	}
	r.ClearedCount = binary.LittleEndian.Uint16(p[0:2])
	r.Flags[0] = binary.LittleEndian.Uint32(p[2:6])
	r.Flags[1] = binary.LittleEndian.Uint32(p[6:10])
	r.Flags[2] = binary.LittleEndian.Uint32(p[10:14])
	copy(r.Tail[:], p[26:32])
	return r, nil
}

// 注：ZlibCompress / ZlibDecompress 已在本包 zlib.go 提供（1499 移植批），
// 国服 NOTI1800 / NOTI1802 线上为 zlib 流，是否压缩由发送侧按命令号决定。
