package main

import (
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"

	"github.com/stretchr/testify/require"
)

const standardClosetTemplate uint32 = 67100001

func standardClosetFixture(t *testing.T) (*inventory.AvatarStandardizer, inventory.BagEquipment) {
	t.Helper()
	version := strings.Repeat("a", 64)
	catalog, err := inventory.NewEquipmentCatalog(inventory.EquipmentCatalog{
		Source: pvf.ArchiveSnapshot{Checksum: version},
		Rows: []inventory.EquipmentDefinition{{
			ID: standardClosetTemplate, Path: "skin.equ", SHA256: version,
			Fields: map[string][]pvf.Token{
				"[equipment type]": {{Type: 6, Text: "[skin avatar]"}},
				"[grade]":          {{Type: 0, Value: 3}},
				"[rarity]":         {{Type: 0, Value: 2}},
			},
		}},
	}, version)
	require.NoError(t, err)
	record := make([]byte, protocol.CurrentItemRecordSize)
	binary.LittleEndian.PutUint32(record[2:], standardClosetTemplate)
	binary.LittleEndian.PutUint16(record[11:], 77)
	binary.LittleEndian.PutUint32(record[56:], 12345)
	record[85] = 1 // Unrelated instance metadata must survive the normalization.
	options := make([]byte, 12)
	binary.LittleEndian.PutUint16(options, 2)
	binary.LittleEndian.PutUint32(options[2:], 42001)
	binary.LittleEndian.PutUint16(options[6:], 4)
	binary.LittleEndian.PutUint32(options[8:], 42002)
	row := inventory.BagEquipment{
		Slot: 41, Template: standardClosetTemplate, Durability: 77, Period: 12345,
		Record: record, AvatarOptions: options, AvatarSockets: []byte{2, 4},
		ExtraFields: map[string]json.RawMessage{"private_dye": json.RawMessage(`{"color":17}`)},
	}
	return &inventory.AvatarStandardizer{Equipment: catalog}, row
}

func standardClosetState(t *testing.T, ledger avatarClosetLedger, backing avatarClosetBacking,
	rows []inventory.BagEquipment) json.RawMessage {
	t.Helper()
	state, err := inventory.SaveBag(json.RawMessage(`{"level":18,"future":{"keep":[1,2]},"quest":{"id":17}}`), inventory.Bag{
		Version: "ordinary-bag-v1", Gold: 37,
		Special: map[byte][]inventory.BagEquipment{1: rows},
	})
	require.NoError(t, err)
	state, err = writeAvatarClosetLedger(state, ledger)
	require.NoError(t, err)
	state, err = writeAvatarClosetBacking(state, backing)
	require.NoError(t, err)
	return state
}
