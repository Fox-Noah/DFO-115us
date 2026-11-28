package returnsys

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// EventKind 是跨系统事件类型。任务、出售、分解、副本结算只提交事件，
// 不直接改回归状态。
type EventKind uint32

const (
	EventUnknown EventKind = 0
	// EventQuestComplete 完成任务。
	EventQuestComplete EventKind = 1
	// EventDungeonClear 副本通关/结算。
	EventDungeonClear EventKind = 2
	// EventSellItem 出售装备。
	EventSellItem EventKind = 3
	// EventDisjointItem 分解装备。
	EventDisjointItem EventKind = 4
	// EventPickupItem 拾取物品。
	EventPickupItem EventKind = 5
	// EventSkillLearn 学习技能（CMD29 BUY_SKILL）。
	EventSkillLearn EventKind = 6
)

func (k EventKind) String() string {
	switch k {
	case EventQuestComplete:
		return "quest_complete"
	case EventDungeonClear:
		return "dungeon_clear"
	case EventSellItem:
		return "sell_item"
	case EventDisjointItem:
		return "disjoint_item"
	case EventPickupItem:
		return "pickup_item"
	case EventSkillLearn:
		return "skill_learn"
	}
	return "unknown"
}

// MissionRule 定义一条回归任务由什么事件推进、需要多少次。
type MissionRule struct {
	ID   uint32    `json:"id"`
	Kind EventKind `json:"kind"`
	Goal uint32    `json:"goal"`
}

// Config 是回归系统的服务端配置。任务表与引导选择子都不写死在代码路径里，
// 便于按客户端版本调整。
type Config struct {
	// Version 是下发到客户端的版本字段。它在抓包里没有任何已证的下发位置
	// （NOTI1799 未解析），这里只作为服务端自有版本记录，默认 0。
	Version uint32 `json:"version"`
	// SeasonID 是回归活动期数，同上，语义与下发位置未知，默认 0。
	SeasonID uint32 `json:"season_id"`
	// MissionList 是回归任务清单，决定 NOTI1800 里出现哪些任务槽、以什么顺序
	// 出现。默认值来自本批次唯一一批抓包观测到的 20 个 id（升序）。它只定义
	// 清单形状，不含推进规则：清单里的任务在没有任何 Rules 命中时永远保持
	// "未达成且未领取"。
	MissionList []uint32 `json:"mission_list"`
	// Rules 是推进规则表，把事件类型映射到清单里的某个任务。
	// 默认只包含两条本批次有包体证据的规则：
	//   331 ← EventDisjointItem（t=598.2371 C2S 26 分解 → t=598.3190 NOTI1800
	//                            中 331 由 (0,0) 翻为 (1,1) → NOTI1970 计数 10→11）
	//   332 ← EventSkillLearn  （t=256.7444 C2S 29 买技能 → t=256.7614 NOTI1800
	//                            中 332 由 (0,0) 翻为 (1,1) → NOTI1970 计数 9→10）
	// 两条规则都是"该窗口里唯一变化的记录 + 最近的前置 C2S"这一强度，没有第二
	// 组独立样本；其余 18 个 id 在抓包里没有任何可归因的触发行为，因此不写规则。
	Rules []MissionRule `json:"rules"`
	// GuideSelectors 把 CMD1759 请求偏移 4 的选择子映射到 NOTI1802 的字节下标。
	//
	// 默认**故意为空**。本批次只有 1 组样本支持任何映射：t=716.3113 C2S 1759
	// （偏移 4 = 0x00006100）之后 20ms，t=716.3318 的 NOTI1802 与登录时那一份
	// 相比只有第 161 字节由 0 变 1；但同一窗口里 716.2471 还有 C2S 585 / 2498，
	// 无法排除由它们触发。单组样本不足以把它写成默认行为，所以这里只留一个
	// 可显式开启的开关；填上 {0x6100: 161} 即复现该观测。
	//
	// 只按偏移 4 索引；偏移 0 是否参与判定未知。
	GuideSelectors map[uint32]int `json:"guide_selectors"`
	// EligibleByDefault 决定全新状态默认是否有资格。false 时不误判为已领取，
	// 之后仍可通过 GrantEligibility 授予，不会永久不可参与。
	EligibleByDefault bool `json:"eligible_by_default"`
}

