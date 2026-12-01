package protocol

import (
	"encoding/binary"
	"fmt"
)

// PeerMenuRequest115 是 CMD10 mode15（附近玩家右键菜单请求）。
//
// 普通形态 15 字节（对齐 16）；社区 14047C882..C8EE 写 13 字节。
// 请求里的 selector 只决定 UI 续接，永远不是邀请权限。
type PeerMenuRequest115 struct {
	Actor     uint16
	Community bool
}

func DecodePeerMenuRequest115(p []byte) (PeerMenuRequest115, error) {
	var r PeerMenuRequest115
	if (len(p) != 13 && len(p) != 15 && len(p) != 16) || p[2] != 15 {
		return r, fmt.Errorf("unsupported peer menu shape/mode")
	}
	r.Actor = binary.LittleEndian.Uint16(p)
	if r.Actor == 0 || r.Actor == 65535 {
		return PeerMenuRequest115{}, fmt.Errorf("invalid peer menu target")
	}
	r.Community = binary.LittleEndian.Uint32(p[3:7]) == 1
	if r.Community {
		if len(p) == 15 || binary.LittleEndian.Uint16(p[7:9]) != 0 || binary.LittleEndian.Uint32(p[9:13]) != 0 {
			return PeerMenuRequest115{}, fmt.Errorf("invalid community menu query")
		}
	} else if len(p) == 13 {
		return PeerMenuRequest115{}, fmt.Errorf("short query without community selector")
	}
	return r, nil
}

// PeerMenuNoticeForRequest115 是 NOTI7 mode15 的菜单状态。
// 当前原生读取器 14530FDE0 消费 11 字节：u16 actor、u8 15、u32 selector、
// u16 partyID、u16 requesterActor。最后那位必须回显请求者自己的场景 ID，
// 客户端只在它与 CMD4 的 MyServerId 相等时恢复等待中的菜单。
func PeerMenuNoticeForRequest115(request PeerMenuRequest115, partyID, requesterActor uint16) ([]byte, error) {
	actor := request.Actor
	if actor == 0 || actor == 65535 || partyID == 0 || requesterActor == 0 || requesterActor == 65535 {
		return nil, fmt.Errorf("invalid peer menu state")
	}
	p := append(add16(nil, actor), 15)
	var selector uint32
	if request.Community {
		selector = 1
	}
	p = add32(p, selector)
	return add16(add16(p, partyID), requesterActor), nil
}
