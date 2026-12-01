package quest

import (
	"crypto/sha256"
	"dfolan/internal/catalog"
	"encoding/binary"
	"fmt"
)

const APCHuntPrefix = "apc-hunt-remaining-v1:"

// Category 2 is the aicharacter namespace. Positive identifiers that collide
// with passiveobject/monster indices still require a real owned hostile APC.
func apcHunt(d catalog.QuestDefinition) (dungeon, template, count uint32, model string, ok bool) {
	c := d.ObjectiveCells
	if len(d.Pending) != 0 || d.Kind != "[hunt enemy]" || len(c) != 5 {
		return
	}
	var fingerprint []byte
	for _, v := range c {
		if v.Type != 0 {
			return
		}
		fingerprint = binary.LittleEndian.AppendUint32(fingerprint, uint32(v.Value))
	}
	if c[0].Value <= 0 || c[1].Value != -1 || c[2].Value <= 0 || c[3].Value != 2 || c[4].Value <= 0 {
		return
	}
	hash := sha256.Sum256(fingerprint)
	return uint32(c[0].Value), uint32(c[2].Value), uint32(c[4].Value), fmt.Sprintf("%s%x", APCHuntPrefix, hash), true
}
