package main

import (
	"bytes"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
	"encoding/binary"
	"testing"
	"time"
)

// 构造一支入座的队伍快照：n 名队员， Seats 里按 0..n-1 落座。
func aggregateTestRun(n int) *partyDungeonRun {
	selection := &partyDungeonSelection{
		group:   party.Party{},
		members: make(map[uint16]party.Lease),
	}
	for i := 0; i < n; i++ {
		actor := uint16(101 + i)
		selection.group.Seats[i] = actor
		selection.members[actor] = party.Lease{Actor: actor, Generation: 1}
	}
	return &partyDungeonRun{selection: selection}
}

func TestPartyCardAggregateFreezeAndMerge(t *testing.T) {
	run := aggregateTestRun(4)

	// 只冻结 2/4：不应判定就绪。
	run.freezeCardRewards(0, []protocol.CardReward{{Template: 1000, Amount: 10}})
	run.freezeCardRewards(2, []protocol.CardReward{{Template: 1002, Amount: 12}})
	if run.allCardRewardsFrozen() {
		t.Fatal("premature ready with only 2 of 4 frozen")
	}
	// 冻结是深拷贝：外部改动不得污染 run 内快照。
	rows := []protocol.CardReward{{Template: 1003, Amount: 13}}
	run.freezeCardRewards(3, rows)
	rows[0].Amount = 999
	if run.mergedCardRewards()[3][0].Amount != 13 {
		t.Fatal("freeze did not copy rows")
	}
	// 幂等：同一 seat 再冻结不覆盖。
	run.freezeCardRewards(0, []protocol.CardReward{{Template: 7777, Amount: 77}})
	if run.mergedCardRewards()[0][0].Template != 1000 {
		t.Fatal("idempotent freeze overwrote existing seat")
	}
	// 最后一人冻结后应就绪，且全员牌位都在。
	run.freezeCardRewards(1, []protocol.CardReward{{Template: 1001, Amount: 11}})
	if !run.allCardRewardsFrozen() {
		t.Fatal("not ready after all 4 frozen")
	}
	merged := run.mergedCardRewards()
	for seat := 0; seat < 4; seat++ {
		if len(merged[seat]) != 1 || merged[seat][0].Template != uint32(1000+seat) {
			t.Fatalf("seat %d reward missing or misaligned: %+v", seat, merged[seat])
		}
	}
	// 读出也是深拷贝。
	merged[1][0].Amount = 888
	if run.mergedCardRewards()[1][0].Amount != 11 {
		t.Fatal("merged rows not deep copied")
	}
}

func TestPartyCardAggregateSparseSeatAndNil(t *testing.T) {
	// 稀疏席位：Seats 中只有 0 和 3 有人；members 也只有这两人。
	run := aggregateTestRun(4)
	delete(run.selection.members, 102)
	delete(run.selection.members, 103)
	run.selection.group.Seats[1] = 0
	run.selection.group.Seats[2] = 0

	run.freezeCardRewards(0, []protocol.CardReward{{Template: 1000, Amount: 10}})
	if run.allCardRewardsFrozen() {
		t.Fatal("premature ready before sparse seat 3 frozen")
	}
	run.freezeCardRewards(3, []protocol.CardReward{{Template: 1003, Amount: 13}})
	if !run.allCardRewardsFrozen() {
		t.Fatal("sparse party not ready after both present seats frozen")
	}

	// nil / 无 selection 的边界：不应 panic，且读为空。
	var nilRun *partyDungeonRun
	if !nilRun.allCardRewardsFrozen() || len(nilRun.mergedCardRewards()) != 8 {
		t.Fatal("nil run handling")
	}
	bare := &partyDungeonRun{}
	if !bare.allCardRewardsFrozen() {
		t.Fatal("missing selection should not block")
	}
}

