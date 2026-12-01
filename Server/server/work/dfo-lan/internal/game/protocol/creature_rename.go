package protocol

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

const CreatureRenameCommand uint16 = 100
const CreatureRenameNotification uint16 = 101

// DecodeCreatureRename follows the native popup's u16 slot, u8 list,
// u32 byte length and encoded name. The actor is the selected character.
func DecodeCreatureRename(p []byte) (uint16, string, error) {
	if len(p) < 7 || p[2] != 7 {
		return 0, "", fmt.Errorf("invalid creature rename request")
	}
	name, _, err := parseName(p[3:])
	if err != nil || len(name) >= 20 {
		return 0, "", fmt.Errorf("invalid creature name length")
	}

	return binary.LittleEndian.Uint16(p), name, nil
}

// LimitCreatureName keeps the native dstr field within its byte bound.
func LimitCreatureName(name string, maxBytes int) string {
	if len(name) <= maxBytes {
		return name
	}
	for maxBytes > 0 && !utf8.RuneStart(name[maxBytes]) {
		maxBytes--
	}
	return name[:maxBytes]
}

func CreatureRenameNotice(actor uint16, name string) []byte {
	return addName(add16(nil, actor), LimitCreatureName(name, 19))
}
