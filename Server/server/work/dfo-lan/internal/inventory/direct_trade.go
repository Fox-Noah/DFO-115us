package inventory

import (
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"fmt"
	"math"
)

// DirectTradeOffer contains the inventory positions accepted by both parties.
type DirectTradeOffer struct {
	Gold  uint32
	Items []protocol.MailSendItem
}

// ExchangeDirectTrade moves complete instances using the existing transfer
// and bag placement rules. Call it on the latest snapshots under both locks.
func ExchangeDirectTrade(states [2]json.RawMessage, offers [2]DirectTradeOffer, c catalog.LootCatalog, rules BagRules,
	equipment *EquipmentCatalog) (next [2]json.RawMessage, err error) {
	var bags [2]Bag
	var outgoing [2][]MailItem
	for i := range states {
		bags[i], err = ReadBag(states[i])
		if err != nil {
			return next, err
		}
		offer := offers[i]
		if bags[i].Gold < offer.Gold {
			return next, fmt.Errorf("交易金币不足")
		}
		bags[i].Gold -= offer.Gold
		seen := make(map[[2]uint16]bool, len(offer.Items))
		for _, item := range offer.Items {
			slot := [2]uint16{uint16(item.List), item.Slot}
			if seen[slot] {
				return next, fmt.Errorf("交易物品槽位重复")
			}
			seen[slot] = true
			var asset MailItem
			bags[i], asset, err = bags[i].TakeMailItem(c, equipment, item)
			if err != nil {
				return next, err
			}
			outgoing[i] = append(outgoing[i], asset)
		}
	}

	// Withdraw both offers first so either player's outgoing rows can free
	// the space used by their incoming rows.
	for i := range bags {
		other := 1 - i
		if uint64(bags[i].Gold)+uint64(offers[other].Gold) > math.MaxUint32 {
			return next, fmt.Errorf("交易后金币超过背包上限")
		}
		bags[i].Gold += offers[other].Gold
		for _, asset := range outgoing[other] {
			bags[i], err = bags[i].AddMailItem(c, rules, equipment, asset)
			if err != nil {
				return next, err
			}
		}
		next[i], err = SaveBag(states[i], bags[i])
		if err != nil {
			return next, err
		}
	}
	return next, nil
}
