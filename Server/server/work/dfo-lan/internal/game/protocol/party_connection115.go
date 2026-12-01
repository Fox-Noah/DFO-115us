package protocol

import (
	"encoding/binary"
	"fmt"
)

// N11 reader145312e80 -> character+7b8 and character+74. IP octets and
// port are network order; the native reader swaps the port into host order.
type PartyPeerEndpoint115 struct {
	Actor uint16
	IP    [4]byte
	Port  uint16
	Key   uint32
	MTU   uint32
}

// N11 preserves both addresses and the network type supplied by C2.
// The reader at 145312E80..145313034 iterates the byte count and reads
// 22 bytes per actor. An eight-seat party has up to seven other actors.
type PartyMemberEndpoint115 struct {
	PartyPeerEndpoint115
	SecondaryIP [4]byte
	NetworkType byte
}

func (r PartyMemberEndpoint115) ValidateTransport() error {
	if r.Port == 0 || r.Key == 0 || r.MTU < 512 || (r.IP == [4]byte{} && r.SecondaryIP == [4]byte{}) {
		return fmt.Errorf("native party endpoint is incomplete")
	}
	return nil
}

func PartyMemberEndpoints115(peers []PartyMemberEndpoint115) ([]byte, error) {
	if len(peers) == 0 || len(peers) > 7 {
		return nil, fmt.Errorf("invalid native party endpoints")
	}
	return encodePartyMemberEndpoints115(peers)
}

func PartyPeerEndpoints115(peers []PartyPeerEndpoint115) ([]byte, error) {
	if len(peers) == 0 || len(peers) > 3 {
		return nil, fmt.Errorf("invalid party endpoints")
	}
	rows := make([]PartyMemberEndpoint115, len(peers))
	for i, r := range peers {
		rows[i] = PartyMemberEndpoint115{PartyPeerEndpoint115: r, SecondaryIP: r.IP}
	}
	return encodePartyMemberEndpoints115(rows)
}

func encodePartyMemberEndpoints115(peers []PartyMemberEndpoint115) ([]byte, error) {
	p := make([]byte, 1+22*len(peers))
	p[0] = byte(len(peers))
	seen := map[uint16]bool{}
	for i, r := range peers {
		if r.Actor == 0 || r.Actor == 65535 || seen[r.Actor] {
			return nil, fmt.Errorf("invalid party endpoint")
		}
		if err := r.ValidateTransport(); err != nil {
			return nil, err
		}
		seen[r.Actor] = true
		at := 1 + 22*i
		binary.LittleEndian.PutUint16(p[at:], r.Actor)
		copy(p[at+2:at+6], r.IP[:])
		copy(p[at+6:at+10], r.SecondaryIP[:])
		binary.BigEndian.PutUint16(p[at+10:], r.Port)
		binary.LittleEndian.PutUint32(p[at+12:], r.Key)
		p[at+16] = r.NetworkType
		binary.LittleEndian.PutUint32(p[at+17:], r.MTU)
	}
	return p, nil
}

// NotiUdpHost 是队伍主机座位通知的 NOTI opcode（flag=0）。
const NotiUdpHost uint16 = 26

// PartyUdpHost115 是 S2C op26（UDP_HOST）：宣告当前队伍的主机座位。
//
// 客户端读者 sub_1452E9230 只取首字节（座位号）写 NUDP core+56，其余 15 字节不被消费；
// 官服 38 帧录制里除首字节外逐会话恒定（`00 3e 74 5e 7a 40` + 10 个 0），原样带上，
// 不解释成新字段。首字节按当前队长座位写：委任队长或队长离开后它不再是 0，
// 缺这一帧会让客户端把座位 0 当成主机。
func PartyUdpHost115(slot byte) []byte {
	p := append([]byte{slot}, partyUdpHostRest115[:]...)
	return p
}

