package returnsys

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"dfolan/internal/game/protocol"
)

// ErrNoRepository / ErrInvalidEvent 等是调用方必须处理的显式失败，
// 不用"静默吞掉"来代替缺失状态。
var (
	ErrNoRepository   = errors.New("return system repository is not configured")
	ErrInvalidEvent   = errors.New("return system event is invalid")
	ErrNoMissionRule  = errors.New("no return system mission matches this event")
	ErrUnknownMission = errors.New("return system mission is unknown")
	ErrDuplicateEvent = errors.New("return system event was already applied")
)

// Repository 由 internal/storage 实现。Commit 必须把状态与去重键放进同一个
// 事务：去重键撞主键即整笔回滚，保证"一次行为至多推进一次"。
type Repository interface {
	Load(ctx context.Context, characterID int64) (State, bool, error)
	Commit(ctx context.Context, st State, dedupKeys []string) (bool, error)
}

// Service 是回归系统的唯一所有者。
type Service struct {
	repo Repository
	cfg  Config

	mu      sync.Mutex
	commits map[int64]*sync.Mutex
}

func NewService(repo Repository, cfg Config) (*Service, error) {
	if repo == nil {
		return nil, ErrNoRepository
	}
	if e := cfg.Validate(); e != nil {
		return nil, e
	}
	return &Service{repo: repo, cfg: cfg, commits: make(map[int64]*sync.Mutex)}, nil
}

// Config 返回当前生效配置，供整合会话核对。
func (s *Service) Config() Config { return s.cfg }

func (s *Service) lock(characterID int64) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.commits == nil {
		s.commits = make(map[int64]*sync.Mutex)
	}
	m, ok := s.commits[characterID]
	if !ok {
		m = &sync.Mutex{}
		s.commits[characterID] = m
	}
	return m
}

// Ensure 取回角色状态；首次访问时按配置补齐任务表。旧角色走同一条路径，
// 不会因为缺行而报错，也不会被写成已领取。
func (s *Service) Ensure(ctx context.Context, characterID int64) (State, error) {
	if characterID <= 0 {
		return State{}, fmt.Errorf("invalid character id")
	}
	m := s.lock(characterID)
	m.Lock()
	defer m.Unlock()
	return s.ensure(ctx, characterID)
}

func (s *Service) ensure(ctx context.Context, characterID int64) (State, error) {
	st, found, e := s.repo.Load(ctx, characterID)
	if e != nil {
		return State{}, e
	}
	if !found {
		st = s.cfg.materialize(NewState(characterID))
		st.Eligible = s.cfg.EligibleByDefault
		st.Version = s.cfg.Version
		st.SeasonID = s.cfg.SeasonID
		if _, e = s.repo.Commit(ctx, st, nil); e != nil {
			return State{}, e
		}
		return st, nil
	}
	filled := s.cfg.materialize(st)
	filled.Eligible = st.Eligible
	filled.Version = st.Version
	filled.SeasonID = st.SeasonID
	if !sameMissions(filled.Missions, st.Missions) {
		if _, e = s.repo.Commit(ctx, filled, nil); e != nil {
			return State{}, e
		}
	}
	return filled, nil
}

// Event 是一次外部行为。DedupKey 必填：没有去重键就无法保证"一次行为至多
// 推进一次"，宁可拒绝也不放行。
type Event struct {
	Kind EventKind
	// DedupKey 由调用方给出且在同角色内唯一，例如 "disjoint:slots:27:tx:8812"。
	DedupKey string
	// Amount 是本次推进量，0 视为 1。
	Amount uint32
	// MissionID 为 0 时按事件类型自动挑第一条匹配规则。
	MissionID uint32
}

// EventNotice 是本次提交后必须下发的通知内容，由提交后的真实状态生成。
// Mission 发送前需 zlib 压缩，Reward 为明文。
type EventNotice struct {
	Mission []byte // NOTI1800
	Reward  []byte // NOTI1970
}

