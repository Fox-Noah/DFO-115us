package database

import (
	"context"
	"dfolan/internal/database/sqlcgen"
	"encoding/json"
)

// Only the isolated offline helper includes this writer. Corrections describe
// current data, so no event receipt may suppress a later restored save.
func (s *Store) SaveOfflineCustomOptions(ctx context.Context, account, id int64,
	apply func(*Tx, Character) (json.RawMessage, bool, error)) (Character, bool, error) {
	tx, err := s.engine.begin(ctx)
	if err != nil {
		return Character{}, false, err
	}
	defer tx.rollback(ctx)
	q := tx.queries()
	if _, err = q.LockAccountState(ctx, account); err != nil {
		return Character{}, false, err
	}
	role, err := lockCharacter(ctx, tx, account, id)
	if err != nil {
		return role, false, err
	}
	next, changed, err := apply(newTx(q, account, id), role)
	if err != nil || !changed {
		return role, false, err
	}
	if err = q.UpdateCharacterState(ctx, sqlcgen.UpdateCharacterStateParams{CharacterID: id, State: next}); err != nil {
		return role, false, err
	}
	if err = tx.commit(ctx); err != nil {
		return role, false, err
	}
	role.State = next
	return role, true, nil
}
