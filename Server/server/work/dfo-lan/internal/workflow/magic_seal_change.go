package workflow

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

type MagicSealChangeReceipt struct {
	Request  protocol.MagicSealChangeRequest `json:"request"`
	Sequence uint64                          `json:"sequence"`
	Record   []byte                          `json:"record"`
	Gold     uint32                          `json:"gold"`
	NewGold  uint32                          `json:"new_gold"`
}

func (s *UnsealService) ChangeMagicSeal(ctx context.Context, role database.Character, r protocol.MagicSealChangeRequest) (database.Character, MagicSealChangeReceipt, bool, error) {
	var out MagicSealChangeReceipt
	if s == nil || s.Store == nil || s.Equipment == nil || s.RandomOptions == nil {
		return role, out, false, fmt.Errorf("magic seal service unavailable")
	}
	before, err := inventory.ReadBag(role.State)
	if err != nil {
		return role, out, false, err
	}
	seq := before.MagicSealChangeSeq
	key := fmt.Sprintf("magic-seal-change:%d:%d:%d:%d", seq, r.Space, r.Slot, r.Option)
	rng, err := newUnsealRand()
	if err != nil {
		return role, out, false, err
	}
	saved, applied, err := s.Store.CommitCharacterEvent(ctx, role.AccountID, role.ID, role.ConfigVersion, key, s.Model,
		func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			bag, e := inventory.ReadBag(current.State)
			if e != nil {
				return nil, nil, e
			}
			if bag.MagicSealChangeSeq != seq {
				return nil, nil, fmt.Errorf("stale magic seal change sequence")
			}
			bag, row, cost, e := bag.ChangeMagicSeal(s.Equipment, s.RandomOptions, r, rng)
			if e != nil {
				return nil, nil, e
			}
			state, e := inventory.SaveBag(current.State, bag)
			if e != nil {
				return nil, nil, e
			}
			out = MagicSealChangeReceipt{r, seq, append([]byte(nil), row[:]...), cost, bag.Gold}
			receipt, e := json.Marshal(out)
			return state, receipt, e
		})
	if err != nil {
		return role, out, false, err
	}
	data, err := s.Store.CharacterEventReceipt(ctx, role.AccountID, role.ID, key)
	if err != nil {
		return role, out, false, err
	}
	if err = json.Unmarshal(data, &out); err != nil {
		return role, out, false, err
	}
	if out.Sequence != seq || out.Request != r || len(out.Record) != protocol.CurrentItemRecordSize {
		return role, out, false, fmt.Errorf("magic seal receipt conflict")
	}
	saved.WireID = role.WireID
	return saved, out, applied, nil
}