// EventResult 说明本次提交的实际效果。通知只能由返回的 State 生成。
type EventResult struct {
	State State
	// Advanced 表示本次确实推进了进度。
	Advanced bool
	// Cleared 是本次达成并置为已领取的任务 id，0 表示未跨越目标。
	Cleared uint32
	// MissionID 是被推进的任务 id。
	MissionID uint32
	// Notice 非 nil 表示状态确实发生了变化，调用方必须按 NOTI1800 → NOTI1970
	// 的顺序下发；没有推进时不生成，避免发出虚假的增长。
	Notice *EventNotice
}

// ApplyEvent 是供任务、出售、分解、副本结算调用的领域接口。
func (s *Service) ApplyEvent(ctx context.Context, characterID int64, ev Event) (EventResult, error) {
	if characterID <= 0 {
		return EventResult{}, fmt.Errorf("invalid character id")
	}
	if ev.Kind == EventUnknown || ev.DedupKey == "" {
		return EventResult{}, ErrInvalidEvent
	}
	m := s.lock(characterID)
	m.Lock()
	defer m.Unlock()

	st, e := s.ensure(ctx, characterID)
	if e != nil {
		return EventResult{}, e
	}
	if !st.Eligible {
		// 无资格不是错误：不推进、不发通知、不改状态，也不消耗去重键
		// （此时没有任何进度被记下，之后获得资格再提交同类行为仍可计数）。
		return EventResult{State: st}, nil
	}
	rule, ok := s.cfg.ruleFor(ev.Kind, ev.MissionID)
	if !ok {
		return EventResult{State: st}, ErrNoMissionRule
	}
	index, ok := st.Mission(rule.ID)
	if !ok {
		return EventResult{State: st}, ErrUnknownMission
	}
	amount := ev.Amount
	if amount == 0 {
		amount = 1
	}
	next := st
	next.Missions = append([]Mission(nil), st.Missions...)
	advanced := false
	// 已达成的任务不再推进；未达成的按 Amount 累加并封顶到目标。
	if !next.Missions[index].Cleared && amount > 0 {
		advanced = true
		next.Missions[index].Progress += amount
		if next.Missions[index].Progress > next.Missions[index].Goal {
			next.Missions[index].Progress = next.Missions[index].Goal
		}
	}
	cleared := uint32(0)
	if !next.Missions[index].Cleared && next.Missions[index].Progress >= next.Missions[index].Goal {
		next.Missions[index].Cleared = true
		// 抓包里达成与领取总是一起翻转（0/0 → 1/1），领取不做二次请求。
		next.Missions[index].Claimed = true
		cleared = rule.ID
	}
	// 无论是否真的推进，合法事件都消耗一次去重键：这是"一次行为至多推进
	// 一次"唯一的判定点，必须与状态写入同一事务。
	applied, e := s.repo.Commit(ctx, next, []string{ev.DedupKey})
	if e != nil {
		return EventResult{State: st}, e
	}
	if !applied {
		// 去重键已被消费过：本次行为此前已处理，状态保持提交前的值。
		return EventResult{State: st, MissionID: rule.ID}, ErrDuplicateEvent
	}
	res := EventResult{State: next, Advanced: advanced, Cleared: cleared, MissionID: rule.ID}
	if advanced {
		mission, e := MissionNotice(next)
		if e != nil {
			// 状态已经提交，通知构造失败不能把已提交的动作回成失败：
			// 调用方按 res.State 自行重算通知。
			return res, e
		}
		res.Notice = &EventNotice{Mission: mission, Reward: ClearRewardNotice(next)}
	}
	return res, nil
}

// Open 处理 CMD1759。返回值必须由真实资格决定，不复制样本常量。
//
// 抓包里的顺序是：C2S 1759 → NOTI1802 → C2S 1759 的 32 字节应答。因此有资格
// 时调用方应先发 Guide（需 zlib 压缩），再发 Ack（明文）。无资格时 Ack 的结果
// 位为 0，且不发 Guide；没有资格就绝不推送 1800/1802/1970。
type OpenResult struct {
	// Response 是 CMD1759 响应体，已按真实状态填好结果位与请求回显。
	Response protocol.ReturnSystemResponse
	// Ack 是 Response 的 32 字节编码，可直接作为 S2C 1759 正文发送。
	Ack []byte
	// Guide 是本次应下发的 NOTI1802 明文业务体（576 字节，发送前需 zlib 压缩）。
	Guide []byte
	// SendGuide 为 true 时要求先发 Guide 再发 Ack。
	SendGuide bool
	// Eligible 表示角色当前是否具备回归资格。
	Eligible bool
	// State 是提交后的状态，通知必须从它生成。
	State State
	// GuideFlipped 是本次因请求而置位的引导下标，-1 表示没有置位。
	GuideFlipped int
}

