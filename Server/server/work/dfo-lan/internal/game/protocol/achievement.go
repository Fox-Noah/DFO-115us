package protocol

import (
	"encoding/binary"
	"fmt"
)

// 本文件只负责成就链路的编解码：
//   CMD409  ENUM_CMDPACKET_ACHIEVEMENT_TRIGGER  (C2S 16B / S2C 16B)
//   NOTI2168 ENUM_NOTIPACKET_ACHIEVEMENTS_DATA  (S2C 48B 增量 / 登录快照)
//
// 契约来源：
//   - gf115-20260921-longflow（明文 packets.jsonl）：CMD409 请求/应答形态与
//     48 字节增量包。
//   - gf115-20260928-093634（zlib 快照解压 8422 字节逐字节破解）：
//     NOTI2168 的真实正文是**两段计数**格式，不是先前的 mode 头：
//       u32 countA
//       countA × 12B A 行（3×u32；官方样本 7 行，如 [1,1,4625]、[100,1,250]，
//         语义未证，按类别汇总的形态）
//       u32 countB
//       countB × 20B B 行（u32 id, u32 flag, u32 value, u32 0, u32 ts；
//         flag 已见 1/2/5/6/10，flag=2 的行带完成时间戳）
//       u32 0xffffffff
//       尾部：快照 = u16 + f32（marker 后 6B，总长含 marker 10B）；
//             增量 = marker 后 16B（其中 38..42 为逐包变化的 5 字节）。
//     官方 48 字节增量 = 同一结构 countA=0、countB=1 的特例。
//
// 旧实现的头 mode=1,1,1,0,count 会被客户端读成 countA=1 + 伪 A 行 (1,1,0)，
// 伪行向成就管理器 key=1 的元素 +0x4c 写 0 污染状态，随后在成就 UI 刷新
// 时崩溃（登录与任务完成路径）。本端没有 A 段对应的状态，countA 恒发 0，
// 不伪造类别汇总行。
//
// 未证部分（保持未知，不据位置臆造业务名）：
//   - A 段行的三个字段语义；本端发空段。
//   - B 行 flag 的取值域语义（2 只与带时间戳的行同时出现）。
//   - CMD409 应答与 NOTI2168 增量包尾部的逐包字段（2168 偏移 38..42、409
//     偏移 11..15），消费者未证，本端填 0。

// AchievementTriggerRequest is the 16-byte CMD409 body.
type AchievementTriggerRequest struct {
	AchievementID uint32 // +00 observed 6533
	Step          uint32 // +04 observed 1
	Reserved0     uint32 // +08 observed 0
	Reserved1     uint32 // +12 observed 0
}

// DecodeAchievementTrigger decodes a 16-byte CMD409 request.
func DecodeAchievementTrigger(p []byte) (AchievementTriggerRequest, error) {
	var r AchievementTriggerRequest
	if len(p) != 16 {
		return r, fmt.Errorf("achievement trigger requires 16 bytes")
	}
	r.AchievementID = binary.LittleEndian.Uint32(p[0:])
	r.Step = binary.LittleEndian.Uint32(p[4:])
	r.Reserved0 = binary.LittleEndian.Uint32(p[8:])
	r.Reserved1 = binary.LittleEndian.Uint32(p[12:])
	if r.AchievementID == 0 {
		return r, fmt.Errorf("achievement trigger requires non-zero achievement id")
	}
	if r.Reserved0 != 0 || r.Reserved1 != 0 {
		return r, fmt.Errorf("unsupported achievement trigger reserved fields")
	}
	return r, nil
}

// AchievementTriggerSuccess builds the 16-byte CMD409 response carrying the
// server owned value. The client report never decides a reward condition, so
// this encoder only echoes the id and the authoritative value.
func AchievementTriggerSuccess(req AchievementTriggerRequest, value uint32) ([]byte, error) {
	if req.AchievementID == 0 {
		return nil, fmt.Errorf("invalid achievement trigger request")
	}
	p := make([]byte, 0, 16)
	p = append(p, 1) // result = success (observed constant)
	p = add32(p, req.AchievementID)
	p = add32(p, value)
	p = add16(p, 0)
	p = append(p, 0, 0, 0, 0, 0) // 5-byte trailing field, consumer unproven
	return p, nil
}

// AchievementEntry is one 20-byte B-section row inside NOTI2168. This server
// only owns in-progress counters, so Flag is 1 and Timestamp is 0 on every row
// it emits; completed-entry shapes (flag=2 with a completion timestamp) belong
// to the official server's own state and are never fabricated here.
type AchievementEntry struct {
	ID        uint32
	Flag      uint32 // 官方样本已见 1/2/5/6/10；本端只产生 1（在途）
	Value     uint32
	Timestamp uint32 // 在途行恒为 0
}

// NOTI2168 layout constants recovered from the captures.
const (
	achievementGroupWidth      = 12 // A 段行：3×u32
	achievementEntryWidth      = 20 // B 段行：u32 id, u32 flag, u32 value, u32 0, u32 ts
	achievementEndMarkerWidth  = 4  // u32 0xffffffff
	achievementIncrementalTail = 16 // 增量包 marker 之后的逐包字段（未证，发 0）
	achievementSnapshotTail    = 6  // u16 + f32
)

