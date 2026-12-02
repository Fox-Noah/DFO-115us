package database

import (
	"context"
	"dfolan/internal/database/sqlcgen"
	"encoding/json"
	"fmt"
)

const directTradeModel = "direct-trade-v1"

type DirectTradeParty struct {
	AccountID, CharacterID int64
	ConfigVersion          string
}

// CommitDirectTrade settles both saved characters and records matching receipts
// in one transaction. prepare receives the locked, current inventory snapshots.
func (s *Store) CommitDirectTrade(ctx context.Context, parties [2]DirectTradeParty, key string,
	prepare func([2]Character) ([2]json.RawMessage, error),
) (roles [2]Character, applied bool, err error) {
	if key == "" || len(key) > 160 || prepare == nil || parties[0].CharacterID == parties[1].CharacterID {
		return roles, false, fmt.Errorf("invalid direct trade")
	}
	for _, p := range parties {
		if p.CharacterID <= 0 || p.AccountID <= 0 || p.ConfigVersion == "" {
			return roles, false, fmt.Errorf("invalid direct trade participant")
		}
	}
	tx, err := s.engine.begin(ctx)
	if err != nil {
		return roles, false, err
	}
	defer tx.rollback(ctx)
	q := tx.queries()
	rows, err := q.LockMailCharacters(ctx, []int64{parties[0].CharacterID, parties[1].CharacterID})
	if err != nil {
		return roles, false, err
	}
	for _, row := range rows {
		role := storedCharacter(sqlcgen.CharactersRow(row))
		for i, p := range parties {
			if role.ID == p.CharacterID {
				roles[i] = role
			}
		}
	}
	receipt, err := json.Marshal(parties)
	if err != nil {
		return roles, false, err
	}
	pending := 0
	for i, p := range parties {
		if roles[i].ID != p.CharacterID || roles[i].AccountID != p.AccountID || roles[i].ConfigVersion != p.ConfigVersion {
			return roles, false, fmt.Errorf("direct trade participant has changed")
		}
		prior, err := q.StoredCharacterEvent(ctx, sqlcgen.StoredCharacterEventParams{CharacterID: p.CharacterID, EventKey: key})
		if isNoRows(err) {
			pending++
			continue
		}
		if err != nil {
			return roles, false, err
		}
		var recorded [2]DirectTradeParty
		if prior.Model != directTradeModel || json.Unmarshal(prior.Outcome, &recorded) != nil || recorded != parties {
			return roles, false, fmt.Errorf("conflicting direct trade receipt")
		}
	}
	if pending == 0 {
		return roles, false, tx.commit(ctx)
	}
	if pending != len(parties) {
		return roles, false, fmt.Errorf("incomplete direct trade receipt")
	}
	states, err := prepare(roles)
	if err != nil {
		return roles, false, err
	}
	for i, state := range states {
		if !json.Valid(state) {
			return roles, false, fmt.Errorf("invalid direct trade inventory")
		}
		p := parties[i]
		if err = q.UpdateCharacterState(ctx, sqlcgen.UpdateCharacterStateParams{CharacterID: p.CharacterID, State: state}); err != nil {
			return roles, false, err
		}
		if err = q.RecordCharacterEvent(ctx, sqlcgen.RecordCharacterEventParams{
			CharacterID: p.CharacterID, EventKey: key, ConfigVersion: p.ConfigVersion, Model: directTradeModel, Outcome: receipt,
		}); err != nil {
			return roles, false, err
		}
	}
	if err = tx.commit(ctx); err != nil {
		return roles, false, err
	}
	for i := range roles {
		roles[i].State = states[i]
	}
	return roles, true, nil
}
