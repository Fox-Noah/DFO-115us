package inventory

import (
	"crypto/rand"
	"fmt"
	"math/big"

	"dfolan/internal/game/protocol"
)

// Each configured slot holds a native mythic option rank. Existing items are
// never rerolled through this table; only genuinely new instances use it.
var mythicRankProfiles = map[uint32][]uint8{
	100060773: {10, 10, 10},
}

const mythicRankRecordOffset = 0x67

func initializeNewMythicRanks(item BagEquipment) (BagEquipment, error) {
	limits, registered := mythicRankProfiles[item.Template]
	if !registered {
		return item, nil
	}
	if len(item.Record) != 0 && len(item.Record) != protocol.CurrentItemRecordSize {
		return item, fmt.Errorf("invalid equipment instance record")
	}
	row := EquipmentRow(item)
	for slot, maximum := range limits {
		if row[mythicRankRecordOffset+slot] != 0 {
			continue
		}
		value, err := rand.Int(rand.Reader, big.NewInt(int64(maximum)))
		if err != nil {
			return item, err
		}
		row[mythicRankRecordOffset+slot] = byte(value.Int64() + 1)
	}
	item.Record = append([]byte(nil), row[:]...)
	return item, nil
}

// PrepareNewEquipment is for a genuinely new physical instance. Consumers of
// an existing drop, mail attachment, vault entry or save retain that instance.
func PrepareNewEquipment(item BagEquipment, owners ...CustomOptionOwner) (BagEquipment, error) {
	item, err := PrepareCustomEquipment(item, owners...)
	if err != nil {
		return item, err
	}
	return initializeNewMythicRanks(item)
}

func (c *EquipmentCatalog) prepareNewEquipment(item BagEquipment, owner CustomOptionOwner) (BagEquipment, error) {
	item, err := c.prepareCustomEquipment(item, owner)
	if err != nil {
		return item, err
	}
	return initializeNewMythicRanks(item)
}