// PartyUdpHost115At 用**真实**主机 UDP 端点组装 op26：
//
//	[u8 座位][4B IP][u16 端口 大端][9B 0]
//
// 官服样本 0 3e 74 5e 7a 40 … 解码出来就是 62.116.94.122:16384（0x4000）。
// 本仓此前回放这串公网常量，客户端于是把主机当成 62.116.94.122:16384，
// 本机双开永远连不到——这是「不按官服模式」的实质差异之一。
func PartyUdpHost115At(slot byte, ip [4]byte, port uint16) []byte {
	p := make([]byte, 16)
	p[0] = slot
	copy(p[1:5], ip[:])
	binary.BigEndian.PutUint16(p[5:7], port)
	return p
}

var partyUdpHostRest115 = [15]byte{0x3e, 0x74, 0x5e, 0x7a, 0x40}

// PartyUdpEndpointReply115 是 CMD2（SET_UDP_IP_PORT）的 S2C 应答。
//
// 官服抓包 16B：1 b2 ce 8d 59 40 00…，与 op26 同形：
// [u8 1][4B 服务器 UDP IP][u16 端口 大端][8B 0]。客户端据此把组队 UDP
// 统一发给服务器，由服务端转发——这是官服不需要 0x0B 的前提。
func PartyUdpEndpointReply115(ip [4]byte, port uint16) []byte {
	p := make([]byte, 16)
	p[0] = 1
	copy(p[1:5], ip[:])
	binary.BigEndian.PutUint16(p[5:7], port)
	return p
}

type PartyConnectionCheck115 struct {
	Mode uint32
	Slot uint16
	Mask uint32
}

// 1466630d0 and UDP receive branch14663f24b emit23 bytes. The first13
// bytes are opaque stack context; do not interpret them as authorization.
func DecodePartyConnectionCheck115(p []byte) (PartyConnectionCheck115, error) {
	var r PartyConnectionCheck115
	if len(p) < 23 || len(p) > 32 {
		return r, fmt.Errorf("invalid connection check length")
	}
	for _, b := range p[23:] {
		if b != 0 {
			return r, fmt.Errorf("invalid connection check alignment")
		}
	}
	r.Mode = binary.LittleEndian.Uint32(p[13:])
	r.Slot = binary.LittleEndian.Uint16(p[17:])
	r.Mask = binary.LittleEndian.Uint32(p[19:])
	if r.Mode > 1 || r.Slot >= 8 || r.Mask == 0 || r.Mask&^uint32(7) != 0 {
		return r, fmt.Errorf("invalid connection check")
	}
	return r, nil
}

// N2373 reader1452db650: relay mask followed by8 two-byte rows.
// Each populated row requires actual bidirectional UDP evidence at the caller.
// Relay mask remains zero: this local service provides direct UDP endpoints.
func PartyDirectConnectionResult115(masks []byte) ([]byte, error) {
	if len(masks) == 0 || len(masks) > 3 {
		return nil, fmt.Errorf("invalid connection results")
	}
	p := make([]byte, 17)
	for i, m := range masks {
		if m == 0 || m&^byte(3) != 0 {
			return nil, fmt.Errorf("missing direct connection evidence")
		}
		p[1+2*(i+1)] = m
		p[2+2*(i+1)] = 1
	}
	return p, nil
}

// N2373 has eight absolute seat rows, not a compact list of other players.
// The caller must establish both members' native receipt reports before
// supplying a nonzero direct mask. The own seat and vacant seats remain zero.
func PartyMemberDirectResult115(self byte, masks [8]byte) ([]byte, error) {
	if self >= 8 || masks[self] != 0 {
		return nil, fmt.Errorf("invalid own connection result seat")
	}
	p := make([]byte, 17)
	count := 0
	for seat, mask := range masks {
		if mask&^byte(3) != 0 {
			return nil, fmt.Errorf("non-direct connection result")
		}
		if mask != 0 {
			p[1+seat*2], p[2+seat*2] = mask, 1
			count++
		}
	}
	if count == 0 {
		return nil, fmt.Errorf("missing direct peer reports")
	}
	return p, nil
}

func PartyCheckConnectUDP115(slot, kind, address byte, actor uint16) ([]byte, error) {
	if slot >= 4 || kind > 4 || address > 1 || actor == 0 || actor == 65535 {
		return nil, fmt.Errorf("invalid direct party check")
	}
	p := []byte{0, 0, 0, slot, kind, address, 0, 0}
	binary.LittleEndian.PutUint16(p[6:], actor)
	return p, nil
}
