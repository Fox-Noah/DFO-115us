package protocol

import (
	"encoding/binary"
	"fmt"
)

const (
	// 队伍 UDP 直连三条 S2C 通知的 opcode，按 115 客户端 NOTI 注册表定值。
	//
	// 权威依据（2026-11-09 全量普查，主表 `.tmp/ida/party_chain_final.json`；
	// 报告 docs/protocol/party-chain-full-census-20261109.md §1.2/§1.3）：
	//
	//	注册原语 sub_1459A3DD0(registry, id, handler) 是 FNV-1a 哈希 map，
	//	分发 sub_1459A3BB0 用同一个 id 作 key 精确比较后调 handler，
	//	查表前后没有任何加减 ⇒ 名字表 id = 注册 id = 分发 key = 线上 opcode，无 ±1。
	//
	//	2372 0x0944 PARTY_CONNECTION_UPDATE_INFO → sub_1452DB710
	//	     只读 6B                            → sub_1466641F0(pm, u16 seat, u8 flags)
	//	2373 0x0945 PARTY_CONNECTION_FINAL_INFO  → sub_1452DB650
	//	     只读 17B                           → sub_146661DA0(mask) + 8×sub_14665A830
	//	2374 0x0946 PARTY_CONNECTION_FAIL_INFO   → sub_1452DB620
	//	     只读 u32                           → sub_14665C350(pm, v)
	//
	// ⚠️ 曾有一版把「u32 条数 + 每条 28B」的 map reader sub_1452ECBE0 误配给 0x944，
	// 据此把 update/final 整体 +1 成 2373/2374，实机把 6B 帧喂进 17B 读者直接打崩客户端。
	// 那个 28B reader 实际注册在 2399 0x095F（VARIABLE_FAME_DUNGEON_INFO），与组队无关。
	// 本块编号已由业主裁定为 2372/2373/2374；「1402 之后 +1」只适用于 C2S 枚举字符串表
	// 的槽位索引，不能套到 NOTI 注册表上，勿再改动。
	NotiPartyConnectionUpdate uint16 = 2372
	NotiPartyConnectionFinal  uint16 = 2373
	NotiPartyConnectionFail   uint16 = 2374 // 本仓当前不发；登记以防该号被误当成 final
)

func PartyConnectionUpdate115(seat uint16, paths byte) ([]byte, error) {
	if seat >= 8 || paths == 0 || paths&^byte(3) != 0 {
		return nil, fmt.Errorf("invalid connection seat or paths")
	}
	p := make([]byte, 6)
	binary.LittleEndian.PutUint16(p, seat)
	p[2] = paths
	return p, nil
}

// N2373 PARTY_CONNECTION_FINAL：首字节 = 在位座位掩码，随后 8 个绝对座位行。
//
// 读者 1452db650 先读一个字节交给 sub_146661DA0（写 pm+0x10A878 在场掩码），
// 再读 8 组两字节行交给 sub_14665A830。逐行语义（本 IDB 反编译）：
//
//	type&1 → 路径 0；type&2 → 路径 1；
//	type=0 且 v10=(mask 含本机)&&(mask 含该座位) → 路径 2；
//	(!seen || !type) 且 !v10 → 失败：sub_146662010(seat,3,1) + 会话接口 -1（断连）。
//
func PartyConnectionRoutes115(present [8]bool, self int, paths [8]byte, relayMask byte) ([]byte, error) {
	if self < 0 || self >= len(present) || !present[self] {
		return nil, fmt.Errorf("invalid connection self seat")
	}
	p := make([]byte, 17)
	p[0] = relayMask
	for i, active := range present {
		if !active {
			if relayMask&(1<<i) != 0 {
				return nil, fmt.Errorf("relay mask names empty seat %d", i)
			}
			continue
		}
		if i == self {
			continue
		}
		if paths[i]&^byte(3) != 0 || (paths[i] == 0 && (relayMask&(1<<self) == 0 || relayMask&(1<<i) == 0)) {
			return nil, fmt.Errorf("connection has no usable path for seat %d", i)
		}
		p[1+2*i], p[2+2*i] = paths[i], 1
	}
	return p, nil
}

func PartyConnectionFinalSeats115(present [4]bool, self int, paths [4]byte) ([]byte, error) {
	if self < 0 || self >= len(present) || !present[self] {
		return nil, fmt.Errorf("invalid connection self seat")
	}
	p := make([]byte, 17)
	var mask byte
	for i, active := range present {
		if active {
			mask |= 1 << i
		}
	}
	p[0] = mask
	for i, active := range present {
		if active && i != self {
			if paths[i] == 0 || paths[i]&^byte(3) != 0 {
				return nil, fmt.Errorf("invalid connection paths for seat %d", i)
			}
			p[1+2*i] = paths[i]
			p[2+2*i] = 1
		}
	}
	return p, nil
}
