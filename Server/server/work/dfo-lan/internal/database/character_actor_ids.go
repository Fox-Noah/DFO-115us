package database

import (
	"context"
	"fmt"
)

// RepairDuplicateActorIDs 修复旧存档里跨账号重复的 wire_id。
//
// wire_id 是每个世界帧里公布的 actor server id（选角结果、NOTI2、区域名单、
// 位置、组队名册都用它）。旧分配按账号取 max，导致每个账号的第一个角色都是
// actor 1；两个账号同场景时客户端按 actor 键处理 NOTI2，会把对方的外观套到
// 自己身上（实机症状：一见面角色互换，换装落到队员模型上）。
//
// 分配规则已在连接层改为每次登录分配全局唯一 actor id，这个函数只负责把历史
// 存档里已经重复的 id 一次性重发：同一 wire_id 组里 id 最小的保留，其余按字符
// id 顺序从全表最大值之后重新编号。roster_order 冻结在旧 wire_id 上，角色列表
// 顺序不变。幂等：没有重复的库一行都不动。
func (s *Store) RepairDuplicateActorIDs(ctx context.Context) (int, error) {
	engine, ok := s.engine.(*sqliteEngine)
	if !ok {
		return 0, nil
	}
	conn, err := engine.db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `SELECT id, wire_id FROM characters ORDER BY id`)
	if err != nil {
		return 0, err
	}
	type actorRow struct {
		id   int64
		wire int32
	}
	var all []actorRow
	seen := map[int32]bool{}
	duplicates := 0
	for rows.Next() {
		var r actorRow
		if err = rows.Scan(&r.id, &r.wire); err != nil {
			rows.Close()
			return 0, err
		}
		all = append(all, r)
		if seen[r.wire] {
			duplicates++
		}
		seen[r.wire] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	if duplicates == 0 {
		return 0, nil
	}
	// 角色列表按 coalesce(roster_order, wire_id) 排序；先把缺失的补成旧值，
	// 重发 wire_id 就不会让角色在列表里跳位。
	if _, err = tx.ExecContext(ctx, `UPDATE characters SET roster_order = wire_id WHERE deleted_at IS NULL AND roster_order IS NULL`); err != nil {
		return 0, err
	}
	var highest int32
	for _, r := range all {
		if r.wire > highest {
			highest = r.wire
		}
	}
	assigned := map[int32]bool{}
	for _, r := range all {
		if !assigned[r.wire] {
			assigned[r.wire] = true
			continue
		}
		highest++
		if highest > 65534 {
			return 0, fmt.Errorf("actor id space exhausted while repairing duplicate wire ids")
		}
		if _, err = tx.ExecContext(ctx, `UPDATE characters SET wire_id = ? WHERE id = ?`, highest, r.id); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return duplicates, nil
}
