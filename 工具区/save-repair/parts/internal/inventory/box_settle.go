package inventory

import (
	"dfolan/internal/game/protocol"

	"fmt"
	"math"

	"strconv"
	"time"
)

// settleBoxRewardBag 补齐旧奖励的零期限，并将源契约别名兑换为账号时长。
// 契约占位物品与效果必须由调用者在同一事务提交，不能只删物品再单独续期。
func (s *ItemService) settleBoxRewardBag(bag Bag, resolveContract ContractResolver) (Bag, []PremiumActivation, error) {
	if s.Boxes == nil {
		return bag, nil, nil
	}
	var premiums []PremiumActivation
	items := make([]BagItem, 0, len(bag.Items))
	for _, row := range bag.Items {
		if _, ok := s.Boxes.Rewards[strconv.FormatUint(uint64(row.Template), 10)]; !ok {
			items = append(items, row)
			continue
		}
		if contract, ok := resolveContract(row.Template); ok && row.Amount > 0 && !protocol.StoredItemExpired(row.ExpireTime, time.Now().Unix()) {
			if contract.DurationSecond <= 0 || int64(row.Amount) > math.MaxInt64/contract.DurationSecond {
				return bag, nil, fmt.Errorf("土罐契约时长溢出：%d", row.Template)
			}
			premiums = append(premiums, PremiumActivation{Type: contract.Type, DurationSecond: contract.DurationSecond * int64(row.Amount)})
			continue
		}
		if row.ExpireTime == 0 {
			row.ExpireTime = protocol.MaxItemPeriod
		}
		items = append(items, row)
	}
	bag.Items = items
	return bag, premiums, nil
}
