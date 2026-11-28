package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"time"
)

var errTitleVendingCoin = errors.New("insufficient vending currency")

type titleVendingReceipt struct {
	Remaining uint32
	Rewards   [][protocol.CurrentItemRecordSize]byte
	Updates   [][protocol.CurrentItemRecordSize]byte
}

func (client *gameConnection) titleVending(requestData *clientRequest) dispatchAction {
	w := client.worldState
	if w == nil || w.role.ID == 0 || w.activeDungeon != nil || w.loot == nil ||
		w.loot.Catalog.TitleVending == nil || client.wearService == nil || client.wearService.Catalog == nil {
		if client.output.send(1, protocol.TitleVendingCommand, []byte{0, 1, 0}) != nil {
			return dispatchClose
		}
		return dispatchHandled
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	plan, err := client.drawTitles(ctx, requestData.plaintext, requestData.frame.Raw)
	if err != nil {
		code := byte(1)
		if errors.Is(err, inventory.ErrEquipmentBagFull) {
			code = 4
		} else if errors.Is(err, errTitleVendingCoin) {
			code = 22
		}
		client.event(map[string]any{"kind": "title_vending_refused", "reason": err.Error()})
		plan = []outboundPacket{{"title_vending_refused", 1, protocol.TitleVendingCommand, []byte{0, code, 0}}}
	}
	if client.sendPlan(plan, client.logResponseBody) != nil {
		return dispatchClose
	}
	return dispatchHandled
}

func (client *gameConnection) drawTitles(ctx context.Context, request, raw []byte) ([]outboundPacket, error) {
	slot, paidDraws, err := protocol.DecodeTitleVending(request)
	if err != nil {
		return nil, err
	}
	draws := paidDraws
	if paidDraws == 10 {
		draws++
	}
	w, wear := client.worldState, client.wearService
	pool := w.loot.Catalog.TitleVending
	key := fmt.Sprintf("title-vending:%d:%x", w.role.ID, sha256.Sum256(raw))
	var receipt titleVendingReceipt
	saved, applied, err := client.gameStore.CommitCharacterEvent(ctx, w.role.AccountID, w.role.ID, w.role.ConfigVersion,
		key, "title-vending-v1", func(current database.Character) (json.RawMessage, json.RawMessage, error) {
			before, err := inventory.ReadBag(current.State)
			if err != nil {
				return nil, nil, err
			}
			cost := uint64(pool.Cost) * uint64(paidDraws)
			sufficient := false
			for _, row := range before.Items {
				if row.Slot == slot && row.Template == pool.Coin && uint64(row.Amount) >= cost &&
					!protocol.StoredItemExpired(row.ExpireTime, time.Now().Unix()) {
					sufficient = true
					break
				}
			}
			if !sufficient {
				return nil, nil, errTitleVendingCoin
			}
			bag := before
			for i := uint64(0); i < cost; i++ {
				bag, receipt.Remaining, err = bag.Consume(w.loot.Catalog, slot, pool.Coin)
				if err != nil {
					return nil, nil, err
				}
			}
			totalWeight := big.NewInt(pool.Rewards[len(pool.Rewards)-1].UpperBound)
			for i := byte(0); i < draws; i++ {
				draw, err := rand.Int(rand.Reader, totalWeight)
				if err != nil {
					return nil, nil, err
				}
				ticket := draw.Int64()
				index := sort.Search(len(pool.Rewards), func(i int) bool {
					return pool.Rewards[i].UpperBound > ticket
				})
				template := pool.Rewards[index].Template
				kind, err := wear.Catalog.EquipmentKind(template)
				if err != nil || kind != "[title name]" {
					return nil, nil, fmt.Errorf("vending reward %d is not a title", template)
				}
				rewardType, err := wear.Catalog.RewardType(template)
				if err != nil || rewardType > 11 {
					return nil, nil, fmt.Errorf("vending reward %d does not use the title reply shape", template)
				}
				var slots []uint16
				bag, slots, err = bag.AddEquipment(wear.Catalog, wear.BagRules.EquipmentSlots, template, 1)
				if err != nil {
					return nil, nil, err
				}
				row, ok := bag.RowAt(slots[0])
				if !ok {
					return nil, nil, fmt.Errorf("vending reward %d has no inventory row", template)
				}
				receipt.Rewards = append(receipt.Rewards, row)
			}
			receipt.Updates = inventory.ChangedItemRows(before, bag)
			state, err := inventory.SaveBag(current.State, bag)
			if err != nil {
				return nil, nil, err
			}
			outcome, err := json.Marshal(receipt)
			return state, outcome, err
		})
	if err != nil {
		return nil, err
	}
	saved.WireID = w.role.WireID
	w.role = saved
	if !applied {
		// A delayed retry may arrive after the awarded title or coin has
		// moved. Do not replay stale slot mutations in the native ACK.
		bag, err := inventory.ReadBag(saved.State)
		if err != nil {
			return nil, err
		}
		blob, err := protocol.InventoryRestore(bag.Rows(), bag.Expansion)
		if err != nil {
			return nil, err
		}
		return []outboundPacket{
			{"title_vending_retry", 1, protocol.TitleVendingCommand, protocol.TitleVendingSuccess(0xffff, 0, nil)},
			{"title_vending_inventory", 0, 13, blob},
		}, nil
	}
	blob, err := protocol.InventoryUpdate(receipt.Updates)
	if err != nil {
		return nil, err
	}
	return []outboundPacket{
		{"title_vending_result", 1, protocol.TitleVendingCommand, protocol.TitleVendingSuccess(slot, receipt.Remaining, receipt.Rewards)},
		{"title_vending_inventory", 0, 14, blob},
	}, nil
}
