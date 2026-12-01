package main

import (
	"encoding/binary"
	"testing"

	"dfolan/internal/loot"
)

func TestOmenInfoPayloadGeometry(t *testing.T) {
	var seats [omenInfoSeats][4]uint32
	var states [omenInfoSeats]uint8
	seats[0] = [4]uint32{3, 0, 0, 0}
	states[0] = 1
	seats[2] = [4]uint32{4, 2, 1, 0}
	states[2] = 4

	got := omenInfoPayload(seats, states, 0)
	// 69 是客户端解析器写死的读取长度（sub_146EA0BE0(&buf, 69)）；常量不许漂。
	if omenInfoPayloadLen != 69 {
		t.Fatalf("omenInfoPayloadLen = %d, want 69", omenInfoPayloadLen)
	}
	if len(got) != omenInfoPayloadLen {
		t.Fatalf("payload = %d bytes, want %d", len(got), omenInfoPayloadLen)
	}
	// 座位 0：u32[0]=3，状态 1，落在记录头与 +16。
	if v := binary.LittleEndian.Uint32(got[0:4]); v != 3 {
		t.Fatalf("seat0 u32[0] = %d, want 3", v)
	}
	if got[16] != 1 {
		t.Fatalf("seat0 state = %d, want 1", got[16])
	}
	// 座位 1 全零。
	for i := 17; i < 34; i++ {
		if got[i] != 0 {
			t.Fatalf("seat1 byte %d = %d, want 0", i, got[i])
		}
	}
	// 座位 2 从 34 开始。
	if v := binary.LittleEndian.Uint32(got[34:38]); v != 4 {
		t.Fatalf("seat2 u32[0] = %d, want 4", v)
	}
	if v := binary.LittleEndian.Uint32(got[42:46]); v != 1 {
		t.Fatalf("seat2 u32[2] = %d, want 1", v)
	}
	if got[50] != 4 {
		t.Fatalf("seat2 state = %d, want 4", got[50])
	}
	// 尾标志字节。
	if got[68] != 0 {
		t.Fatalf("trailing flag = %d, want 0", got[68])
	}
	if got2 := omenInfoPayload(seats, states, 1); got2[68] != 1 {
		t.Fatalf("trailing flag = %d, want 1", got2[68])
	}
}

func TestOmenInfoPacketsOffByDefault(t *testing.T) {
	w := &worldSession{}
	p, err := w.omenInfoPackets()
	if err != nil {
		t.Fatalf("unconfigured session must not fail: %v", err)
	}
	if p != nil {
		t.Fatalf("unconfigured session must send nothing, got %+v", p)
	}
}

// TestOmenInfoPayloadForHeldCountsActiveStages 钉住「档位 = 记录里非零 u32 的个数」
// 这一条实机结论（docs §36：1 档一颗石头/亮第一格，4 档四颗/亮第四格）。它是 UI 与
// 场内表现唯一的联系点，写错就表现为「格子数不对」。
func TestOmenInfoPayloadForHeldCountsActiveStages(t *testing.T) {
	ids := []uint32{10416150, 10417545, 10417552, 10417571}
	table := append([]uint32{0}, ids...)
	for held := 0; held <= 4; held++ {
		active := omenActiveIDs(table, held)
		if len(active) != held {
			t.Fatalf("held %d: %d active ids", held, len(active))
		}
		p := omenInfoPayloadForHeld(active)
		if len(p) != omenInfoPayloadLen {
			t.Fatalf("held %d: payload %d bytes", held, len(p))
		}
		for seat := 0; seat < omenInfoSeats; seat++ {
			base := seat * omenInfoRecordBytes
			nonZero := 0
			for j := 0; j < 4; j++ {
				if binary.LittleEndian.Uint32(p[base+4*j:]) != 0 {
					nonZero++
				}
			}
			if nonZero != held {
				t.Fatalf("held %d seat %d: %d non-zero u32, want %d", held, seat, nonZero, held)
			}
			wantState := uint8(0)
			if held > 0 {
				wantState = 1
			}
			if p[base+16] != wantState {
				t.Fatalf("held %d seat %d: state %d, want %d", held, seat, p[base+16], wantState)
			}
			// 预览模板要落在**该档**那一格上，串档就等于 UI 显示错的奖励。
			for j := 0; j < 4; j++ {
				got := binary.LittleEndian.Uint32(p[base+4*j:])
				want := uint32(0)
				if j < held {
					want = ids[j]
				}
				if got != want {
					t.Fatalf("held %d seat %d slot %d: id %d, want %d", held, seat, j, got, want)
				}
			}
		}
	}
}

// TestOmenActiveIDsSkipsRowZero 守的是下标关系：行 0 是「有概率激活第一个征兆」，
// 它本身没有任何奖励条目，所以不能出现在载荷里。
func TestOmenActiveIDsSkipsRowZero(t *testing.T) {
	table := []uint32{0, 101, 102, 103, 104}
	if got := omenActiveIDs(table, 0); got != nil {
		t.Fatalf("held 0 must be an empty payload, got %v", got)
	}
	if got := omenActiveIDs(table, 1); len(got) != 1 || got[0] != 101 {
		t.Fatalf("held 1 = %v, want [101]", got)
	}
	if got := omenActiveIDs(table, 4); len(got) != 4 || got[3] != 104 || got[0] != 101 {
		t.Fatalf("held 4 = %v", got)
	}
	if got := omenActiveIDs(table, 5); got != nil {
		t.Fatalf("held past the last row must not index out of the table, got %v", got)
	}
	if got := omenActiveIDs(nil, 1); got != nil {
		t.Fatalf("no table means no ids, got %v", got)
	}
}

