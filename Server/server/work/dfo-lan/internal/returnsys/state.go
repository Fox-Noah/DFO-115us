// Package returnsys 是回归系统（RETURN SYSTEM）的唯一角色级状态所有者。
//
// 证据批次：gf115-20260921-longflow。客户端侧事实：
//   - CMD1759  ENUM_CMDPACKET_RETURN_SYSTEM              C2S 16 字节；S2C 应答 32 字节
//   - NOTI1799 ENUM_NOTIPACKET_RETURN_SYSTEM             S2C 24 字节（未解析）
//   - NOTI1800 ENUM_NOTIPACKET_RETURN_SYSTEM_MISSION     解压体 1200 字节 = 100×12
//   - NOTI1802 ENUM_NOTIPACKET_RETURN_SYSTEM_GUIDE_INFO  解压体 576 字节，取值 0/1
//   - NOTI1970 ENUM_NOTIPACKET_RETURN_SYSTEM_MISSION_CLEAR_REWARD 32 字节
//   - NOTI1972 ENUM_NOTIPACKET_RETURN_SYSTEM_DAILY_REWARD_LIMIT_LIST 解压体 335 字节（未解析）
//
// 命令名取自 Server/analysis/dumps/opcodes.tsv（family=cmd/noti，id 列）。cmd 与
// noti 是两张独立号表，1759 两头都有名字，靠传输头第 0 字节区分：0x01 = CMD
// 应答通道（RETURN_SYSTEM，32 字节，回显请求的两个 u32），0x00 = noti 通道
// （SELECT_CHARACVIEW_BG，48 字节，与本模块无关，不得当作响应模板）。
//
// 时序（全部来自同一次抓包，time_relative 秒）：
//
//	登录恢复 t=38.0134（连续 5 包）：1799 → 1802 → 1800 → 1970 → 1972
//	进度变化 t=256.7614：C2S 29 买技能(256.7444) → 1800 → 1970
//	进度变化 t=598.3190：C2S 26 分解(598.2371) → S2C 26 结果 → 1800 → 1970
//	打开请求 t=716.3318：C2S 1759(716.3113) → 1802 → S2C 1759 应答
//
// 因此 1802 同时出现在"登录恢复"和"CMD1759 请求窗口"；1800/1970 只在进度
// 变化时成对出现；1759 请求窗口里没有 1800/1970。
package returnsys

// 与 protocol 包保持同一套尺寸常量，避免两处漂移。
const (
	MissionSlots    = 100
	MissionRecord   = 12
	MissionPayload  = MissionSlots * MissionRecord // 1200
	GuideFlagBytes  = 576
	MaxMissionID    = 1<<32 - 1
	MaxClearedCount = 1<<16 - 1
)

// Mission 是单条回归任务的服务端状态。
//
// Cleared / Claimed 对应 NOTI1800 记录里的偏移 4 / 偏移 8 两个标志。三份样本
// 里这两个标志始终相等（只出现 (0,0) 与 (1,1)），无法区分"已达成 / 已领取"
// 还是其他两态，所以这里保留两个独立字段，由服务端在同一事务里一起翻转。
//
// Progress / Goal 是服务端内部计数，NOTI1800 里没有已证的进度或目标字段，
// 它们只驱动 Cleared，不下发。
type Mission struct {
	ID       uint32 `json:"id"`
	Progress uint32 `json:"progress"`
	Goal     uint32 `json:"goal"`
	Cleared  bool   `json:"cleared"`
	Claimed  bool   `json:"claimed"`
}

// State 是单个角色的完整回归系统状态。
//
// 资格、版本、任务进度、领取状态、引导状态都在这里，别的系统只能提交事件，
// 不能各自判断或复制一份。
type State struct {
	CharacterID int64     `json:"character_id"`
	Eligible    bool      `json:"eligible"`
	Version     uint32    `json:"version"`
	SeasonID    uint32    `json:"season_id"`
	Missions    []Mission `json:"missions"`
	Guide       []byte    `json:"guide"`
}

// NewState 生成旧角色与新建角色共用的默认状态。默认值必须满足：
// 不报错、不被误判为已领取（任务全未达成未领取）、不永久不可参与
// （引导位全 0 = 未读，Eligible 之后仍可被授予）。
func NewState(characterID int64) State {
	s := State{CharacterID: characterID, Guide: make([]byte, GuideFlagBytes)}
	return s.normalized()
}

// Normalize 把外部读入的状态收敛到合法形状，保证编码前长度恒定。
func (s State) Normalize() State { return s.normalized() }

func (s State) normalized() State {
	if len(s.Guide) > GuideFlagBytes {
		s.Guide = append([]byte(nil), s.Guide[:GuideFlagBytes]...)
	}
	if len(s.Guide) < GuideFlagBytes {
		grown := make([]byte, GuideFlagBytes)
		copy(grown, s.Guide)
		s.Guide = grown
	}
	for i := range s.Guide {
		if s.Guide[i] > 1 {
			s.Guide[i] = 1
		}
	}
	seen := make(map[uint32]struct{}, len(s.Missions))
	kept := s.Missions[:0:0]
	for _, m := range s.Missions {
		if m.ID == 0 {
			continue
		}
		if _, dup := seen[m.ID]; dup {
			continue
		}
		seen[m.ID] = struct{}{}
		if m.Goal == 0 {
			m.Goal = 1
		}
		if m.Cleared && m.Progress < m.Goal {
			m.Progress = m.Goal
		}
		if m.Progress > m.Goal {
			m.Progress = m.Goal
		}
		kept = append(kept, m)
	}
	s.Missions = kept
	if len(s.Missions) > MissionSlots {
		s.Missions = s.Missions[:MissionSlots]
	}
	return s
}

// Mission 按 id 查找，返回下标。
func (s State) Mission(id uint32) (int, bool) {
	for i := range s.Missions {
		if s.Missions[i].ID == id {
			return i, true
		}
	}
	return -1, false
}

// ClearedCount 是已达成并已领取的任务数。已证：它等于 NOTI1970 偏移 0 的
// u16（三份样本 9/10/11 与同帧 NOTI1800 中偏移 4 标志为 1 的条数逐次相等，
// 3/3 命中），所以 NOTI1970 的计数直接从状态算出，不另立计数器。
func (s State) ClearedCount() uint32 {
	var n uint32
	for _, m := range s.Missions {
		if m.Cleared && m.Claimed {
			n++
		}
	}
	if n > MaxClearedCount {
		return MaxClearedCount
	}
	return n
}

// GuideFlagAt 读取一个引导标志位。越界返回 false，不 panic。
func (s State) GuideFlagAt(index int) bool {
	if index < 0 || index >= len(s.Guide) {
		return false
	}
	return s.Guide[index] != 0
}
