package inventory

import (
	"math/rand"
	"time"
)

const TitleFragmentID uint32 = 199990120

// Native rarity order is not numeric quality order: epic=4, chronicle=5,
// legendary=6. Titles use their own reward instead of the equipment tables.
func titleFragmentCount(rarity int32, rng *rand.Rand) uint32 {
	low, high := 1, 2
	switch rarity {
	case 2:
		low, high = 1, 3
	case 3, 5:
		low, high = 2, 4
	case 4, 6:
		low, high = 3, 5
	case 7, 8:
		low, high = 4, 5
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	return uint32(low + rng.Intn(high-low+1))
}