func (s *Service) Open(ctx context.Context, characterID int64, req protocol.ReturnSystemRequest) (OpenResult, error) {
	if characterID <= 0 {
		return OpenResult{}, fmt.Errorf("invalid character id")
	}
	m := s.lock(characterID)
	m.Lock()
	defer m.Unlock()

	st, e := s.ensure(ctx, characterID)
	if e != nil {
		return OpenResult{}, e
	}
	if !st.Eligible {
		resp := protocol.ReturnSystemResponse{SelectorA: req.SelectorA, SelectorB: req.SelectorB}
		return OpenResult{Response: resp, Ack: protocol.EncodeReturnSystemResponse(resp), State: st, GuideFlipped: -1}, nil
	}
	flipped := -1
	// GuideSelectors 默认为空；只有配置显式给出映射时才会因请求推进引导状态。
	// 单组样本不足以把它写成默认行为（见 Config.GuideSelectors 注释）。
	if index, ok := s.cfg.GuideSelectors[req.SelectorB]; ok {
		if st.Guide[index] == 0 {
			next := st
			next.Guide = append([]byte(nil), st.Guide...)
			next.Guide[index] = 1
			if _, e = s.repo.Commit(ctx, next, nil); e != nil {
				return OpenResult{State: st}, e
			}
			st = next
			flipped = index
		}
	}
	guide, e := GuideNotice(st)
	if e != nil {
		return OpenResult{State: st}, e
	}
	resp := protocol.ReturnSystemResponse{
		Result:    1,
		SelectorA: req.SelectorA,
		SelectorB: req.SelectorB,
	}
	return OpenResult{
		Response:     resp,
		Ack:          protocol.EncodeReturnSystemResponse(resp),
		Guide:        guide,
		SendGuide:    true,
		Eligible:     true,
		State:        st,
		GuideFlipped: flipped,
	}, nil
}

// GrantEligibility 授予或撤销资格。旧角色默认无资格，但这条路保证它不是
// 永久不可参与。重复调用幂等。
func (s *Service) GrantEligibility(ctx context.Context, characterID int64, eligible bool, version, season uint32) (State, error) {
	if characterID <= 0 {
		return State{}, fmt.Errorf("invalid character id")
	}
	m := s.lock(characterID)
	m.Lock()
	defer m.Unlock()
	st, e := s.ensure(ctx, characterID)
	if e != nil {
		return State{}, e
	}
	if st.Eligible == eligible && st.Version == version && st.SeasonID == season {
		return st, nil
	}
	next := st
	next.Missions = append([]Mission(nil), st.Missions...)
	next.Guide = append([]byte(nil), st.Guide...)
	next.Eligible = eligible
	next.Version = version
	next.SeasonID = season
	if _, e = s.repo.Commit(ctx, next, nil); e != nil {
		return st, e
	}
	return next, nil
}

// MarkGuide 置位一个引导标志。重复置位幂等，越界返回错误。
func (s *Service) MarkGuide(ctx context.Context, characterID int64, index int) (State, error) {
	if index < 0 || index >= GuideFlagBytes {
		return State{}, fmt.Errorf("return system guide index out of range: %d", index)
	}
	m := s.lock(characterID)
	m.Lock()
	defer m.Unlock()
	st, e := s.ensure(ctx, characterID)
	if e != nil {
		return State{}, e
	}
	if st.Guide[index] == 1 {
		return st, nil
	}
	next := st
	next.Missions = append([]Mission(nil), st.Missions...)
	next.Guide = append([]byte(nil), st.Guide...)
	next.Guide[index] = 1
	if _, e = s.repo.Commit(ctx, next, nil); e != nil {
		return st, e
	}
	return next, nil
}

func sameMissions(a, b []Mission) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
