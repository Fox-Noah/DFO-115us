package main

// 成就域的 wireprobe 接线，移植自本地 cross_domain.go / achievement_book_flow.go。
// 状态所有权留在 internal/achievement（Service 是唯一计数/完成/声望判定者）；
// 持久化接缝是 database.Store.CommitAchievement（character_events 幂等回执 +
// 角色行锁，与 booster/attendance 同一原语）。
//
// 本文件只负责：
//   - CMD409  ACHIEVEMENT_TRIGGER（只读应答，客户端上报永远不改权威值）；
//   - CMD1983/1984 成就书/声望查询（应答从角色持久态推导，不缓存）；
//   - 已提交业务事件 → achievement.Service.Apply → NOTI2168 增量计划；
//   - 登录段 345 + 2168 两段快照的构建。
//
// 内容源：internal/catalog.AchievementBook（etc/achievements/*.cos 原生直读）。
// 书目录为 nil 时 1983/1984 回失败应答、2168 A-section 退化为空——不回落 JSON。

import (
	"context"
	"dfolan/internal/achievement"
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"fmt"
	"sort"
	"time"
)

// achievementCommand 是 CMD409；同号 noti 与本处理器无关（kind=1 才应答）。
const achievementCommand = 409

// achievementDisplayFlag resolves the wire flag of a persisted row: flag<2
// rows that already meet their PVF goal (migrated v1 counters, or rows
// committed before the book catalog knew the goal) display as completed.
func achievementDisplayFlag(book *catalog.AchievementBook, id uint32, flag, value uint32) uint32 {
	if flag == 0 {
		flag = 1
	}
	if flag < 2 {
		if goal := book.Goal(id); goal > 0 && value >= goal {
			return 2
		}
	}
	return flag
}

