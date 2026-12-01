package database

import (
	"context"
	"fmt"
	"strings"
)

// ClearAccounts removes every row owned by accounts/characters while keeping
// the database file and its migration ledger intact. The game recreates the
// schema on a fresh install; this is the GM "reset all accounts" operation.
//
// SQLite is the only supported engine. Foreign keys are disabled for the
// duration of the wipe because the schema has no cascade from accounts to the
// dozens of per-character tables; deleting in dependency order by hand would
// drift the moment a new table is added.
func (s *Store) ClearAccounts(ctx context.Context) (int, error) {
	engine, ok := s.engine.(*sqliteEngine)
	if !ok {
		return 0, fmt.Errorf("清空账号数据仅支持 SQLite 存档")
	}
	conn, err := engine.db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	if _, err = conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return 0, err
	}
	defer func() {
		// Restore the connection's normal constraint checking even when the
		// wipe fails halfway through.
		_, _ = conn.ExecContext(context.Background(), `PRAGMA foreign_keys = ON`)
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var cleared int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts`).Scan(&cleared); err != nil {
		return 0, err
	}

	rows, err := tx.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return 0, err
	}
	var tables []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			_ = rows.Close()
			return 0, err
		}
		if name == "storage_migrations" {
			continue
		}
		tables = append(tables, name)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return 0, err
	}

	for _, name := range tables {
		stmt := `DELETE FROM ` + quoteSQLiteIdent(name)
		if _, err = tx.ExecContext(ctx, stmt); err != nil {
			return 0, fmt.Errorf("清空表 %s 失败：%w", name, err)
		}
	}
	// Restart AUTOINCREMENT counters so the first new account/character starts
	// from 1 again. Older databases may not have sqlite_sequence at all.
	if _, err = tx.ExecContext(ctx, `DELETE FROM sqlite_sequence`); err != nil && !strings.Contains(err.Error(), "no such table") {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return cleared, nil
}

func quoteSQLiteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

