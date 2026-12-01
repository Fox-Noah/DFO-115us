package database

// 回归系统持久化：两张表（会话状态 + 每键去重账本），schema 在
// sql/sqlite/migrations/0001_initial.sql 的 0040_character_return_system
// 节一次性建齐（pgdata 时代的 return-system-20260921-C 迁移的 SQLite 形态）。
// 所有写路径都过 returnsys.Service 的接口提交事件，不直接写这两张表。
//
// 读不到行时 Load 按"未初始化"返回 found=false，让缺省角色（旧存档、未走
// 过回归资格的角色）按默认初始化，不把缺失当数据损坏。

import (
	"context"
	"encoding/json"
	"fmt"

	"dfolan/internal/returnsys"
)

// returnSystemQueries 是本域需要的查询面（SQLite-only 手写实现），
// 嵌入 querySet。
type returnSystemQueries interface {
	ReturnSystemLoad(ctx context.Context, account, characterID int64) (returnSystemStateRow, error)
	ReturnSystemUpsert(ctx context.Context, arg returnSystemUpsertParams) error
	ReturnSystemDedupInsert(ctx context.Context, characterID int64, dedupKey string) (bool, error)
}

type returnSystemStateRow struct {
	CharacterID int64
	Eligible    bool
	Version     int64
	SeasonID    int64
	Missions    json.RawMessage
	Guide       []byte
}

type returnSystemUpsertParams struct {
	CharacterID int64
	Eligible    bool
	Version     int64
	SeasonID    int64
	Missions    json.RawMessage
	Guide       []byte
}

func (q *sqliteQueries) ReturnSystemLoad(ctx context.Context, account, characterID int64) (returnSystemStateRow, error) {
	var row returnSystemStateRow
	err := q.queryRow(ctx, `SELECT r.character_id, r.eligible, r.version, r.season_id, r.missions, r.guide
FROM character_return_system r JOIN characters c ON c.id = r.character_id
WHERE r.character_id = ? AND c.account_id = ?`, characterID, account).
		Scan(&row.CharacterID, &row.Eligible, &row.Version, &row.SeasonID, &row.Missions, &row.Guide)
	return row, storageError(err)
}

func (q *sqliteQueries) ReturnSystemUpsert(ctx context.Context, arg returnSystemUpsertParams) error {
	_, err := q.exec(ctx, `INSERT INTO character_return_system(character_id,eligible,version,season_id,missions,guide)
VALUES(?,?,?,?,?,?)
ON CONFLICT(character_id) DO UPDATE SET eligible=excluded.eligible, version=excluded.version,
 season_id=excluded.season_id, missions=excluded.missions, guide=excluded.guide,
 updated_at=CAST((julianday('now') - 2440587.5) * 86400000000 AS INTEGER)`,
		arg.CharacterID, arg.Eligible, arg.Version, arg.SeasonID, arg.Missions, arg.Guide)
	return storageError(err)
}

func (q *sqliteQueries) ReturnSystemDedupInsert(ctx context.Context, characterID int64, dedupKey string) (bool, error) {
	res, err := q.exec(ctx, `INSERT INTO character_return_system_events(character_id,dedup_key) VALUES(?,?) ON CONFLICT DO NOTHING`,
		characterID, dedupKey)
	if err != nil {
		return false, storageError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, storageError(err)
	}
	return n == 1, nil
}

// MigrateReturnSystem 与既有 Migrate* 同形：schema 由 0001_initial.sql 的
// 0040 节在建库时建齐，这里只保留调用面与域意图。
func (s *Store) MigrateReturnSystem(ctx context.Context) error {
	return s.execMigration(ctx, "0040_character_return_system.sql")
}

// LoadReturnSystem 读角色状态；没有行时返回 found=false，让缺省按默认初始
// 化——不是旧角色数据的关键路径，不能因为没读过就算数据损坏。
func (s *Store) LoadReturnSystem(ctx context.Context, account, characterID int64) (returnsys.State, bool, error) {
	row, e := s.queries.ReturnSystemLoad(ctx, account, characterID)
	if e != nil {
		if isNoRows(e) {
			return returnsys.State{}, false, nil
		}
		return returnsys.State{}, false, e
	}
	st := returnsys.State{
		CharacterID: row.CharacterID,
		Eligible:    row.Eligible,
		Version:     uint32(row.Version),
		SeasonID:    uint32(row.SeasonID),
	}
	if len(row.Missions) > 0 {
		if e = json.Unmarshal(row.Missions, &st.Missions); e != nil {
			return returnsys.State{}, false, fmt.Errorf("corrupt return system missions: %w", e)
		}
	}
	st.Guide = row.Guide
	return st.Normalize(), true, nil
}

// CommitReturnSystem 原子写状态 + 登记去重键；任一去重键已存在则整笔回滚
// 并返回 false，表示事件为当前已处理过。
func (s *Store) CommitReturnSystem(ctx context.Context, account int64, st returnsys.State, dedupKeys []string) (bool, error) {
	st = st.Normalize()
	missions, e := json.Marshal(st.Missions)
	if e != nil {
		return false, e
	}
	if len(st.Guide) != returnsys.GuideFlagBytes {
		return false, fmt.Errorf("return system guide must be %d bytes", returnsys.GuideFlagBytes)
	}
	for _, k := range dedupKeys {
		if k == "" || len(k) > 200 {
			return false, fmt.Errorf("invalid return system dedup key")
		}
	}
	tx, e := s.engine.begin(ctx)
	if e != nil {
		return false, e
	}
	defer tx.rollback(ctx)
	if _, e = lockCharacter(ctx, tx, account, st.CharacterID); e != nil {
		return false, fmt.Errorf("return system character is not owned: %w", e)
	}
	queries := tx.queries()
	if e = queries.ReturnSystemUpsert(ctx, returnSystemUpsertParams{
		CharacterID: st.CharacterID, Eligible: st.Eligible,
		Version: int64(st.Version), SeasonID: int64(st.SeasonID),
		Missions: missions, Guide: st.Guide,
	}); e != nil {
		return false, e
	}
	for _, k := range dedupKeys {
		inserted, e := queries.ReturnSystemDedupInsert(ctx, st.CharacterID, k)
		if e != nil {
			return false, e
		}
		if !inserted {
			// 去重键已存在：行为视为已经处理过，回滚状态写入。
			return false, nil
		}
	}
	if e = tx.commit(ctx); e != nil {
		return false, e
	}
	return true, nil
}

// ReturnSystemRepository 把 *Store 包成 returnsys.Repository。
type ReturnSystemRepository struct {
	store   *Store
	account int64
}

func (s *Store) ReturnSystemRepository(account int64) *ReturnSystemRepository {
	return &ReturnSystemRepository{store: s, account: account}
}

func (r *ReturnSystemRepository) Load(ctx context.Context, characterID int64) (returnsys.State, bool, error) {
	return r.store.LoadReturnSystem(ctx, r.account, characterID)
}

func (r *ReturnSystemRepository) Commit(ctx context.Context, st returnsys.State, dedupKeys []string) (bool, error) {
	return r.store.CommitReturnSystem(ctx, r.account, st, dedupKeys)
}

var _ returnsys.Repository = (*ReturnSystemRepository)(nil)
