package returnsys

import (
	"dfolan/internal/game/protocol"
)

// 登录恢复与实时更新共用下面这组构造入口：两者都从同一个 State 生成，
// 不各自拼一份，避免重登后与在线看到的内容不一致。
//
// 期望发包顺序（来自抓包，见包文档）：
//   - 登录恢复：1799 → 1802 → 1800 → 1970 → 1972
//   - 进度变化：业务通知 → 1800 → 1970
//   - CMD1759 ：1802 → 1759 应答

// MissionRecords 生成 NOTI1800 的记录列表。
func MissionRecords(st State) []protocol.ReturnSystemMissionRecord {
	st = st.Normalize()
	out := make([]protocol.ReturnSystemMissionRecord, 0, len(st.Missions))
	for _, m := range st.Missions {
		out = append(out, protocol.ReturnSystemMissionRecord{ID: m.ID, Cleared: m.Cleared, Claimed: m.Claimed})
	}
	return out
}

// MissionNotice 生成 NOTI1800 明文业务体（1200 字节）。链路上还需要 zlib 压缩。
func MissionNotice(st State) ([]byte, error) {
	return protocol.EncodeReturnSystemMission(MissionRecords(st))
}

// GuideNotice 生成 NOTI1802 明文业务体（576 字节）。链路上还需要 zlib 压缩。
func GuideNotice(st State) ([]byte, error) {
	return protocol.EncodeReturnSystemGuide(st.Normalize().Guide)
}

// ClearRewardNotice 生成 NOTI1970 明文业务体（32 字节），明文直发。
//
// 计数直接取自状态里的达成数；偏移 26..31 的 6 字节在三份样本里各不相同，
// 无法确定是随机量还是校验量，这里写 0 并在回报中列为未知，不回放样本值。
func ClearRewardNotice(st State) []byte {
	return protocol.EncodeReturnSystemMissionClearReward(protocol.ReturnSystemMissionClearReward{
		ClearedCount: uint16(st.ClearedCount()),
		Flags:        [3]uint32{protocol.ReturnSystemClearRewardFlagValue, protocol.ReturnSystemClearRewardFlagValue, protocol.ReturnSystemClearRewardFlagValue},
	})
}

// Snapshot 是一次进度变化下发所需的全部内容，供整合会话按序发送。
type Snapshot struct {
	Mission []byte // NOTI1800，发送前需 zlib 压缩
	Guide   []byte // NOTI1802，发送前需 zlib 压缩
	Reward  []byte // NOTI1970，明文
}

// SnapshotOf 从同一状态生成三份通知。登录恢复用全部三份；进度变化只发
// Mission + Reward（抓包里 1802 从不伴随进度变化出现）。
func SnapshotOf(st State) (Snapshot, error) {
	mission, e := MissionNotice(st)
	if e != nil {
		return Snapshot{}, e
	}
	guide, e := GuideNotice(st)
	if e != nil {
		return Snapshot{}, e
	}
	return Snapshot{Mission: mission, Guide: guide, Reward: ClearRewardNotice(st)}, nil
}
