package main

import (
	"context"
	"crypto/sha256"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
)

var errDirectTradeSettlement = errors.New("交易结算失败")

// directTradeSession owns one invitation and a revision shared by both offers.
// The actor routing layer establishes the two participants before creating it.
type directTradeSession struct {
	wireMu                     sync.Mutex
	mu                         sync.Mutex
	parties                    [2]database.DirectTradeParty
	peers                      [2]*lanPeer
	key                        string
	accepted, settling, closed bool
	revision                   uint64
	locked                     [2]bool
	confirmed                  [2]bool
	offers                     [2]inventory.DirectTradeOffer
	offerSlots                 [2]map[uint16]protocol.MailSendItem
	inventoryHashes            [2][sha256.Size]byte
}

// setOfferSlot records the original bag position behind a trade window slot.
// Trade window slots are assigned by the server; they are not bag positions.
func (s *directTradeSession) setOfferSlot(character int64, slot uint16, item protocol.MailSendItem, fingerprint [sha256.Size]byte, withdraw bool) (uint16, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.participant(character)
	if i < 0 || !s.accepted || s.closed || s.settling || s.locked[i] {
		return 0, fmt.Errorf("当前交易无法变更报价")
	}
	if s.offerSlots[i] == nil {
		s.offerSlots[i] = make(map[uint16]protocol.MailSendItem)
	}
	slots := s.offerSlots[i]
	if s.offers[i].Fingerprints == nil {
		s.offers[i].Fingerprints = make(map[protocol.MailSendItem][sha256.Size]byte)
	}
	if withdraw {
		if existing, exists := slots[slot]; !exists || existing.Template != item.Template || existing.Amount != item.Amount {
			return 0, fmt.Errorf("交易栏位置没有物品")
		}
		delete(s.offers[i].Fingerprints, slots[slot])
		delete(slots, slot)
	} else {
		// The client draws nine item cells, looking up each at index + 3
		// in both trade containers (0x14671113c).
		const firstItemSlot, endItemSlot = 3, 12
		for slot = firstItemSlot; slot < endItemSlot; slot++ {
			if _, exists := slots[slot]; !exists {
				break
			}
		}
		if slot == endItemSlot {
			return 0, fmt.Errorf("交易栏已满")
		}
		for _, existing := range slots {
			if existing.List == item.List && existing.Slot == item.Slot {
				return 0, fmt.Errorf("背包位置已登记到交易栏")
			}
		}
		slots[slot] = item
		s.offers[i].Fingerprints[item] = fingerprint
	}
	order := make([]uint16, 0, len(slots))
	for pos := range slots {
		order = append(order, pos)
	}
	slices.Sort(order)
	items := make([]protocol.MailSendItem, 0, len(order))
	for _, pos := range order {
		items = append(items, slots[pos])
	}
	s.offers[i].Items = items
	s.revision++
	s.confirmed = [2]bool{}
	return slot, nil
}

func (s *directTradeSession) setOfferGold(character int64, amount uint32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.participant(character)
	if i < 0 || !s.accepted || s.closed || s.settling || s.locked[i] {
		return fmt.Errorf("当前交易无法变更金币")
	}
	if s.offers[i].Gold != amount {
		s.offers[i].Gold = amount
		s.revision++
		s.confirmed = [2]bool{}
	}
	return nil
}

func (s *directTradeSession) bothLocked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.locked[0] && s.locked[1]
}

func (s *directTradeSession) accept(character int64) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.settling || s.accepted || character != s.parties[1].CharacterID {
		return s.revision, fmt.Errorf("交易邀请已失效或不属于该角色")
	}
	s.accepted = true
	s.revision++
	return s.revision, nil
}

func (s *directTradeSession) changeOffer(character int64, offer inventory.DirectTradeOffer) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.participant(character)
	if i < 0 || !s.accepted || s.closed || s.settling || s.locked[i] {
		return s.revision, fmt.Errorf("当前交易无法变更报价")
	}
	if s.offers[i].Gold == offer.Gold && slices.Equal(s.offers[i].Items, offer.Items) {
		return s.revision, nil
	}
	offer.Items = slices.Clone(offer.Items)
	s.offers[i] = offer
	s.revision++
	s.locked = [2]bool{}
	s.confirmed = [2]bool{}
	return s.revision, nil
}

func (s *directTradeSession) setLocked(character int64, locked bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.participant(character)
	if i < 0 || !s.accepted || s.closed || s.settling {
		return false
	}
	if s.locked[i] != locked {
		s.locked[i] = locked
		s.confirmed = [2]bool{}
		s.revision++
	}
	return true
}

// currentRevision is the revision an unmodified C24 state would confirm.
// confirm() re-checks it under the same lock before settling.
func (s *directTradeSession) currentRevision() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revision
}

func (s *directTradeSession) cancel(character int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.participant(character) < 0 || s.closed || s.settling {
		return false
	}
	s.closed = true
	return true
}

func (s *directTradeSession) participant(character int64) int {
	for i, p := range s.parties {
		if character > 0 && p.CharacterID == character {
			return i
		}
	}
	return -1
}

func (s *directTradeSession) confirm(ctx context.Context, character int64, revision uint64, state json.RawMessage,
	store *database.Store, exchange func([2]json.RawMessage, [2]inventory.DirectTradeOffer) ([2]json.RawMessage, error),
) ([2]database.Character, bool, error) {
	s.mu.Lock()
	i := s.participant(character)
	if i < 0 || !s.accepted || s.closed || s.settling || revision != s.revision || !s.locked[0] || !s.locked[1] {
		s.mu.Unlock()
		return [2]database.Character{}, false, fmt.Errorf("交易报价已改变或交易已结束")
	}
	if store == nil || exchange == nil {
		s.mu.Unlock()
		return [2]database.Character{}, false, fmt.Errorf("交易结算未就绪")
	}
	fingerprint, err := directTradeInventoryHash(state)
	if err != nil {
		s.mu.Unlock()
		return [2]database.Character{}, false, err
	}
	s.inventoryHashes[i], s.confirmed[i] = fingerprint, true
	if !s.confirmed[1-i] {
		s.mu.Unlock()
		return [2]database.Character{}, false, nil
	}
	s.settling = true
	offers, hashes := s.offers, s.inventoryHashes
	s.mu.Unlock()

	roles, applied, err := store.CommitDirectTrade(ctx, s.parties, s.key, func(roles [2]database.Character) ([2]json.RawMessage, error) {
		for j, role := range roles {
			hash, err := directTradeInventoryHash(role.State)
			if err != nil || hash != hashes[j] {
				return [2]json.RawMessage{}, fmt.Errorf("交易确认后背包发生变化")
			}
		}
		return exchange([2]json.RawMessage{roles[0].State, roles[1].State}, offers)
	})
	s.mu.Lock()
	s.settling, s.closed = false, true
	s.mu.Unlock()
	if err != nil {
		return roles, false, fmt.Errorf("%w: %w", errDirectTradeSettlement, err)
	}
	return roles, applied, err
}

func directTradeInventoryHash(state json.RawMessage) ([sha256.Size]byte, error) {
	var document map[string]json.RawMessage
	if err := json.Unmarshal(state, &document); err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(document["inventory"]), nil
}
