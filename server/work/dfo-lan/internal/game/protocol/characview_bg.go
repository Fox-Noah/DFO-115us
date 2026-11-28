package protocol

import (
	"encoding/binary"
	"fmt"
)

// SELECT_CHARACVIEW_BG（NOTI1759，noti 通道 kind=0）——角色视图背景状态推送。
//
// 编号消歧见 return_system.go：同一 id 1759 在 cmd 通道（header[0]==0x01）
// 是 RETURN_SYSTEM 应答，在 noti 通道（header[0]==0x00）是本通知，两者语义无关。
//
// 时机（证据批次 gf115-20260921/0922/0924 全部会话）：官服在 C2S id=1 登录
// 应答之后立即推送一次，先于角色列表与选角；账号级，每次登录一份。本地服务端
// 此前从未发送，客户端 characview 背景状态对象保持未初始化。
//
// 客户端 reader（DFO.exe 0x1452e2c30，注册点 0x1452fa8ad，id=0x6df）消费：
//
//	5 × (u8, u16) 选择对 → 角色视图对象 +0x800 u8 数组 / +0x814 u16 数组
//	u8 标志            → setne 后写 +0x1c74（布尔：0=无待办，非0=有待看内容）
//	u8 记录数          → 之后 count × (u8, u16, u32) 记录进入 +0x848 集合
//
// 欠读字段一律按 0 处理；记录之后的尾部字节本版客户端不读。
//
// +0x1c74 的消费方（0x140231b7a）：flag 非零且偏好角色页数据（窗口键 0xb3e）
// 为空时，客户端每次登录都弹 FavoriteCharacterPageGuide 教程窗（0xff1），弹后
// 清 flag 仅管本次会话——跨登录的"已看"依赖偏好页数据（S2C 253 填充），本地无
// 该功能数据，故 flag 必须发 0（=无待看内容），否则指南每次登录重复弹出。
//
// 官服样本（5 个独立会话）：
//   - 48 字节基线（无选中态）：
//     0000000000000000 0100000000000002 0000000000000300
//     0000000000000400 00000000000000aa 118dc03600000000
//     按 reader 解得 pairs=(0,0),(0,0),(0,256),(0,0),(0,0)，flag=2，count=0。
//   - 64 字节（某角色 pair0=(1,43)，尾部更长并回显该选择）：
//     012b000000000000 0100000000000002 0000000000000300
//     0000000000000400 0000000000000201 2800000000000001
//     2b00000000005d04 824a3d0000000000 0000000000000000
//
// 跨会话恒定的字段：pair2 的 u16=256、flag=2、count=0、尾部 b8/b15/b22/b29
// 处的 1/2/3/4 步进（实际是 reader 视角下的 pair/flag 字节）。按角色变化的
// 只有 pair0 与尾部回显。未知：各字段业务语义、尾部结构（疑似另一层 7 字节
// 步进的 slot 记录 1..4 加会话页脚，本版 reader 不消费）。
const selectCharacViewBGPayloadSize = 48

// SelectCharacViewBG 返回官服基线正文：本地没有持久化的背景选择状态，
// 逐字节复现"无选中"样本，不臆造选择子语义。
func SelectCharacViewBG() []byte {
	p := make([]byte, selectCharacViewBGPayloadSize)
	// pair2 u16 = 256：全部官服样本恒定，按观测常量下发。
	// flag（p[15]）发 0：本地没有偏好页/背景待看状态，非 0 会导致客户端每次
	// 登录重复弹偏好页指南（+0x1c74 = flag!=0，见文件头注释）。
	p[8] = 0x01
	// 尾部 b22=3、b29=4 与 b37..41 的会话字节：本版 reader 不读，逐字节
	// 复现基线样本以保持帧形一致。
	p[22] = 0x03
	p[29] = 0x04
	p[37] = 0xaa
	p[38] = 0x11
	p[39] = 0x8d
	p[40] = 0xc0
	p[41] = 0x36
	return p
}

// CharacViewEntryPageReturnSystem 是 CMD1759 请求里的回归系统页签。
// 同一命令号承载两类语义，按请求的 u32 页签字段分流：
//   - 0x900 → 回归系统开窗（internal/returnsys，见 cross_domain.go）
//   - 其他（已证 0xe80）→ 窗口条目"标记已看"：客户端查看 CharBG 条目后逐条上报，
//     服务器应答固定 {结果=1, 页签&~0xFF, 条目回显, u64 条目戳, 12 字节 0}。
const CharacViewEntryPageReturnSystem uint32 = 0x900

// CharacViewEntryMark 是 CMD1759 "标记已看"请求的解码结果。
//
// 请求恒 16 字节（gf115-20260924-152257 t=401.2 批次 18 连发实测）：
//
//	偏移 0  u32 LE  页签（0xe80 = CharBG/装备窗背景页；0x900 = 回归系统开窗）
//	偏移 4  u32 LE  条目标识 <<8（已见 0x152/0x154/0x155/0x157/0x158/0x15c/0x163）
//	偏移 8  u32 LE  0
//	偏移 12 u32 LE  0
type CharacViewEntryMark struct {
	Page  uint32
	Entry uint32
}

// DecodeCharacViewEntryMark 解析 CMD1759 请求正文。
func DecodeCharacViewEntryMark(p []byte) (CharacViewEntryMark, error) {
	var m CharacViewEntryMark
	if len(p) != 16 {
		return m, fmt.Errorf("characview entry mark must be 16 bytes, got %d", len(p))
	}
	m.Page = binary.LittleEndian.Uint32(p[0:4])
	m.Entry = binary.LittleEndian.Uint32(p[4:8])
	return m, nil
}

// CharacViewEntryAck 编码 CMD1759 "标记已看"应答（cmd 通道 kind=1，32 字节）。
//
// 官服应答逐字段（8 组样本一致）：
//
//	偏移 0   u32 LE  结果，恒 1
//	偏移 4   u32 LE  页签 & ~0xFF（请求 0xe80 → 应答 0xe00；0x900 → 0x900）
//	偏移 8   u32 LE  条目标识回显（与请求偏移 4 的 u32 相同）
//	偏移 12  u64 LE  条目戳：同一条目多次应答恒定、条目间近似随机，
//	                 语义未证（疑似条目解锁/来源时间戳），本地无对应状态写 0
//	偏移 20  12 字节 0
func CharacViewEntryAck(m CharacViewEntryMark) []byte {
	p := make([]byte, 32)
	binary.LittleEndian.PutUint32(p[0:4], 1)
	binary.LittleEndian.PutUint32(p[4:8], m.Page&^0xFF)
	binary.LittleEndian.PutUint32(p[8:12], m.Entry)
	return p
}