// 单人（无共享 run）时 coordinate 必须原样返回 plan，且不冻结/不暂存 ——
// 用户已确认单人结算正常，这条路径零回归。
func TestPartyCardAggregateSoloPassthrough(t *testing.T) {
	w := &worldSession{resultSent: false}
	plan := []outboundPacket{{"dungeon_clear_reward", 0, 35, []byte{1, 2, 3}}}
	rewards := protocol.ClearRewardState{BaseExperience: 10}
	rewards.Cards[0] = []protocol.CardReward{{Template: 9, Amount: 1}}
	got, err := w.coordinatePartyCardResult(plan, rewards, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "dungeon_clear_reward" || got[0].Payload[0] != 1 {
		t.Fatal("solo plan not returned verbatim")
	}
	if w.partyCardResult != nil {
		t.Fatal("solo must not stage a party result")
	}
	if _, err := w.readyPartyCardResult(); err != nil {
		t.Fatal(err)
	}
}

// 超时兜底：队员掉线、永远不冻结时，3 秒后仍要发出已冻结的牌位，避免全队卡死。
func TestPartyCardAggregateTimeoutFallback(t *testing.T) {
	run := aggregateTestRun(2)
	w := &worldSession{resultSent: false, cardPlan: nil}
	plan := []outboundPacket{{"dungeon_clear_reward", 0, 35, []byte{0}}}
	rewards := protocol.ClearRewardState{BaseExperience: 10}
	// partyCombatRun + activeDungeon 匹配，让 currentPartyCombat() 认这个 run。
	run.entities = dungeon.NewSharedEntities(&dungeon.Session{})
	w.partyCombatRun = run
	w.activeDungeon = &dungeon.Session{SharedEntities: run.entities}
	rewards.Cards[0] = []protocol.CardReward{{Template: 500, Amount: 5}}
	got, err := w.coordinatePartyCardResult(plan, rewards, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatal("should defer before timeout")
	}
	// 把冻结时间推到 3 秒前，模拟队友掉线超时。
	w.partyCardResult.frozenAt = time.Now().Add(-4 * time.Second)
	got, err = w.readyPartyCardResult()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatal("timeout fallback must emit the staged batch")
	}
	body := got[0].Payload
	var needle [4]byte
	binary.LittleEndian.PutUint32(needle[:], 500)
	if !bytes.Contains(body, needle[:]) {
		t.Fatal("fallback N35 missing the frozen seat's card")
	}
}

// N35 必须能在同一帧里编码 4 个座位的牌位，否则客户端画不出别人的牌。
func TestPartyCardAggregateN35CarriesAllSeats(t *testing.T) {
	run := aggregateTestRun(4)
	for seat := 0; seat < 4; seat++ {
		run.freezeCardRewards(seat, []protocol.CardReward{{Template: uint32(2000 + seat), Amount: uint32(seat + 1)}})
	}
	rewards := protocol.ClearRewardState{BaseExperience: 100, ScoreExperience: 50, MonsterExperience: 25}
	rewards.Cards = run.mergedCardRewards()
	body, err := protocol.ClearReward(rewards)
	if err != nil {
		t.Fatal(err)
	}
	// ClearReward 的牌位区从第 131 字节起是变长编码：每个牌位 1 字节计数，
	// 每件奖励 (template32, amount32, metadata21) 共 29 字节。逐 template 搜索
	// 小端字节，确认 4 个座位的奖励都进了同一帧（旧实现只有 1 个座位）。
	for seat := 0; seat < 4; seat++ {
		var needle [4]byte
		binary.LittleEndian.PutUint32(needle[:], uint32(2000+seat))
		if !bytes.Contains(body, needle[:]) {
			t.Fatalf("N35 missing card template for seat %d (want %d)", seat, 2000+seat)
		}
	}
	// 空帧只带经验、不带任何牌位；全员帧必须明显更长。
	empty, err := protocol.ClearReward(protocol.ClearRewardState{BaseExperience: 100, ScoreExperience: 50, MonsterExperience: 25})
	if err != nil {
		t.Fatal(err)
	}
	if len(body) <= len(empty) {
		t.Fatalf("N35 did not grow with card rows: full=%d empty=%d", len(body), len(empty))
	}
}
