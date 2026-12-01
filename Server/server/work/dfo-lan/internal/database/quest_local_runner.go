package database

import (
	"context"
	"database/sql"
	"time"
)

// Local quest transactions use the engine's BEGIN IMMEDIATE serialization.
// The runner shares the engine transaction and stores timestamps as Unix micros.
type localQuestTx struct {
	txHandle
	tx *sql.Tx
}

func (s *Store) beginLocalQuest(ctx context.Context) (*localQuestTx, error) {
	h, err := s.engine.begin(ctx)
	if err != nil {
		return nil, err
	}
	return &localQuestTx{txHandle: h, tx: h.(*sqliteTx).tx}, nil
}
func (t *localQuestTx) Commit(ctx context.Context) error   { return t.commit(ctx) }
func (t *localQuestTx) Rollback(ctx context.Context) error { return t.rollback(ctx) }

type localQuestRow struct{ row *sql.Row }

func (r localQuestRow) Scan(dst ...any) error {
	// The SQLite DSN uses _inttotime=1 with unix_micro, matching schema TIMESTAMP columns.
	return storageError(r.row.Scan(dst...))
}
func localQuestArgs(args []any) []any {
	out := append([]any(nil), args...)
	for i, v := range out {
		if t, ok := v.(time.Time); ok {
			out[i] = t.UnixMicro()
		}
	}
	return out
}
func (t *localQuestTx) QueryRow(ctx context.Context, query string, args ...any) localQuestRow {
	return localQuestRow{t.tx.QueryRowContext(ctx, query, localQuestArgs(args)...)}
}

type localQuestTag int64

func (t localQuestTag) RowsAffected() int64 { return int64(t) }
func (t *localQuestTx) Exec(ctx context.Context, query string, args ...any) (localQuestTag, error) {
	r, err := t.tx.ExecContext(ctx, query, localQuestArgs(args)...)
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	return localQuestTag(n), err
}
func (s *Store) localQuestQuery(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return s.engine.(*sqliteEngine).db.QueryContext(ctx, query, localQuestArgs(args)...)
}
func (s *Store) localQuestQueryRow(ctx context.Context, query string, args ...any) localQuestRow {
	return localQuestRow{s.engine.(*sqliteEngine).db.QueryRowContext(ctx, query, localQuestArgs(args)...)}
}
