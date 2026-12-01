package workflow

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
)

const avatarStandardStateKey = "avatar_standardization"
const avatarStandardEvent = "avatar-standard-v1"

var errAvatarRefundNoCapacity = errors.New("avatar emblem refunds remain safely stored")

type AvatarStandardState struct {
	Version        uint8             `json:"version"`
	RefundSequence uint64            `json:"refund_sequence,omitempty"`
	Pending        map[uint32]uint32 `json:"pending_emblems,omitempty"`
}

type AvatarStandardService struct {
	Store    *database.Store
	Standard *inventory.AvatarStandardizer
	Awarder  *inventory.Awarder
	// Closet backing is a projection of physical bar rows where possible;
	// its owner resolves aliases so those emblems are never refunded twice.
	NormalizeBacking func(before, after json.RawMessage, standard *inventory.AvatarStandardizer) (json.RawMessage, []uint32, int, error)
}

func ReadAvatarStandardState(raw json.RawMessage) (AvatarStandardState, error) {
	var root map[string]json.RawMessage
	var state AvatarStandardState
	if err := json.Unmarshal(raw, &root); err != nil {
		return state, err
	}
	if len(root[avatarStandardStateKey]) > 0 {
		if err := json.Unmarshal(root[avatarStandardStateKey], &state); err != nil {
			return state, err
		}
	}
	if state.Pending == nil {
		state.Pending = map[uint32]uint32{}
	}
	return state, nil
}

func saveAvatarStandardState(raw json.RawMessage, state AvatarStandardState) (json.RawMessage, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}

	var fields map[string]json.RawMessage
	if len(root[avatarStandardStateKey]) > 0 {
		if err = json.Unmarshal(root[avatarStandardStateKey], &fields); err != nil {
			return nil, err
		}
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	for _, key := range []string{"version", "refund_sequence", "pending_emblems"} {
		delete(fields, key)
	}
	var known map[string]json.RawMessage
	if err = json.Unmarshal(encoded, &known); err != nil {
		return nil, err
	}
	for key, value := range known {
		fields[key] = value
	}
	root[avatarStandardStateKey], err = json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return json.Marshal(root)
}

func (s *AvatarStandardService) Reconcile(ctx context.Context, role database.Character) (database.Character, bool, error) {
	if s == nil || s.Store == nil || s.Standard == nil || s.Standard.Equipment == nil || s.Awarder == nil {
		return role, false, fmt.Errorf("avatar standardization requires owned source and store")
	}
	status, err := ReadAvatarStandardState(role.State)
	if err != nil {
		return role, false, err
	}
	if status.Version >= inventory.AvatarStandardVersion {
		return s.claimRefunds(ctx, role, status)
	}
	saved, fresh, err := s.Store.CommitCharacterEventTx(ctx, role.AccountID, role.ID, role.ConfigVersion, avatarStandardEvent, avatarStandardEvent,
		func(tx *database.Tx, current database.Character) (json.RawMessage, json.RawMessage, error) {
			status, err := ReadAvatarStandardState(current.State)
			if err != nil {
				return nil, nil, err
			}
			next, refunds, changed, err := s.normalizeBag(current.State)
			if err != nil {
				return nil, nil, err
			}
			if s.NormalizeBacking != nil {
				var more []uint32
				var count int
				next, more, count, err = s.NormalizeBacking(current.State, next, s.Standard)
				if err != nil {
					return nil, nil, err
				}
				refunds = append(refunds, more...)
				changed += count
			}
			containers, err := tx.LoadAvatarOwnedContainers(ctx)
			if err != nil {
				return nil, nil, err
			}
			for _, container := range containers {
				raw, more, count, err := s.normalizeVault(container.Items)
				if err != nil {
					return nil, nil, err
				}
				if count > 0 {
					container.Items = raw
					if err := tx.SaveAvatarOwnedContainer(ctx, container); err != nil {
						return nil, nil, err
					}
				}
				refunds = append(refunds, more...)
				changed += count
			}
			mails, err := tx.LoadAvatarOwnedMails(ctx)
			if err != nil {
				return nil, nil, err
			}
			for _, message := range mails {
				raw, more, count, err := s.normalizeMail(message.Assets)
				if err != nil {
					return nil, nil, err
				}
				if count > 0 {
					message.Assets = raw
					if err := tx.SaveAvatarOwnedMailAssets(ctx, message); err != nil {
						return nil, nil, err
					}
				}
				refunds = append(refunds, more...)
				changed += count
			}
			for _, id := range refunds {
				status.Pending[id]++
			}
			status.Version = inventory.AvatarStandardVersion
			next, returned, err := s.deliverRefunds(next, &status)
			if err != nil {
				return nil, nil, err
			}
			next, err = saveAvatarStandardState(next, status)
			if err != nil {
				return nil, nil, err
			}
			receipt, err := json.Marshal(map[string]any{"version": status.Version, "instances": changed, "returned_emblems": returned, "pending_emblems": status.Pending})
			return next, receipt, err
		})
	saved.WireID = role.WireID
	return saved, fresh, err
}

