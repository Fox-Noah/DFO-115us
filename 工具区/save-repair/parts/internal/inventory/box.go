package inventory

import (
	"dfolan/internal/game/protocol"
	"encoding/json"

	"strconv"
	"time"
)

func (s *ItemService) NeedsBoxRewardRepair(role Role, resolveContract ContractResolver) (bool, error) {
	if s.Boxes == nil {
		return false, nil
	}
	bag, err := ReadBag(role.State)
	if err != nil {
		return false, err
	}
	needed := false
	for _, row := range bag.Items {
		if _, ok := s.Boxes.Rewards[strconv.FormatUint(uint64(row.Template), 10)]; ok {
			_, contract := resolveContract(row.Template)
			if row.ExpireTime == 0 || (contract && row.Amount > 0 && !protocol.StoredItemExpired(row.ExpireTime, time.Now().Unix())) {
				needed = true
				break
			}
		}
	}
	return needed, nil
}
func (s *ItemService) PrepareBoxRewardRepair(current Role, resolveContract ContractResolver) (json.RawMessage, json.RawMessage, []PremiumActivation, error) {
	bag, err := ReadBag(current.State)
	if err != nil {
		return nil, nil, nil, err
	}
	before, err := json.Marshal(bag.Items)
	if err != nil {
		return nil, nil, nil, err
	}
	bag, premiums, err := s.settleBoxRewardBag(bag, resolveContract)
	if err != nil {
		return nil, nil, nil, err
	}
	state, err := SaveBag(current.State, bag)
	if err != nil {
		return nil, nil, nil, err
	}
	outcome, err := json.Marshal(map[string]any{"previous_items": json.RawMessage(before), "items": bag.Items})
	return state, outcome, premiums, err
}
