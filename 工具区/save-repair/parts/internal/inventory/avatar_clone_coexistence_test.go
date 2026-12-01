package inventory

import (
	"bytes"

	"dfolan/internal/game/protocol"
	"encoding/binary"
	"encoding/json"
	"reflect"

	"testing"
)

func TestNativeCloneLegacyMigrationLosslessAtomicAndIdempotent(t *testing.T) {
	s, role := avatarCloneFixture(t)
	record := make([]byte, protocol.CurrentItemRecordSize)
	for i := range record {
		record[i] = byte(i)
	}
	binary.LittleEndian.PutUint32(record[2:], 517562678)
	look := BagEquipment{Slot: 1, Template: 517562678, Group: 1, Record: record, AvatarOptions: []byte{1, 2, 3}, AvatarSockets: []byte{4, 5, 6}, Period: 123, Refine: 3, Durability: 29}
	old := Bag{Version: "ordinary-bag-v1", Worn: []BagEquipment{{Slot: 1, Template: 517560000}, look}, Special: map[byte][]BagEquipment{1: {{Slot: 0, Template: 517562666}}}}
	snapshot, _ := json.Marshal(old)
	migrated, changed, err := s.NormalizeCloneAvatars(old)
	if err != nil || !changed {
		t.Fatalf("migration: %t %v", changed, err)
	}
	unchanged, _ := json.Marshal(old)
	if !bytes.Equal(snapshot, unchanged) {
		t.Fatal("migration mutated its input")
	}
	want := look
	want.Group = 0
	if len(migrated.Worn) != 1 || migrated.Worn[0].CloneSource.Slot != 1 || !reflect.DeepEqual(findAvatar(migrated, 1), want) {
		t.Fatal("migration lost instance bytes or overwrote occupied slot")
	}
	again, changed, err := s.NormalizeCloneAvatars(migrated)
	if err != nil || changed || !reflect.DeepEqual(migrated, again) {
		t.Fatal("migration not idempotent")
	}
	role.State = json.RawMessage(`{"level":10,"advancement":0,"future":{"keep":true},"inventory":{"version":"ordinary-bag-v1","future_inventory":{"keep":true},"weapon_skin":123}}`)
	migrated.WeaponSkin = 0
	raw, err := SaveBag(role.State, migrated)
	if err != nil || !bytes.Contains(raw, []byte(`"future_inventory":{"keep":true}`)) || !bytes.Contains(raw, []byte(`"future":{"keep":true}`)) || bytes.Contains(raw, []byte(`"weapon_skin"`)) {
		t.Fatal("migration lost unknown fields or resurrected a cleared known field")
	}
	// Capacity pressure is a refusal, never a destructive partial migration.
	full := old
	full.Special = copySpecialEquipment(old.Special)
	for slot := uint16(1); slot < protocol.AvatarInventorySlots(0); slot++ {
		full.Special[1] = append(full.Special[1], BagEquipment{Slot: slot, Template: 517562666})
	}
	before, _ := json.Marshal(full)
	result, changed, err := s.NormalizeCloneAvatars(full)
	after, _ := json.Marshal(result)
	if err == nil || changed || !bytes.Equal(before, after) {
		t.Fatal("full bag migration was not refused atomically")
	}
	bad := old
	bad.Worn = append([]BagEquipment(nil), old.Worn...)
	bad.Worn[1].Template = 517560001
	if _, _, err := s.NormalizeCloneAvatars(bad); err == nil {
		t.Fatal("migration accepted Clone as ordinary source")
	}
}