// achievementBookRows decodes the persisted achievement section and returns
// the progressed rows of one book in ascending id order plus the completed
// id set shared by the point tallies.
func achievementBookRows(st achievement.State, book uint32, cat *catalog.AchievementBook) (rows []protocol.AchievementEntry, completed map[uint32]bool) {
	completed = map[uint32]bool{}
	for _, e := range st.Entries() {
		flag := achievementDisplayFlag(cat, e.ID, e.Flag, e.Value)
		if flag >= 2 {
			completed[e.ID] = true
		}
		b, ok := cat.Category(e.ID)
		if !ok || b != book {
			continue
		}
		rows = append(rows, protocol.AchievementEntry{ID: e.ID, Flag: flag, Value: e.Value, Timestamp: e.Timestamp})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows, completed
}

// achievementBookRequest executes one CMD1983 book query. The reply lists
// only this character's progressed rows of the requested book; books absent
// from the PVF catalog answer with an empty row set rather than an error, so
// a client asking about a book this PVF does not define gets a valid reply.
func (client *gameConnection) achievementBookRequest(p []byte) ([]outboundPacket, error) {
	req, e := protocol.DecodeAchievementsRequest(p)
	if e != nil {
		return nil, e
	}
	if client.worldState == nil || client.worldState.role.ID == 0 {
		return nil, fmt.Errorf("achievements request before character selection")
	}
	if client.achievementBook == nil {
		return nil, fmt.Errorf("achievement book catalog unavailable")
	}
	st, e := achievement.DecodeState(client.worldState.role.State)
	if e != nil {
		return nil, e
	}
	rows, completed := achievementBookRows(st, req.Book, client.achievementBook)
	body := protocol.EncodeAchievementsReply(req.Book,
		client.achievementBook.TotalPoints(completed),
		client.achievementBook.BookPoints(req.Book, completed), rows)
	return []outboundPacket{{Name: "achievement_book_reply", Kind: 1, ID: 1983, Payload: body}}, nil
}

// reputationRequest executes one CMD1984 reputation query. The request's
// u32 (observed 33) echoes the client's cached level; the reply carries the
// server-owned reputation level from the persisted achievement section.
func (client *gameConnection) reputationRequest(p []byte) ([]outboundPacket, error) {
	if _, e := protocol.DecodeReputationRequest(p); e != nil {
		return nil, e
	}
	if client.worldState == nil || client.worldState.role.ID == 0 {
		return nil, fmt.Errorf("reputation request before character selection")
	}
	st, e := achievement.DecodeState(client.worldState.role.State)
	if e != nil {
		return nil, e
	}
	return []outboundPacket{{Name: "reputation_reply", Kind: 1, ID: 1984, Payload: protocol.EncodeReputationReply(st.RepLevel)}}, nil
}

// achievementTriggerPackets 执行一次 CMD409。
//
// 客户端上报**只读**成就进度（E 文档 §1）：服务端只把已经提交的权威值
// 读回去——既不能推进计数也不能完成（tracked=false 表示这个 id 没有成就
// 的权威值：既不在规则里也不存在于提交状态里），客户端值恒为 0，拒绝调用
// 方伪造任何进度。
func (client *gameConnection) achievementTriggerPackets(p []byte) ([]outboundPacket, bool, error) {
	req, e := protocol.DecodeAchievementTrigger(p)
	if e != nil {
		return nil, false, e
	}
	if client.achievementService == nil {
		return nil, false, fmt.Errorf("achievement service unavailable")
	}
	if client.worldState == nil || client.worldState.role.ID == 0 {
		return nil, false, fmt.Errorf("achievement trigger before character selection")
	}
	value, tracked, e := client.achievementService.Trigger(client.worldState.role, req.AchievementID)
	if e != nil {
		return nil, false, e
	}
	body, e := protocol.AchievementTriggerSuccess(req, value)
	if e != nil {
		return nil, false, e
	}
	return []outboundPacket{{"achievement_trigger_ack", 1, achievementCommand, body}}, tracked, nil
}

// achievementEventPackets 提交一个**已经成功**的业务动作并返回 NOTI2168
// 计划。
//
// 没有计数器移动（事件未映射 / 已达上限 / 同一动作键重复提交）时返回空
// 计划，也不写库——“无进度变化时不发包”由 achievement.Service 保证。
// role 指针由调用方持有会话角色：Apply 提交后必须替换最新态，后续
// CMD409/CMD1983 读到的是新成就段。
func (client *gameConnection) achievementEventPackets(ev achievement.Event) ([]outboundPacket, error) {
	return client.applyAchievementEvent(ev, true)
}

// Quest completion persists progress without the incremental NOTI2168:
// gf115-20260928 recorded no such push, and the local client incremental
// handler damaged the achievement manager on that path. Login/book queries
// still project the committed counter from the authoritative saved state.
func (client *gameConnection) persistQuestAchievement(ev achievement.Event) error {
	_, err := client.applyAchievementEvent(ev, false)
	return err
}

func (client *gameConnection) applyAchievementEvent(ev achievement.Event, notify bool) ([]outboundPacket, error) {
	if client.achievementService == nil || client.worldState == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, e := client.achievementService.Apply(ctx, client.worldState.role, ev)
	if e != nil {
		return nil, e
	}
	if res.Committed {
		client.worldState.role = res.Role
	}
	if !notify || len(res.Changed) == 0 {
		return nil, nil
	}
	plan := make([]outboundPacket, 0, len(res.Changed))
	for _, c := range res.Changed {
		// 已验证的增量形态只是"一行一条"，发包时才按行拼一张增量表。
		flag := c.Flag
		if flag == 0 {
			flag = 1
		}
		body, e := protocol.EncodeAchievementsDataIncremental([]protocol.AchievementEntry{{ID: c.ID, Flag: flag, Value: c.Value, Timestamp: c.Timestamp}})
		if e != nil {
			return plan, e
		}
		plan = append(plan, outboundPacket{"achievement_progress_notice", 0, 2168, body})
	}
	return plan, nil
}

// reportAchievementError 把跨域失败记成事件。业务已经提交，所以这里只
// 报告，不改变已经发出的回执。
func (client *gameConnection) reportAchievementError(characterID int64, scope string, e error) {
	if e == nil {
		return
	}
	client.event(map[string]any{"kind": "cross_domain_warning", "character_id": characterID, "warning": scope + ": " + e.Error()})
}

// achievementSnapshot2168 builds the login-burst NOTI2168 body: A-section
// book aggregates (1,1,total) ×2 then (book,1,points) per book, then the
// B-section committed rows. A nil book catalog degrades the A section to
// empty instead of failing login.
func achievementSnapshot2168(st achievement.State, book *catalog.AchievementBook) ([]byte, error) {
	entries := st.Entries()
	rows := make([]protocol.AchievementEntry, 0, len(entries))
	completed := map[uint32]bool{}
	for _, e := range entries {
		flag := achievementDisplayFlag(book, e.ID, e.Flag, e.Value)
		if flag >= 2 {
			completed[e.ID] = true
		}
		rows = append(rows, protocol.AchievementEntry{ID: e.ID, Flag: flag, Value: e.Value, Timestamp: e.Timestamp})
	}
	var groups [][3]uint32
	if book != nil {
		total := book.TotalPoints(completed)
		// The official A section opens with two identical (1,1,total) rows
		// before one (book,1,points) row per book.
		groups = append(groups, [3]uint32{1, 1, total}, [3]uint32{1, 1, total})
		for _, b := range book.Books() {
			groups = append(groups, [3]uint32{b, 1, book.BookPoints(b, completed)})
		}
	}
	return protocol.EncodeAchievementsDataSnapshotWithGroups(groups, rows)
}