func (s *AvatarStandardService) normalizeBag(raw json.RawMessage) (json.RawMessage, []uint32, int, error) {
	bag, err := inventory.ReadBag(raw)
	if err != nil {
		return nil, nil, 0, err
	}
	var refunds []uint32
	count := 0
	apply := func(rows []inventory.BagEquipment) ([]inventory.BagEquipment, error) {
		out := append([]inventory.BagEquipment(nil), rows...)
		for i, item := range out {
			next, more, changed, err := s.Standard.Normalize(item)
			if err != nil {
				return nil, err
			}
			out[i] = next
			refunds = append(refunds, more...)
			if changed {
				count++
			}
		}
		return out, nil
	}
	if bag.Equipment, err = apply(bag.Equipment); err != nil {
		return nil, nil, 0, err
	}
	if bag.Worn, err = apply(bag.Worn); err != nil {
		return nil, nil, 0, err
	}
	spaces := make(map[byte][]inventory.BagEquipment, len(bag.Special))
	for space, rows := range bag.Special {
		spaces[space], err = apply(rows)
		if err != nil {
			return nil, nil, 0, err
		}
	}
	bag.Special = spaces
	if count == 0 {
		return raw, nil, 0, nil
	}
	next, err := inventory.SaveBag(raw, bag)
	return next, refunds, count, err
}

// Preserve unknown container and attachment fields while replacing only a
// normalized owned equipment instance, including old vault rows without one.
func (s *AvatarStandardService) normalizeVault(raw json.RawMessage) (json.RawMessage, []uint32, int, error) {
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, nil, 0, err
	}
	var refunds []uint32
	count := 0
	for i, row := range rows {
		var item inventory.VaultItem
		if err := json.Unmarshal(row, &item); err != nil {
			return nil, nil, 0, err
		}
		if !item.IsEquip {
			continue
		}
		equipment := inventory.BagEquipment{Slot: item.Slot, Template: item.Template, Durability: item.Durability}
		if item.Equipment != nil {
			equipment = *item.Equipment
		}
		next, more, changed, err := s.Standard.Normalize(equipment)
		if err != nil {
			return nil, nil, 0, err
		}
		if !changed {
			continue
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(row, &fields)
		fields["equipment"], err = json.Marshal(next)
		if err != nil {
			return nil, nil, 0, err
		}
		fields["durability"], _ = json.Marshal(next.Durability)
		rows[i], err = json.Marshal(fields)
		if err != nil {
			return nil, nil, 0, err
		}
		refunds = append(refunds, more...)
		count++
	}
	if count == 0 {
		return raw, nil, 0, nil
	}
	next, err := json.Marshal(rows)
	return next, refunds, count, err
}

func (s *AvatarStandardService) normalizeMail(raw json.RawMessage) (json.RawMessage, []uint32, int, error) {
	var assets []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &assets); err != nil {
		return nil, nil, 0, err
	}
	var refunds []uint32
	count := 0
	for _, asset := range assets {
		var claimed bool
		_ = json.Unmarshal(asset["claimed"], &claimed)
		if claimed || len(asset["item"]) == 0 {
			continue
		}
		var item inventory.MailItem
		if err := json.Unmarshal(asset["item"], &item); err != nil {
			return nil, nil, 0, err
		}
		if item.Equipment == nil {
			continue
		}
		next, more, changed, err := s.Standard.Normalize(*item.Equipment)
		if err != nil {
			return nil, nil, 0, err
		}
		if !changed {
			continue
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(asset["item"], &fields)
		fields["equipment"], err = json.Marshal(next)
		if err != nil {
			return nil, nil, 0, err
		}
		asset["item"], err = json.Marshal(fields)
		if err != nil {
			return nil, nil, 0, err
		}
		refunds = append(refunds, more...)
		count++
	}
	if count == 0 {
		return raw, nil, 0, nil
	}
	next, err := json.Marshal(assets)
	return next, refunds, count, err
}

func (s *AvatarStandardService) deliverRefunds(raw json.RawMessage, status *AvatarStandardState) (json.RawMessage, uint32, error) {
	var ids []uint32
	for id, count := range status.Pending {
		if count > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	next := raw
	var returned uint32
	for _, id := range ids {
		definition, known := s.Awarder.Catalog.Items[id]
		if !known || definition.Kind != "stackable" {
			continue
		}
		limit := definition.StackLimit
		if limit == 0 {
			limit = s.Awarder.Rules.MissingStackLimit
		}
		if limit == 0 {
			limit = 1
		}
		for status.Pending[id] > 0 {
			amount := min(status.Pending[id], limit)
			updated, _, err := s.Awarder.Grant(next, id, amount)
			if errors.Is(err, inventory.ErrBagFull) {
				break
			}
			if err != nil {
				return nil, 0, err
			}
			next = updated
			status.Pending[id] -= amount
			returned += amount
		}
		if status.Pending[id] == 0 {
			delete(status.Pending, id)
		}
	}
	return next, returned, nil
}

func (s *AvatarStandardService) claimRefunds(ctx context.Context, role database.Character, status AvatarStandardState) (database.Character, bool, error) {
	if len(status.Pending) == 0 {
		return role, false, nil
	}
	key := "avatar-standard-refund-v1:" + strconv.FormatUint(status.RefundSequence, 10)
	saved, fresh, err := s.Store.CommitCharacterEvent(ctx, role.AccountID, role.ID, role.ConfigVersion, key, avatarStandardEvent,
		func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			status, err := ReadAvatarStandardState(current.State)
			if err != nil {
				return nil, nil, err
			}
			next, returned, err := s.deliverRefunds(current.State, &status)
			if err != nil {
				return nil, nil, err
			}
			if returned == 0 {
				return nil, nil, errAvatarRefundNoCapacity
			}
			status.RefundSequence++
			next, err = saveAvatarStandardState(next, status)
			if err != nil {
				return nil, nil, err
			}
			receipt, err := json.Marshal(map[string]any{"returned_emblems": returned, "pending_emblems": status.Pending})
			return next, receipt, err
		})
	if errors.Is(err, errAvatarRefundNoCapacity) {
		return role, false, nil
	}
	saved.WireID = role.WireID
	return saved, fresh, err
}
