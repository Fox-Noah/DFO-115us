package inventory

import (
	"dfolan/internal/game/protocol"
	"fmt"
	"math"
	"math/rand"
)

func (c *RandomOptionCatalog) changeCost(level int32, rng *rand.Rand) (uint32, error) {
	row, ok := c.modificationCosts[level]
	if !ok {
		return 0, fmt.Errorf("no option modification cost at level %d", level)
	}
	return uint32(row[0] + int32(rng.Int63n(int64(row[1])-int64(row[0])+1))), nil
}

// ChangeMagicSeal replaces exactly the selected affix, retaining the other
// two byte triples and all non-affix instance data. The normal Roll consumes
// the same PVF pools and quality rules; its count is irrelevant to a reroll.
func (b Bag) ChangeMagicSeal(ec *EquipmentCatalog, rc *RandomOptionCatalog, r protocol.MagicSealChangeRequest, rng *rand.Rand) (Bag, [protocol.CurrentItemRecordSize]byte, uint32, error) {
	var zero [protocol.CurrentItemRecordSize]byte
	items := b.Equipment
	if r.Space == 3 {
		items = b.Worn
	}
	if r.Space != 0 && r.Space != 3 {
		return b, zero, 0, fmt.Errorf("invalid magic seal inventory space")
	}
	index := -1
	for i, item := range items {
		if item.Slot == r.Slot {
			index = i
			break
		}
	}
	if index < 0 || ec == nil || rc == nil || rng == nil {
		return b, zero, 0, fmt.Errorf("missing magic seal equipment or catalog")
	}
	row := EquipmentRow(items[index])
	count := row[RandomOptionCountOffset]
	if count < 1 || count > 3 || r.Option >= count || row[RandomOptionSpecialOffset] != 0xff {
		return b, zero, 0, fmt.Errorf("equipment has no ordinary identified affix at index %d", r.Option)
	}
	def, err := ec.Definition(items[index].Template)
	if err != nil {
		return b, zero, 0, err
	}
	target, ok := magicSealTarget(def)
	if !ok {
		return b, zero, 0, fmt.Errorf("equipment cannot change magic seal")
	}
	cost, err := rc.changeCost(target.Level, rng)
	if err != nil {
		return b, zero, 0, err
	}
	if b.Gold < cost {
		return b, zero, 0, fmt.Errorf("insufficient gold: need %d, have %d", cost, b.Gold)
	}
	choice, ok := rc.groupChoices[randomOptionChoiceKey{target.Rarity, target.Group, int32(count)}]
	if !ok {
		return b, zero, 0, fmt.Errorf("missing magic seal pool")
	}
	typ := int32(row[RandomOptionTypeOffset])
	if typ < 1 || typ > 3 {
		return b, zero, 0, fmt.Errorf("invalid magic seal option type")
	}
	pool := rc.optionGroups[choice[typ-1]]
	var ids []int32
	var weights []int32
	for _, candidate := range pool {
		used := false
		for i := byte(0); i < count; i++ {
			if i != r.Option && row[RandomOptionIDOffset+int(i)] == byte(candidate[0]) {
				used = true
			}
		}
		if !used {
			ids = append(ids, candidate[0])
			weights = append(weights, candidate[1])
		}
	}
	selected, err := rc.weightedIndex(weights, rng)
	if err != nil {
		return b, zero, 0, err
	}
	bounds, ok := rc.differentWeights[[2]int32{target.Rarity, typ}]
	if !ok {
		return b, zero, 0, fmt.Errorf("missing magic seal quality bounds")
	}
	value, err := rc.rollValue(bounds[0], bounds[1], rng)
	if err != nil {
		return b, zero, 0, err
	}
	row[RandomOptionIDOffset+int(r.Option)] = byte(ids[selected])
	row[RandomOptionValueAOffset+int(r.Option)] = value
	row[RandomOptionValueBOffset+int(r.Option)] = value
	if b.MagicSealChangeSeq == math.MaxUint64 {
		return b, zero, 0, fmt.Errorf("magic seal sequence exhausted")
	}
	b.MagicSealChangeSeq++
	b.Gold -= cost
	items = append([]BagEquipment(nil), items...)
	items[index].Record = append([]byte(nil), row[:]...)
	if r.Space == 3 {
		b.Worn = items
	} else {
		b.Equipment = items
	}
	return b, row, cost, nil
}
