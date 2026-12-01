package protocol

import (
	"encoding/binary"
	"fmt"
)

// PartyInviteNotice115 是 NOTI7 的普通、非观察者、同上下文本地档案（49 字节）。
//
// 本地档案必须与 N2 那份 basic 同源：basic[0]=0、[1:3]=1、[3:5]=上下文、
// [165:167]=actor。EntryBasicProbe 正好产生这套头。
// 客户端在 1469A58C2 处把 actor | (context[0]<<16) 入队，并在 145F14C60 里与
// 「先前请求的队伍加入」比对，所以 [44..48] 必须原样带上上下文首字节。
//
// 官方 49 字节布局由读者 0x14530F540 的 type0 分支逐条钉住：u16 actor + u8 type(=0)
// + u32，随后是 37 字节档案（[7:44]），再 u32 [44:48] 与观察者字节 [48]。
// 37 字节档案里的三格与「组队申请」弹窗一致：
//
//	[14:16] u16 剩余疲劳   → 角色 +0x24（弹窗「疲劳值: %d」，画师 0x1469AF040）
//	[24:32] u64 装备分数   → basic[149:157]（0x145f05b40 → 角色 +0x740）
//	[32:40] u64 支援兵加成 → basic[157:165]（0x145f05b30 → 角色 +0x748）
//	[40:44] u32 名望       → basic[133:137]（0x14530F8C7 写角色 +0x7b8+0x40）
//
// 疲劳留 0 时弹窗恒画「疲劳值: 0」（2026-11-06 实机截图），所以必须由调用方
// 传入该角色账本里的**剩余**疲劳（上限−已用，与 N9 名册「剩余/上限」同源）。
func PartyInviteNotice115(actor uint16, context [2]byte, basic []byte, fatigue uint16) ([]byte, error) {
	if actor == 0 || actor == 65535 || len(basic) < 167 || basic[0] != 0 || binary.LittleEndian.Uint16(basic[1:]) != 1 ||
		basic[3] != context[0] || basic[4] != context[1] || binary.LittleEndian.Uint16(basic[165:]) != actor {
		return nil, fmt.Errorf("invitation requires matching local basic actor")
	}
	p := make([]byte, 49)
	binary.LittleEndian.PutUint16(p, actor)
	binary.LittleEndian.PutUint16(p[14:], fatigue) // 组队申请弹窗的「疲劳值: %d」
	// mode0 请求数据与对方等级保持本地未支持默认值。
	binary.LittleEndian.PutUint32(p[16:], ^uint32(0)) // profile+9
	copy(p[24:40], basic[149:165])                    // CharData+1728/+1736，与公开 U0 相同
	copy(p[40:44], basic[133:137])                    // 与公开 U0 相同的当前名望
	binary.LittleEndian.PutUint32(p[44:], uint32(actor)|(uint32(context[0])<<16))
	// @48=0：没有外部观察者（1469AF040）。
	return p, nil
}
