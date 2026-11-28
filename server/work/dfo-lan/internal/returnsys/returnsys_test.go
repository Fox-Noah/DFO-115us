package returnsys

import (
	"context"
	"encoding/binary"
	"errors"
	"sync"
	"testing"

	"dfolan/internal/game/protocol"
)

func testService(t *testing.T) (*Service, *MemoryRepository) {
	t.Helper()
	repo := NewMemoryRepository()
	svc, e := NewService(repo, DefaultConfig())
	if e != nil {
		t.Fatal(e)
	}
	return svc, repo
}

func TestNewStateDefaultsAreBackwardCompatible(t *testing.T) {
	st := NewState(7)
	if len(st.Guide) != GuideFlagBytes {
		t.Fatalf("guide length %d", len(st.Guide))
	}
	for i, b := range st.Guide {
		if b != 0 {
			t.Fatalf("guide flag %d defaults to %d; old characters must not look already-read", i, b)
		}
	}
	if st.Eligible {
		t.Fatal("new characters must not be eligible by default")
	}
	if st.ClearedCount() != 0 {
		t.Fatal("new characters must not look already claimed")
	}
	if len(st.Missions) != 0 {
		t.Fatalf("new state has %d missions", len(st.Missions))
	}
}

func TestEnsureMaterializesMissionListWithoutClaiming(t *testing.T) {
	svc, _ := testService(t)
	st, e := svc.Ensure(context.Background(), 11)
	if e != nil {
		t.Fatal(e)
	}
	// 清单必须与三份样本观测到的 20 条、升序一致：NOTI1800 的槽位形状由它决定。
	if len(st.Missions) != len(ObservedMissionIDs) {
		t.Fatalf("mission count %d, want %d", len(st.Missions), len(ObservedMissionIDs))
	}
	for i, m := range st.Missions {
		if m.ID != ObservedMissionIDs[i] {
			t.Fatalf("mission %d = %d, want %d (notice must be ascending)", i, m.ID, ObservedMissionIDs[i])
		}
		if m.Cleared || m.Claimed || m.Progress != 0 {
			t.Fatalf("materialized mission must be untouched: %+v", m)
		}
	}
	// 重复 Ensure 不复制任务、不改状态。
	again, e := svc.Ensure(context.Background(), 11)
	if e != nil {
		t.Fatal(e)
	}
	if len(again.Missions) != len(ObservedMissionIDs) {
		t.Fatalf("ensure is not idempotent: %d missions", len(again.Missions))
	}
	if again.ClearedCount() != 0 {
		t.Fatalf("old character looks already claimed: %d", again.ClearedCount())
	}
}

