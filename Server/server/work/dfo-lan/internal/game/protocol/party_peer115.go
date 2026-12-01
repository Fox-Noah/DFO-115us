package protocol

import (
	"encoding/binary"
	"fmt"
)

// CMD10 mode0 的邀请请求解码沿用 DecodeOrdinaryPartyInvite115
// （本树 ordinary_party115.go，形状与 NB139 的 DecodePartyInvite115 相同：
// u16 target + 3*u32 客户端上报 + u8 flag）。这三个 u32 永远不是权威数据。

// PartyPeerReply115 是 CMD11 mode0 的接受回执。
//
// 客户端发送器 145F17A10..17A54 写 7 字节，codec 补齐到 8；尾部那 1 字节是
// 传输填充，不是第二个应答标志。u32 也不是 accept/reject 布尔：手动 Yes 回调
// 传 0，先前请求的自动接受路径传 1。
type PartyPeerReply115 struct {
	Inviter uint16
	Variant uint32
}

func DecodePartyPeerReply115(p []byte) (PartyPeerReply115, error) {
	var r PartyPeerReply115
	if (len(p) != 7 && len(p) != 8) || p[2] != 0 {
		return r, fmt.Errorf("unsupported party reply shape/mode")
	}
	r.Inviter = binary.LittleEndian.Uint16(p)
	value := binary.LittleEndian.Uint32(p[3:])
	if r.Inviter == 0 || r.Inviter == 65535 || value > 1 {
		return r, fmt.Errorf("invalid party reply identity/decision")
	}
	r.Variant = value
	return r, nil
}

// PartyInviteAck115 是 ACK10 成功回执（1 字节 {1}）。成功走 145292300 的直接 ret。
func PartyInviteAck115() []byte { return []byte{1} }

// PartyPeerReplyAck115 是 ACK11 成功回执：1 + u16 inviter + u8 0 + u32 0。
// 处理器 1452942B0 在成功分支分别读 u16/u8/u32；mode0 没有后续字段。
func PartyPeerReplyAck115(inviter uint16) ([]byte, error) {
	if inviter == 0 || inviter == 65535 {
		return nil, fmt.Errorf("invalid party reply actor")
	}
	p := add16([]byte{1}, inviter)
	p = append(p, 0)
	return add32(p, 0), nil
}

// PartyAcceptedNotice115 是 NOTI8 mode0「对方已接受」：u16 peer + u8 0 + u32 0 + u32 0。
// mode0 分支读两个 u32 但不用，与交易模式不同。
func PartyAcceptedNotice115(peer uint16) ([]byte, error) {
	if peer == 0 || peer == 65535 {
		return nil, fmt.Errorf("invalid accepted peer")
	}
	p := append(add16(nil, peer), 0)
	return add32(add32(p, 0), 0), nil
}

// PartyPeerRefusal115 是组队请求的临时不可用拒绝：success=0/u16 error=8，
// 后面必须带一个 mode 字节。不要发通用的 3 字节拒绝（客户端两个原生处理器
// 都按这条形状读 mode）。
func PartyPeerRefusal115() []byte { return []byte{0, 8, 0, 0} }