// TestOmenSettlementIsFull 钉住隐藏 BOSS 的触发条件（业主 2026-09-27 定调 B1）：
// 只有「集齐四档并结算」那一次才算，普通结算与只涨不结都不算。
func TestOmenSettlementIsFull(t *testing.T) {
	const stages = 5 // 行 0..4
	for _, tc := range []struct {
		name    string
		outcome loot.OmenOutcome
		want    bool
	}{
		{"full settlement", loot.OmenOutcome{Paid: true, Held: 4}, true},
		{"partial settlement stays rare", loot.OmenOutcome{Paid: true, Held: 2}, false},
		{"gain is not a settlement", loot.OmenOutcome{Gained: true, Held: 3}, false},
		{"reset without payment", loot.OmenOutcome{Held: 4}, false},
		{"no omen table at all", loot.OmenOutcome{Paid: true, Held: 4}, false},
	} {
		out := tc.outcome
		s := stages
		if tc.name == "no omen table at all" {
			s = 0
		}
		if got := omenSettlementIsFull(out, s); got != tc.want {
			t.Fatalf("%s: full = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestOrthaierDuePrefersOmenState 证明档位判断的两条来源不会互相串：
// -omen-state 开着时只读会话里那份（与 noti 2836 同源），关着时才回落旧通关保底。
func TestOrthaierDuePrefersOmenState(t *testing.T) {
	off := &worldSession{}
	due, err := off.orthaireDue()
	if err != nil {
		t.Fatal(err)
	}
	if due {
		t.Fatal("a session with neither a store nor a pity threshold must not summon the hidden boss")
	}

	on := &worldSession{omenState: true}
	if due, err = on.orthaireDue(); err != nil || due {
		t.Fatalf("fresh omen session: due=%v err=%v", due, err)
	}
	on.omenOrthaierDue = true
	if due, err = on.orthaireDue(); err != nil || !due {
		t.Fatalf("pending omen session: due=%v err=%v", due, err)
	}
}

// 天平档位 → 星蕴石档位的映射（2026-10-01 业主拍板补的链路）。
//
// 名字逐档对齐（§6 取证）：109137366 Unique / 367 Legendary / 368 Epic / 369 Primeval。
// 之所以要有这条映射：源里星蕴石品质只由 getEOOPartyOmenGrade() 决定，而 noti 2836 的
// grade 按 §36 只是「记录里非零 u32 的个数」，与天平档位无关 —— 实机验证固定 oath=45
// 时掉出的仍是 Unique 档箱子。
func TestOmenGradeForOathTierFollowsTheStoneNames(t *testing.T) {
	cases := map[uint16]int{
		0:  0, // 本场还没下发过档位：不设下限，保持原行为
		40: 1, // normal    → 最低档石头
		41: 1, // rare      → 同上（四颗石头里没有 rare 专属档）
		42: 1, // unique    → 109137366
		43: 2, // legendary → 109137367
		44: 3, // epic      → 109137368
		45: 4, // primeval  → 109137369
		70: 4, // rainbow1  也是最高档
		71: 4, // rainbow2
	}
	for tier, want := range cases {
		if got := omenGradeForOathTier(tier); got != want {
			t.Errorf("omenGradeForOathTier(%d) = %d, want %d", tier, got, want)
		}
	}
}

// 两条保底取 max：档位给下限、征兆持有档数给更多 —— 互不覆盖。
func TestOmenGradeIsTheMaxOfHeldAndOathTier(t *testing.T) {
	combine := func(held int, tier uint16) int {
		grade := held
		if floor := omenGradeForOathTier(tier); floor > grade {
			grade = floor
		}
		return grade
	}
	cases := []struct {
		held int
		tier uint16
		want int
	}{
		{0, 45, 4}, // 没带征兆、天平太初 ⇒ 出太初石
		{0, 43, 2}, // 没带征兆、天平传说 ⇒ 出传说石
		{3, 42, 3}, // 带 3 颗、天平最低档 ⇒ 仍出 3 颗（持有数更大）
		{2, 45, 4}, // 带 2 颗、天平太初 ⇒ 取太初档
		{0, 0, 0},  // 都没算过 ⇒ 保持原行为（不发）
	}
	for _, c := range cases {
		if got := combine(c.held, c.tier); got != c.want {
			t.Errorf("held=%d tier=%d: grade = %d, want %d", c.held, c.tier, got, c.want)
		}
	}
}

// 试值文件**每次进本重读**：2836 各字段的语义就是靠一组组换值试出来的，而换一个值
// 重启一次服务端要连带重启客户端（一轮三分钟）。与 -attunement-reward 同一套做法。
