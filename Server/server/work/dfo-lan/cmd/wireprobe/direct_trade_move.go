package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"time"

	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
)

func (client *gameConnection) directTradeMove(move protocol.ItemMoveRequest) dispatchAction {
	w := client.worldState
	refuse := func(err error) dispatchAction {
		client.event(map[string]any{"kind": "direct_trade_move_refused", "error": err.Error()})
		if client.output.send(1, 19, protocol.ItemMoveRefused(move, inventory.MoveRefusalCode(err))) != nil {
			return dispatchClose
		}
		return dispatchHandled
	}
	session := client.directTrades.session(w.role.ID)
	if session == nil || w.loot == nil {
		return refuse(fmt.Errorf("交易会话不可用"))
	}
	session.wireMu.Lock()
	defer session.wireMu.Unlock()
	peer := client.tradePeer(session, w.role.ID)
	if peer == nil {
		return refuse(fmt.Errorf("对方已离开交易区域"))
	}
	item := protocol.MailSendItem{List: move.SourceList, Slot: move.SourceSlot, Template: move.SourceItem, Amount: move.Count}
	withdraw := move.SourceList == protocol.DirectTradeContainer
	gold := move.SourceSlot == 0 && move.SourceItem == 0 &&
		((move.SourceList == 0 && move.DestinationList == protocol.DirectTradeContainer) ||
			(withdraw && move.DestinationList == 0))
	var row [protocol.CurrentItemRecordSize]byte
	var equipment bool
	var fingerprint [sha256.Size]byte
	if withdraw {
		if move.DestinationList != 0 {
			return refuse(fmt.Errorf("交易物品只能退回普通背包"))
		}
		binary.LittleEndian.PutUint32(row[2:], ^uint32(0))
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		role, err := w.store.AdminCharacter(ctx, w.role.ID)
		if err != nil {
			return refuse(err)
		}
		bag, err := inventory.ReadBag(role.State)
		if err != nil {
			return refuse(err)
		}
		if gold {
			if move.Count > bag.Gold {
				return refuse(fmt.Errorf("交易金币不足"))
			}
			row = protocol.OrdinaryItem(0, 0, move.Count)
		} else {
			_, asset, err := bag.TakeMailItem(w.loot.Catalog, w.loot.Equipment, item)
			if err != nil {
				return refuse(err)
			}
			row, err = asset.Row()
			if err != nil {
				return refuse(err)
			}
			equipment = asset.Equipment != nil
			fingerprint, err = inventory.DirectTradeAssetFingerprint(asset)
			if err != nil {
				return refuse(err)
			}
		}
	}
	var slot uint16
	var err error
	if gold {
		amount := move.Count
		if withdraw {
			amount = 0
			row = protocol.OrdinaryItem(0, 0, 0)
		}
		err = session.setOfferGold(w.role.ID, amount)
	} else {
		slot, err = session.setOfferSlot(w.role.ID, move.SourceSlot, item, fingerprint, withdraw)
	}
	if err != nil {
		return refuse(err)
	}
	if !withdraw {
		move.DestinationSlot = slot
	}
	binary.LittleEndian.PutUint16(row[:], slot)
	notice := row[:]
	if equipment {
		notice = binary.LittleEndian.AppendUint32(notice, 0)
	}
	if err := client.output.send(1, 19, protocol.ItemMoveSuccess(move, move.Count)); err != nil {
		if session.cancel(w.role.ID) {
			client.directTrades.remove(session)
			client.directTradeCancelNotices(w.peer, peer)
		}
		return dispatchClose
	}
	if err := peer.send(0, 15, notice); err != nil {
		if session.cancel(w.role.ID) {
			client.directTrades.remove(session)
			client.directTradeCancelNotices(w.peer, peer)
		}
	} else {
		client.event(map[string]any{"kind": "direct_trade_offer_sent", "actor": w.peer.actorID,
			"target_actor": peer.actorID, "slot": slot, "template": item.Template,
			"quantity": move.Count, "withdraw": withdraw, "bytes": len(notice)})
	}
	return dispatchHandled
}
