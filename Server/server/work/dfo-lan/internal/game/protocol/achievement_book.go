package protocol

import (
	"encoding/binary"
	"fmt"
)

// 成就簿链路编解码，契约全部来自官方抓包 20261006-165615（gf115）：
//
//	CMD1983 ACHIEVEMENTS_REQUEST  C2S 16B: u32 op=1 + u32 book + u64 zero。
//	S2C1983  reply: u8 1 + u32 2 + u32 1 + u32 1 + u32 totalPoints +
//	         u32 book + u32 1 + u32 bookPoints + u32 rowCount +
//	         rowCount * 20B rows (u32 id, u32 flag, u32 value, u32 0,
//	         u32 ts)。rowCount 只含该书已产生进度的行，按 id 升序。
//	         体长严格 = 33 + 20n，无随机尾。
//	         flag=2 的行带完成时间戳；flag=1 的行 ts=0。
//	         bookPoints = 该书已完成成就的 PVF 点数和；totalPoints =
//	         全部书之和（A 段 (1,1,total) 行同款值，实测逐书核过
//	         250/180/280/2385 全中）。
//	CMD1984 REPUTATION_REQUEST    C2S 4B: u32（样本 33；字段语义未证，
//	         服务端以权威声望等级应答，不回显请求值）。
//	S2C1984  reply: u8 1 + u32 repLevel + 7B 尾（5B 会话戳 + 2B 零，
//	         与 CMD2023 族同款未读尾，本端写 0）。
//	NOTI345  ACHIEVEMENT_LIST: u32 count + count * 10B rows
//	         (u32 id, u32 value, u16 zero) + 4 * u32 + 5B 会话戳 +
//	         零填充至 32B 边界。登录空表 = 32B（count=0 后随 4 个 u32
//	         零行）。尾部 4 个 u32 与荣誉行 id 相关，语义未证，空表写 0。
//
// NOTI2168 A 段（登录快照，20261006 新证）：7 行 (u32 a, u32 1, u32 pts)，
// 头两行恒为 (1,1,totalPoints)，其后每书一行 (book,1,bookPoints)。书序在
// 官服按 100,400,500,200,300 出现（哈希序），本端按目录序 100..500 下发。
type AchievementsRequest struct {
	Op   uint32
	Book uint32
}

// DecodeAchievementsRequest decodes the 16-byte CMD1983 request.
func DecodeAchievementsRequest(p []byte) (AchievementsRequest, error) {
	var r AchievementsRequest
	if len(p) != 16 {
		return r, fmt.Errorf("achievements request requires 16 bytes")
	}
	r.Op = binary.LittleEndian.Uint32(p[0:])
	r.Book = binary.LittleEndian.Uint32(p[4:])
	if r.Op != 1 {
		return r, fmt.Errorf("unsupported achievements request op %d", r.Op)
	}
	if r.Book == 0 {
		return r, fmt.Errorf("achievements request requires a book")
	}
	if binary.LittleEndian.Uint64(p[8:]) != 0 {
		return r, fmt.Errorf("unsupported achievements request reserved fields")
	}
	return r, nil
}

// EncodeAchievementsReply builds the S2C1983 book reply: fixed header then
// the progressed rows of that book only.
func EncodeAchievementsReply(book, totalPoints, bookPoints uint32, rows []AchievementEntry) []byte {
	p := make([]byte, 0, 33+len(rows)*achievementEntryWidth)
	p = append(p, 1)
	p = add32(p, 2)
	p = add32(p, 1)
	p = add32(p, 1)
	p = add32(p, totalPoints)
	p = add32(p, book)
	p = add32(p, 1)
	p = add32(p, bookPoints)
	p = add32(p, uint32(len(rows)))
	for _, e := range rows {
		p = add32(p, e.ID)
		flag := e.Flag
		if flag == 0 {
			flag = 1
		}
		p = add32(p, flag)
		p = add32(p, e.Value)
		p = add32(p, 0)
		p = add32(p, e.Timestamp)
	}
	return p
}

// DecodeReputationRequest reads the 4-byte CMD1984 request body.
func DecodeReputationRequest(p []byte) (uint32, error) {
	if len(p) != 4 {
		return 0, fmt.Errorf("reputation request requires 4 bytes")
	}
	return binary.LittleEndian.Uint32(p), nil
}

// EncodeReputationReply builds the 12-byte S2C1984 reply: status, the
// server-owned reputation level, then the unread 7-byte session tail.
func EncodeReputationReply(level uint32) []byte {
	p := make([]byte, 12)
	p[0] = 1
	binary.LittleEndian.PutUint32(p[1:], level)
	return p
}

// EncodeAchievementList builds a NOTI345 ACHIEVEMENT_LIST frame. The capture
// only proves the empty login form (count=0) and populated lists with the
// same framing; rows carry (id, value, u16 zero) and four trailing u32 fields
// follow before the 5-byte session stamp.
func EncodeAchievementList(rows [][2]uint32) []byte {
	p := make([]byte, 0, 4+len(rows)*10+16+5)
	p = add32(p, uint32(len(rows)))
	for _, r := range rows {
		p = add32(p, r[0])
		p = add32(p, r[1])
		p = add16(p, 0)
	}
	for i := 0; i < 4; i++ {
		p = add32(p, 0)
	}
	p = append(p, 0, 0, 0, 0, 0) // 5-byte session stamp, unread -> zeros
	for len(p) < 32 {
		p = append(p, 0)
	}
	return p
}

// EncodeAchievementsDataSnapshotWithGroups is EncodeAchievementsDataSnapshot
// extended with the now-proven A section: official rows are (id,1,points)
// triples - two (1,1,total) rows then one per book.
func EncodeAchievementsDataSnapshotWithGroups(groups [][3]uint32, entries []AchievementEntry) ([]byte, error) {
	body, e := achievementEntries(entries)
	if e != nil {
		return nil, e
	}
	p := make([]byte, 0, 8+len(groups)*achievementGroupWidth+len(body)+achievementEndMarkerWidth+achievementSnapshotTail)
	p = add32(p, uint32(len(groups)))
	for _, g := range groups {
		p = add32(p, g[0])
		p = add32(p, g[1])
		p = add32(p, g[2])
	}
	p = add32(p, uint32(len(entries)))
	p = append(p, body...)
	p = add32(p, 0xFFFFFFFF)
	p = add16(p, 0)
	p = append(p, 0, 0, 0, 0) // f32
	return p, nil
}