func TestApplyEventAdvancesOnceOnly(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	if _, e := svc.GrantEligibility(ctx, 21, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	res, e := svc.ApplyEvent(ctx, 21, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"})
	if e != nil {
		t.Fatal(e)
	}
	if !res.Advanced || res.Cleared != 331 || res.MissionID != 331 {
		t.Fatalf("first apply %+v", res)
	}
	// 同一次行为重复提交：至多推进一次。
	if _, e = svc.ApplyEvent(ctx, 21, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"}); !errors.Is(e, ErrDuplicateEvent) {
		t.Fatalf("duplicate apply error = %v", e)
	}
	// 另一次分解是新的去重键，但任务已达成，不再推进。
	res2, e := svc.ApplyEvent(ctx, 21, Event{Kind: EventDisjointItem, DedupKey: "disjoint:2"})
	if e != nil {
		t.Fatal(e)
	}
	if res2.Advanced || res2.Cleared != 0 {
		t.Fatalf("completed mission must not advance again: %+v", res2)
	}
	st, e := svc.Ensure(ctx, 21)
	if e != nil {
		t.Fatal(e)
	}
	if st.ClearedCount() != 1 {
		t.Fatalf("cleared count %d", st.ClearedCount())
	}
}

func TestApplyEventRejectsUnusableInput(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	if _, e := svc.ApplyEvent(ctx, 0, Event{Kind: EventDisjointItem, DedupKey: "x"}); e == nil {
		t.Fatal("zero character accepted")
	}
	if _, e := svc.ApplyEvent(ctx, 31, Event{Kind: EventDisjointItem}); !errors.Is(e, ErrInvalidEvent) {
		t.Fatalf("missing dedup key error = %v", e)
	}
	if _, e := svc.ApplyEvent(ctx, 31, Event{DedupKey: "x"}); !errors.Is(e, ErrInvalidEvent) {
		t.Fatalf("missing kind error = %v", e)
	}
	if _, e := svc.GrantEligibility(ctx, 31, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.ApplyEvent(ctx, 31, Event{Kind: EventSellItem, DedupKey: "sell:1"}); !errors.Is(e, ErrNoMissionRule) {
		t.Fatalf("no rule error = %v", e)
	}
}

func TestApplyEventWithoutEligibilityDoesNothing(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	res, e := svc.ApplyEvent(ctx, 41, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"})
	if e != nil {
		t.Fatal(e)
	}
	if res.Advanced || res.Cleared != 0 {
		t.Fatalf("ineligible character advanced: %+v", res)
	}
	st, _ := svc.Ensure(ctx, 41)
	if st.ClearedCount() != 0 {
		t.Fatal("ineligible character got a clear")
	}
}

func TestApplyEventCommitFailureLeavesStateIntact(t *testing.T) {
	svc, repo := testService(t)
	ctx := context.Background()
	if _, e := svc.GrantEligibility(ctx, 51, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	before, _ := svc.Ensure(ctx, 51)
	repo.SetFailure(true)
	if _, e := svc.ApplyEvent(ctx, 51, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"}); e == nil {
		t.Fatal("commit failure not reported")
	}
	repo.SetFailure(false)
	after, _ := svc.Ensure(ctx, 51)
	if after.ClearedCount() != before.ClearedCount() {
		t.Fatal("half-applied state survived a failed commit")
	}
	// 失败后重试应当成功：去重键没有被失败提交消耗掉。
	res, e := svc.ApplyEvent(ctx, 51, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"})
	if e != nil || !res.Advanced {
		t.Fatalf("retry after failure: %+v %v", res, e)
	}
}

func TestConcurrentIdenticalEventsAdvanceOnce(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	if _, e := svc.GrantEligibility(ctx, 61, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	// 目标 3 次，抢同一去重键的并发提交只能算一次。
	cfg := DefaultConfig()
	cfg.Rules = []MissionRule{{ID: 331, Kind: EventDisjointItem, Goal: 3}}
	svc2, e := NewService(NewMemoryRepository(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = svc2.GrantEligibility(ctx, 62, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	advanced := 0
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := svc2.ApplyEvent(ctx, 62, Event{Kind: EventDisjointItem, DedupKey: "disjoint:same", Amount: 1})
			if err == nil && res.Advanced {
				mu.Lock()
				advanced++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if advanced != 1 {
		t.Fatalf("concurrent identical events advanced %d times", advanced)
	}
	st, _ := svc2.Ensure(ctx, 62)
	if st.Missions[0].Progress != 1 || st.ClearedCount() != 0 {
		t.Fatalf("state after concurrent submit %+v", st.Missions)
	}
	_ = svc
}

func TestOpenReflectsRealEligibility(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	req := protocol.ReturnSystemRequest{SelectorA: 0x900, SelectorB: 0x6100}
	// 无资格：结果位必须是 0，不能回固定成功包，也不能推 Guide。
	res, e := svc.Open(ctx, 71, req)
	if e != nil {
		t.Fatal(e)
	}
	if res.Response.Result != 0 || res.Eligible || res.SendGuide || len(res.Guide) != 0 {
		t.Fatalf("ineligible open %+v", res)
	}
	if len(res.Ack) != protocol.ReturnSystemResponseSize || res.Ack[0] != 0 {
		t.Fatalf("ineligible ack % x", res.Ack)
	}
	if _, e = svc.GrantEligibility(ctx, 71, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	res, e = svc.Open(ctx, 71, req)
	if e != nil {
		t.Fatal(e)
	}
	if res.Response.Result != 1 || !res.Eligible || !res.SendGuide {
		t.Fatalf("eligible open %+v", res)
	}
	if len(res.Ack) != protocol.ReturnSystemResponseSize {
		t.Fatalf("ack length %d", len(res.Ack))
	}
	if len(res.Guide) != GuideFlagBytes {
		t.Fatalf("guide length %d", len(res.Guide))
	}
	// 应答必须回显请求的两个选择子，且不复刻样本里未知的偏移 12/16 常量。
	if res.Response.SelectorA != req.SelectorA || res.Response.SelectorB != req.SelectorB {
		t.Fatal("response must echo request selectors")
	}
	if res.Response.UnknownA != 0 || res.Response.UnknownB != 0 {
		t.Fatal("unknown fields must not carry sample constants")
	}
	if got := binary.LittleEndian.Uint32(res.Ack[4:8]); got != req.SelectorA {
		t.Fatalf("ack selector A = %#x", got)
	}
	if got := binary.LittleEndian.Uint32(res.Ack[8:12]); got != req.SelectorB {
		t.Fatalf("ack selector B = %#x", got)
	}
	for _, off := range []int{20, 24, 28} {
		if binary.LittleEndian.Uint32(res.Ack[off:off+4]) != 0 {
			t.Fatalf("ack offset %d must stay zero", off)
		}
	}
}

// 单组样本不足以把 0x6100 → 第 161 字节 写进默认行为；默认配置必须什么都不翻。
func TestDefaultConfigDoesNotInventGuideMapping(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	if _, e := svc.GrantEligibility(ctx, 72, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	res, e := svc.Open(ctx, 72, protocol.ReturnSystemRequest{SelectorA: 0x900, SelectorB: 0x6100})
	if e != nil {
		t.Fatal(e)
	}
	if res.GuideFlipped != -1 {
		t.Fatalf("default config flipped guide flag %d", res.GuideFlipped)
	}
	st, _ := svc.Ensure(ctx, 72)
	if st.GuideFlagAt(161) {
		t.Fatal("default config fabricated the single-sample guide mapping")
	}
}

// 显式配置后才复现观测到的映射，并且幂等。
func TestConfiguredGuideSelectorIsIdempotent(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GuideSelectors = map[uint32]int{0x6100: 161}
	svc, e := NewService(NewMemoryRepository(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	req := protocol.ReturnSystemRequest{SelectorA: 0x900, SelectorB: 0x6100}
	if _, e = svc.GrantEligibility(ctx, 73, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	res, e := svc.Open(ctx, 73, req)
	if e != nil {
		t.Fatal(e)
	}
	if res.GuideFlipped != 161 {
		t.Fatalf("guide flag flipped = %d", res.GuideFlipped)
	}
	if len(res.Guide) != GuideFlagBytes || res.Guide[161] != 1 {
		t.Fatal("guide notice must carry the flipped flag")
	}
	// 再次打开同一个选择子：幂等，不重复置位。
	res2, e := svc.Open(ctx, 73, req)
	if e != nil {
		t.Fatal(e)
	}
	if res2.GuideFlipped != -1 {
		t.Fatalf("guide flag flipped twice: %d", res2.GuideFlipped)
	}
	st, _ := svc.Ensure(ctx, 73)
	if !st.GuideFlagAt(161) {
		t.Fatal("guide flag did not persist")
	}
}

func TestSnapshotMatchesPersistedState(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	if _, e := svc.GrantEligibility(ctx, 81, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.ApplyEvent(ctx, 81, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"}); e != nil {
		t.Fatal(e)
	}
	st, _ := svc.Ensure(ctx, 81)
	snap, e := SnapshotOf(st)
	if e != nil {
		t.Fatal(e)
	}
	if len(snap.Mission) != MissionPayload {
		t.Fatalf("mission notice length %d", len(snap.Mission))
	}
	if len(snap.Guide) != GuideFlagBytes {
		t.Fatalf("guide notice length %d", len(snap.Guide))
	}
	if len(snap.Reward) != 32 {
		t.Fatalf("reward notice length %d", len(snap.Reward))
	}
	// NOTI1970 的计数必须与 NOTI1800 快照里达成并领取的条数一致（已证关系）。
	records, e := protocol.DecodeReturnSystemMission(snap.Mission)
	if e != nil {
		t.Fatal(e)
	}
	cleared := 0
	for _, r := range records {
		if r.Cleared && r.Claimed {
			cleared++
		}
	}
	if got := binary.LittleEndian.Uint16(snap.Reward[0:2]); uint32(got) != uint32(cleared) {
		t.Fatalf("NOTI1970 count %d != NOTI1800 cleared %d", got, cleared)
	}
	if cleared != 1 {
		t.Fatalf("cleared count %d", cleared)
	}
}

func TestRestartRecoveryKeepsSameSnapshot(t *testing.T) {
	repo := NewMemoryRepository()
	cfg := DefaultConfig()
	svc, e := NewService(repo, cfg)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	if _, e = svc.GrantEligibility(ctx, 91, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	if _, e = svc.ApplyEvent(ctx, 91, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"}); e != nil {
		t.Fatal(e)
	}
	if _, e = svc.MarkGuide(ctx, 91, 161); e != nil {
		t.Fatal(e)
	}
	before, _ := SnapshotOf(mustEnsure(t, svc, 91))

	// 模拟服务端重启：换一个 Service，用同一个 Repository。
	restarted, e := NewService(repo, cfg)
	if e != nil {
		t.Fatal(e)
	}
	after, _ := SnapshotOf(mustEnsure(t, restarted, 91))
	if string(before.Mission) != string(after.Mission) {
		t.Fatal("mission notice changed across restart")
	}
	if string(before.Guide) != string(after.Guide) {
		t.Fatal("guide notice changed across restart")
	}
	if string(before.Reward) != string(after.Reward) {
		t.Fatal("reward notice changed across restart")
	}
	// 重启后重复提交同一行为仍然只算一次。
	if _, e = restarted.ApplyEvent(ctx, 91, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"}); !errors.Is(e, ErrDuplicateEvent) {
		t.Fatalf("duplicate after restart: %v", e)
	}
}

func TestOldCharacterRowIsNeverTreatedAsClaimed(t *testing.T) {
	repo := NewMemoryRepository()
	// 模拟"迁移前就存在的角色行"：没有任何回归系统状态。
	svc, e := NewService(repo, DefaultConfig())
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	st, e := svc.Ensure(ctx, 101)
	if e != nil {
		t.Fatal(e)
	}
	if st.Eligible || st.ClearedCount() != 0 || st.GuideFlagAt(161) {
		t.Fatalf("old character default %+v", st)
	}
	// 迁移可重复执行。
	for i := 0; i < 3; i++ {
		if _, e = svc.Ensure(ctx, 101); e != nil {
			t.Fatal(e)
		}
	}
	// 之后仍可授予资格，不是永久不可参与。
	if _, e = svc.GrantEligibility(ctx, 101, true, 1, 1); e != nil {
		t.Fatal(e)
	}
	st, _ = svc.Ensure(ctx, 101)
	if !st.Eligible || st.Version != 1 || st.SeasonID != 1 {
		t.Fatalf("granted eligibility %+v", st)
	}
	if st.ClearedCount() != 0 {
		t.Fatal("granting eligibility must not grant rewards")
	}
}

func TestConfigValidation(t *testing.T) {
	c := DefaultConfig()
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
	c.Rules = append(c.Rules, MissionRule{ID: 331, Kind: EventDisjointItem, Goal: 1})
	if e := c.Validate(); e == nil {
		t.Fatal("duplicate rule accepted")
	}
	c = DefaultConfig()
	c.GuideSelectors[0x1] = GuideFlagBytes
	if e := c.Validate(); e == nil {
		t.Fatal("out of range guide selector accepted")
	}
	c = DefaultConfig()
	c.Rules = []MissionRule{{ID: 1}}
	if e := c.Validate(); e == nil {
		t.Fatal("unknown event kind accepted")
	}
	if _, e := NewService(NewMemoryRepository(), Config{Rules: []MissionRule{{ID: 0, Kind: EventSellItem}}}); e == nil {
		t.Fatal("invalid config accepted by service")
	}
	if _, e := NewService(nil, DefaultConfig()); !errors.Is(e, ErrNoRepository) {
		t.Fatalf("nil repository error = %v", e)
	}
}

func mustEnsure(t *testing.T, svc *Service, id int64) State {
	t.Helper()
	st, e := svc.Ensure(context.Background(), id)
	if e != nil {
		t.Fatal(e)
	}
	return st
}

// 没有真实进度变化时不得生成通知：否则客户端会看到"虚假的增长"。
func TestNoNoticeWithoutRealProgress(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	if _, e := svc.GrantEligibility(ctx, 111, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	first, e := svc.ApplyEvent(ctx, 111, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"})
	if e != nil {
		t.Fatal(e)
	}
	if first.Notice == nil {
		t.Fatal("first clear must produce NOTI1800 + NOTI1970")
	}
	if len(first.Notice.Mission) != MissionPayload || len(first.Notice.Reward) != 32 {
		t.Fatalf("notice sizes %d / %d", len(first.Notice.Mission), len(first.Notice.Reward))
	}
	// 已达成后再来一次同类型行为（新去重键）：不推进，也就不能发通知。
	second, e := svc.ApplyEvent(ctx, 111, Event{Kind: EventDisjointItem, DedupKey: "disjoint:2"})
	if e != nil {
		t.Fatal(e)
	}
	if second.Advanced || second.Notice != nil {
		t.Fatalf("no-op event produced a notice: %+v", second)
	}
	// 无资格角色的行为同样不发通知。
	third, e := svc.ApplyEvent(ctx, 112, Event{Kind: EventDisjointItem, DedupKey: "disjoint:3"})
	if e != nil {
		t.Fatal(e)
	}
	if third.Advanced || third.Notice != nil {
		t.Fatalf("ineligible event produced a notice: %+v", third)
	}
}

// 分解推进 331、学技能推进 332：两条规则都来自抓包窗口里"唯一变化的记录 + 最近
// 的前置 C2S"。互不串台。
func TestDisjointAndSkillRulesDoNotCrossTalk(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	if _, e := svc.GrantEligibility(ctx, 121, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	skill, e := svc.ApplyEvent(ctx, 121, Event{Kind: EventSkillLearn, DedupKey: "skill:1"})
	if e != nil {
		t.Fatal(e)
	}
	if skill.MissionID != 332 || skill.Cleared != 332 {
		t.Fatalf("skill learn advanced %+v", skill)
	}
	disjoint, e := svc.ApplyEvent(ctx, 121, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"})
	if e != nil {
		t.Fatal(e)
	}
	if disjoint.MissionID != 331 || disjoint.Cleared != 331 {
		t.Fatalf("disjoint advanced %+v", disjoint)
	}
	st, _ := svc.Ensure(ctx, 121)
	if st.ClearedCount() != 2 {
		t.Fatalf("cleared count %d", st.ClearedCount())
	}
	// 规则表里没有的事件类型必须显式报错，不能被吞成"无事发生"。
	if _, e = svc.ApplyEvent(ctx, 121, Event{Kind: EventSellItem, DedupKey: "sell:1"}); !errors.Is(e, ErrNoMissionRule) {
		t.Fatalf("sell must be unmapped here: %v", e)
	}
}

// 重复"领取"路径：本批次没有任何客户端领奖请求，达成与领取在同一次提交里一起
// 翻转。这条测试锁住"已达成的任务不会被重复领取、计数不会重复增长"。
func TestClearedMissionIsNeverReclaimed(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	if _, e := svc.GrantEligibility(ctx, 131, true, 0, 0); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.ApplyEvent(ctx, 131, Event{Kind: EventDisjointItem, DedupKey: "disjoint:1"}); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 5; i++ {
		key := "disjoint:retry:" + string(rune('a'+i))
		res, e := svc.ApplyEvent(ctx, 131, Event{Kind: EventDisjointItem, DedupKey: key})
		if e != nil {
			t.Fatal(e)
		}
		if res.Cleared != 0 || res.Advanced || res.Notice != nil {
			t.Fatalf("reclaim attempt %d changed state: %+v", i, res)
		}
	}
	st, _ := svc.Ensure(ctx, 131)
	if st.ClearedCount() != 1 {
		t.Fatalf("cleared count %d after repeated attempts", st.ClearedCount())
	}
	m, _ := st.Mission(331)
	if !st.Missions[m].Cleared || !st.Missions[m].Claimed {
		t.Fatal("mission 331 lost its flags")
	}
	// NOTI1970 的计数也必须还是 1。
	if got := binary.LittleEndian.Uint16(ClearRewardNotice(st)[0:2]); got != 1 {
		t.Fatalf("NOTI1970 count %d", got)
	}
}

// 从状态生成的 NOTI1800 必须与抓包同形状：20 条非空槽、升序、其余整槽为零。
func TestMissionNoticeShapeMatchesCaptureOrder(t *testing.T) {
	svc, _ := testService(t)
	ctx := context.Background()
	st, e := svc.Ensure(ctx, 141)
	if e != nil {
		t.Fatal(e)
	}
	body, e := MissionNotice(st)
	if e != nil {
		t.Fatal(e)
	}
	if len(body) != MissionPayload {
		t.Fatalf("payload length %d", len(body))
	}
	var ids []uint32
	for i := 0; i < MissionSlots; i++ {
		off := i * MissionRecord
		id := binary.LittleEndian.Uint32(body[off : off+4])
		if id == 0 {
			for j := off; j < off+MissionRecord; j++ {
				if body[j] != 0 {
					t.Fatalf("empty slot %d is not zero filled", i)
				}
			}
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) != len(ObservedMissionIDs) {
		t.Fatalf("notice carries %d missions, capture has %d", len(ids), len(ObservedMissionIDs))
	}
	for i := range ids {
		if ids[i] != ObservedMissionIDs[i] {
			t.Fatalf("notice mission %d = %d, want %d", i, ids[i], ObservedMissionIDs[i])
		}
	}
	// 未达成时 NOTI1970 计数为 0，不得复制样本里的 9/10/11。
	if got := binary.LittleEndian.Uint16(ClearRewardNotice(st)[0:2]); got != 0 {
		t.Fatalf("fresh character NOTI1970 count %d", got)
	}
}
