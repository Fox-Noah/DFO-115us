package inventory

import (
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"math"
	"testing"
)

// 赛利亚商店买复活币（CMD21 template 1）必须进**钱包**（slot 1 / inventory.coin），
// 而不是普通消耗品栏。
//
// 现场（2026-10-13 实机 events.jsonl）：请求 template=1 count=1 npc=15 actor=2，
// 服务端把商店解析成 2 → "shop 2 does not currently offer template 1" → CMD21
// Refusal 4（客户端「物品栏空间不足」）。修好商店路由后，发币路径本身也必须落钱包：
// 否则币会被当普通堆叠物塞进消耗品栏，且该类型段占满时又以 "bag category is full"
// 拒绝购买 —— 那正是本次故障的另一种成因。
func TestShopBuyRevivalCoinCreditsWallet(t *testing.T) {
	rules := testShopBagRules()
	bag := Bag{Version: "ordinary-bag-v1", Gold: 1000}
	// 占满整个 throw 段：需要分配槽位的购买会被拒，钱包发币不受影响。
	for slot := uint16(65); slot <= 120; slot++ {
		bag.Items = append(bag.Items, BagItem{Slot: slot, Template: 1000 + uint32(slot), Amount: 1})
	}
	before := len(bag.Items)

	next, slot, err := bag.Buy(rules, 1, 1, 100)
	if err != nil {
		t.Fatalf("wallet purchase must not need a free bag slot: %v", err)
	}
	if slot != 1 {
		t.Fatalf("expected wallet slot 1, got %d", slot)
	}
	if next.Coin != 1 {
		t.Fatalf("expected coin 1, got %d", next.Coin)
	}
	if next.Gold != 900 {
		t.Fatalf("expected gold 900, got %d", next.Gold)
	}
	if len(next.Items) != before {
		t.Fatalf("wallet purchase added a bag row: %d -> %d", before, len(next.Items))
	}

	// 客户端由 ACK 的 slot-1 行拿到提交后的钱包总数。
	row, ok := next.RowAt(1)
	if !ok {
		t.Fatal("wallet row missing")
	}
	if got := binary.LittleEndian.Uint16(row[:]); got != 1 {
		t.Fatalf("expected slot 1, got %d", got)
	}
	if got := binary.LittleEndian.Uint32(row[2:]); got != 1 {
		t.Fatalf("expected template 1, got %d", got)
	}
	if got := binary.LittleEndian.Uint32(row[6:]); got != 1 {
		t.Fatalf("expected amount 1, got %d", got)
	}

	// 再买两枚：累加钱包，仍然不占槽位。
	next, _, err = next.Buy(rules, 1, 2, 200)
	if err != nil {
		t.Fatalf("second wallet purchase failed: %v", err)
	}
	if next.Coin != 3 || next.Gold != 700 {
		t.Fatalf("expected coin 3 / gold 700, got %d / %d", next.Coin, next.Gold)
	}
}

func TestShopBuyRevivalCoinRejectsWalletOverflow(t *testing.T) {
	rules := testShopBagRules()
	full := Bag{Version: "ordinary-bag-v1", Gold: 1000, Coin: math.MaxUint32}
	if _, _, err := full.Buy(rules, 1, 1, 100); err == nil {
		t.Fatal("coin overflow accepted")
	}
}

// 115 客户端的 NOTI14 读取器（sub_1452E9810）没有 slot <= 1 的物品实现对象，
// 收到会把「获得物品」提示打成空指针；金币与复活币都由事务 ACK 同步。
func TestWithoutWalletRowsDropsCurrencyRows(t *testing.T) {
	rows := [][protocol.CurrentItemRecordSize]byte{
		protocol.OrdinaryItem(0, 0, 500),
		protocol.OrdinaryItem(1, 1, 3),
		protocol.OrdinaryItem(65, 3033, 7),
	}
	kept := WithoutWalletRows(rows)
	if len(kept) != 1 {
		t.Fatalf("expected only the bag row to survive, got %d rows", len(kept))
	}
	if slot := binary.LittleEndian.Uint16(kept[0][:]); slot != 65 {
		t.Fatalf("expected slot 65, got %d", slot)
	}
}
