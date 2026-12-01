package database

import "context"

// OpenUpgradeStage opens an existing, caller-owned copy. It intentionally does
// not stamp identity or run the server's complete schema/bootstrap migrations.
func OpenUpgradeStage(ctx context.Context, c Config) (*Store, error) {
	db, err := openSQLite(ctx, c.SQLitePath, 1, 1000)
	if err != nil {
		return nil, err
	}
	eng := newSQLiteEngine(db)
	return &Store{engine: eng, queries: eng.queries()}, nil
}

// Read roles individually so one incompatible row cannot hide all other roles.
func (s *Store) OfflineCharacterIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.engine.(*sqliteEngine).db.QueryContext(ctx, "SELECT id FROM characters WHERE deleted_at IS NULL")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
