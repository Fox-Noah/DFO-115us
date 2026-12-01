package quest

import (
	"crypto/sha256"
	"dfolan/internal/catalog"
	"encoding/json"
	"fmt"
)

const PhysicalMonsterWildcardPrefix = "source-physical-monster-wildcard-v1:"

// The scoped source's -5 form counts all physical hostile monsters in its
// dungeon. Source3462's count53 matches all53 combat rows of its eight-map
// maze. Other negative selectors and APCs retain their separate consumers.
func physicalMonsterWildcard(d catalog.QuestDefinition) (dungeon, count uint32, model string, ok bool) {
	c := d.ObjectiveCells
	if len(d.Pending) != 0 || d.Kind != "[hunt monster]" || len(c) != 4 {
		return
	}
	for _, v := range c {
		if v.Type != 0 {
			return
		}
	}
	if c[0].Value <= 0 || c[1].Value != -1 || c[2].Value != -5 || c[3].Value <= 0 {
		return
	}
	raw, _ := json.Marshal([]int32{c[0].Value, c[1].Value, c[2].Value, c[3].Value})
	return uint32(c[0].Value), uint32(c[3].Value), fmt.Sprintf("%s%x", PhysicalMonsterWildcardPrefix, sha256.Sum256(raw)), true
}
