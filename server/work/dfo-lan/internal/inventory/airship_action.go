package inventory

import (
	"dfolan/internal/game/protocol"
	"fmt"
	"time"
)

// AirshipActionOwnedItem checks the current locked bag, not the session's
// stale bag or a template claimed by the client. Only the ordinary bag's
// server-owned container0 is supported here. The source item's action206 is
// unlimited waste; this read-only check neither consumes it nor proves use.
func AirshipActionOwnedItem(b Bag, r protocol.AirshipActionRequest, now time.Time) (BagItem, error) {
	var found BagItem
	if r.Container != 0 || now.IsZero() {
		return found, fmt.Errorf("unsupported airship item context")
	}
	count := 0
	for _, item := range b.Items {
		if item.Slot == r.Slot {
			found = item
			count++
		}
	}
	if count != 1 || found.Template != 10312154 || found.Amount == 0 {
		return BagItem{}, fmt.Errorf("airship item not owned in requested slot")
	}
	if found.ExpireTime != 0 && int64(found.ExpireTime) <= now.Unix() {
		return BagItem{}, fmt.Errorf("airship item expired")
	}
	return found, nil
}