// DefaultConfig 返回只由本批次证据支撑的默认配置。
func DefaultConfig() Config {
	return Config{
		MissionList: append([]uint32(nil), ObservedMissionIDs...),
		Rules: []MissionRule{
			{ID: 331, Kind: EventDisjointItem, Goal: 1},
			{ID: 332, Kind: EventSkillLearn, Goal: 1},
		},
		GuideSelectors: map[uint32]int{},
	}
}

// ObservedMissionIDs 是 gf115-20260921-longflow 三份 NOTI1800（t=38.0134 /
// 256.7614 / 598.3190）解压后 1200 字节里出现过的全部任务 id，三次完全一致
// 且位置不变，因此它是清单数据事实，不是推进规则。
var ObservedMissionIDs = []uint32{
	331, 332, 334, 335, 336, 337, 338, 339, 340, 341,
	342, 343, 344, 346, 347, 348, 349, 353, 354, 355,
}

func LoadConfig(path string) (Config, error) {
	c := DefaultConfig()
	if path == "" {
		return c, nil
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return c, e
	}
	if e = json.Unmarshal(b, &c); e != nil {
		return c, e
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	if len(c.MissionList) > MissionSlots {
		return fmt.Errorf("too many return system missions: %d", len(c.MissionList))
	}
	listed := make(map[uint32]struct{}, len(c.MissionList))
	for _, id := range c.MissionList {
		if id == 0 {
			return fmt.Errorf("return system mission id must not be zero")
		}
		if _, dup := listed[id]; dup {
			return fmt.Errorf("duplicate return system mission %d", id)
		}
		listed[id] = struct{}{}
	}
	if len(c.Rules) > MissionSlots {
		return fmt.Errorf("too many return system mission rules: %d", len(c.Rules))
	}
	seen := make(map[uint32]struct{}, len(c.Rules))
	for _, r := range c.Rules {
		if r.ID == 0 {
			return fmt.Errorf("return system mission rule id must not be zero")
		}
		if r.Kind == EventUnknown {
			return fmt.Errorf("return system mission %d has unknown event kind", r.ID)
		}
		if _, dup := seen[r.ID]; dup {
			return fmt.Errorf("duplicate return system mission rule %d", r.ID)
		}
		seen[r.ID] = struct{}{}
	}
	for selector, index := range c.GuideSelectors {
		if index < 0 || index >= GuideFlagBytes {
			return fmt.Errorf("return system guide selector %#x maps out of range: %d", selector, index)
		}
	}
	return nil
}

// ruleFor 返回匹配事件类型的第一条规则。MissionID 不为 0 时优先精确匹配。
func (c Config) ruleFor(kind EventKind, missionID uint32) (MissionRule, bool) {
	if missionID != 0 {
		for _, r := range c.Rules {
			if r.ID == missionID {
				return r, true
			}
		}
		return MissionRule{}, false
	}
	for _, r := range c.Rules {
		if r.Kind == kind {
			return r, true
		}
	}
	return MissionRule{}, false
}

// materialize 把清单与规则里的任务补齐进状态，缺失的按未达成、未领取初始化。
// 已有记录一律保持原值：补齐动作永远不能把旧角色写成已达成。
//
// 排列顺序按 id 升序，与三份样本逐槽一致（样本里 331<332<334<...<355）。
func (c Config) materialize(s State) State {
	s = s.normalized()
	add := func(id uint32, goal uint32) {
		if id == 0 {
			return
		}
		if _, ok := s.Mission(id); ok {
			return
		}
		if goal == 0 {
			goal = 1
		}
		s.Missions = append(s.Missions, Mission{ID: id, Goal: goal})
	}
	// 先按规则登记（规则带明确目标计数），再补清单里其余的任务。
	for _, r := range c.Rules {
		add(r.ID, r.Goal)
	}
	for _, id := range c.MissionList {
		add(id, 1)
	}
	sort.SliceStable(s.Missions, func(i, j int) bool { return s.Missions[i].ID < s.Missions[j].ID })
	return s.normalized()
}