// EncodeAchievementsDataIncremental builds the 48-byte single-entry NOTI2168:
// the countA=0, countB=1 special case of the two-section layout.
func EncodeAchievementsDataIncremental(entries []AchievementEntry) ([]byte, error) {
	if len(entries) != 1 {
		return nil, fmt.Errorf("achievements data incremental carries exactly one entry")
	}
	body, e := achievementEntries(entries)
	if e != nil {
		return nil, e
	}
	p := make([]byte, 0, 8+len(body)+achievementEndMarkerWidth+achievementIncrementalTail)
	p = add32(p, 0) // countA = 0
	p = add32(p, uint32(len(entries)))
	p = append(p, body...)
	p = add32(p, 0xFFFFFFFF)
	p = append(p, make([]byte, achievementIncrementalTail)...)
	return p, nil
}

// EncodeAchievementsDataSnapshot builds the whole-progress NOTI2168 the
// official server sends once at login: countA=0 (the A section is per-category
// aggregate state this server does not own), then every committed counter as
// a B row, then the end marker and the u16+f32 tail. The official row was zlib
// compressed on the wire; this encoder returns the plain body because this
// server has no outbound compression path.
func EncodeAchievementsDataSnapshot(entries []AchievementEntry) ([]byte, error) {
	body, e := achievementEntries(entries)
	if e != nil {
		return nil, e
	}
	p := make([]byte, 0, 8+len(body)+achievementEndMarkerWidth+achievementSnapshotTail)
	p = add32(p, 0) // countA = 0 —— 不伪造类别汇总行
	p = add32(p, uint32(len(entries)))
	p = append(p, body...)
	p = add32(p, 0xFFFFFFFF)
	p = add16(p, 0)
	p = append(p, 0, 0, 0, 0) // f32
	return p, nil
}

func achievementEntries(entries []AchievementEntry) ([]byte, error) {
	p := make([]byte, 0, len(entries)*achievementEntryWidth)
	for _, it := range entries {
		if it.ID == 0 {
			return nil, fmt.Errorf("achievement entry requires non-zero id")
		}
		if it.Flag == 0 {
			return nil, fmt.Errorf("achievement entry requires a non-zero flag")
		}
		p = add32(p, it.ID)
		p = add32(p, it.Flag)
		p = add32(p, it.Value)
		p = add32(p, 0)
		p = add32(p, it.Timestamp)
	}
	return p, nil
}

// AchievementsData is the decoded two-section NOTI2168 body. Groups carries the
// raw A-section triples (semantics unproven); Tail is whatever follows the
// 0xffffffff end marker, passed through verbatim.
type AchievementsData struct {
	Groups  [][3]uint32
	Entries []AchievementEntry
	Tail    []byte
}

// DecodeAchievementsData decodes the two-section NOTI2168 body: countA 12-byte
// group rows, countB 20-byte entries, then the 0xffffffff end marker and tail.
func DecodeAchievementsData(p []byte) (AchievementsData, error) {
	var out AchievementsData
	if len(p) < 8 {
		return out, fmt.Errorf("achievements data shorter than section headers")
	}
	countA := int64(binary.LittleEndian.Uint32(p[0:]))
	if countA*achievementGroupWidth+8 > int64(len(p)) {
		return out, fmt.Errorf("achievements data A section overruns body")
	}
	off := 4
	for i := int64(0); i < countA; i++ {
		out.Groups = append(out.Groups, [3]uint32{
			binary.LittleEndian.Uint32(p[off:]),
			binary.LittleEndian.Uint32(p[off+4:]),
			binary.LittleEndian.Uint32(p[off+8:]),
		})
		off += achievementGroupWidth
	}
	countB := int64(binary.LittleEndian.Uint32(p[off:]))
	off += 4
	if countB*achievementEntryWidth+int64(off)+achievementEndMarkerWidth > int64(len(p)) {
		return out, fmt.Errorf("achievements data B section overruns body")
	}
	for i := int64(0); i < countB; i++ {
		base := off + int(i)*achievementEntryWidth
		it := AchievementEntry{
			ID:        binary.LittleEndian.Uint32(p[base:]),
			Flag:      binary.LittleEndian.Uint32(p[base+4:]),
			Value:     binary.LittleEndian.Uint32(p[base+8:]),
			Timestamp: binary.LittleEndian.Uint32(p[base+16:]),
		}
		if it.ID == 0 {
			return out, fmt.Errorf("achievement entry requires non-zero id")
		}
		if binary.LittleEndian.Uint32(p[base+12:]) != 0 {
			return out, fmt.Errorf("unsupported achievement entry reserved field")
		}
		out.Entries = append(out.Entries, it)
	}
	off += int(countB) * achievementEntryWidth
	if binary.LittleEndian.Uint32(p[off:]) != 0xFFFFFFFF {
		return out, fmt.Errorf("achievements data missing end marker")
	}
	out.Tail = p[off+achievementEndMarkerWidth:]
	if len(out.Tail) < achievementSnapshotTail {
		return out, fmt.Errorf("achievements data tail shorter than u16+f32")
	}
	return out, nil
}
