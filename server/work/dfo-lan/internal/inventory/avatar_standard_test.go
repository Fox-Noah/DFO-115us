package inventory

import (
	"bytes"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"encoding/json"
	"reflect"
	"testing"
)

func standardTestDefinition(id uint32, kind string, sockets ...string) EquipmentDefinition {
	d := EquipmentDefinition{ID: id, Fields: map[string][]pvf.Token{
		"[equipment type]": {{Type: 6, Text: kind}},
		"[grade]":          {{Type: 0, Value: 3}}, "[rarity]": {{Type: 0, Value: 2}},
	}}
	if ordinary, _ := avatarStandardKind(kind); ordinary {
		d.Fields["[part set index]"] = []pvf.Token{{Type: 0, Value: 3}}
		d.Fields["[ability case index]"] = []pvf.Token{{Type: 0, Value: 50}}
	}
	for _, socket := range sockets {
		d.Fields["[emblem socket default]"] = append(d.Fields["[emblem socket default]"], pvf.Token{Type: 6, Text: socket})
	}
	return d
}

func standardTestOptions(ids ...uint32) []byte {
	b := make([]byte, 30)
	for i, id := range ids {
		binary.LittleEndian.PutUint16(b[i*6:], 65535)
		binary.LittleEndian.PutUint32(b[i*6+2:], id)
	}
	return b
}

func TestAvatarStandardKeepsLegalChoiceAndCompatibleEmblems(t *testing.T) {
	d := standardTestDefinition(100, "[coat avatar]", "[S socket]", "[C socket]", "[C socket]")
	c := &EquipmentCatalog{index: map[uint32]EquipmentDefinition{100: d}}
	s := &AvatarStandardizer{Equipment: c, AbilityCases: map[int32]map[uint16]string{50: {0: "", 7: "[swordman]"}}, Emblems: &EmblemInlayRules{Masks: map[uint32]uint16{301: 4, 302: 16, 303: 4, 304: 4}}}
	record := make([]byte, protocol.CurrentItemRecordSize)
	binary.LittleEndian.PutUint32(record[2:], 100)
	record[41] = 93 // an unrelated instance byte
	binary.LittleEndian.PutUint32(record[56:], 123456)
	old := BagEquipment{Slot: 9, Template: 100, Durability: 7, Period: 99, Record: record, AvatarOptions: standardTestOptions(301, 302, 303, 304, 999), AvatarSockets: []byte{1, 2, 3, 4}, CloneSource: &CloneAvatarSource{Slot: 6, Template: 888}, ExtraFields: map[string]json.RawMessage{"private": json.RawMessage(`{"x":1}`)}}
	next, refunds, changed, err := s.Normalize(old)
	if err != nil || !changed || next.Durability != 7 || next.Period != 0 || next.AvatarSockets != nil || next.AvatarStandardVersion != 1 {
		t.Fatalf("normalization %+v refunds %v changed %v: %v", next, refunds, changed, err)
	}
	if !reflect.DeepEqual(refunds, []uint32{304, 999}) {
		t.Fatalf("overflow/unknown material not returned exactly: %v", refunds)
	}
	for i, want := range []uint32{302, 301, 303} {
		if got := binary.LittleEndian.Uint32(next.AvatarOptions[i*6+2:]); got != want {
			t.Fatalf("compatible emblem %d = %d want %d", i, got, want)
		}
	}
	if next.Record[41] != 93 || binary.LittleEndian.Uint16(next.Record[11:]) != 7 || binary.LittleEndian.Uint32(next.Record[56:]) != 0 || !reflect.DeepEqual(next.CloneSource, old.CloneSource) || !reflect.DeepEqual(next.ExtraFields, old.ExtraFields) {
		t.Fatal("instance-private values lost")
	}
	if !bytes.Equal(record, old.Record) || binary.LittleEndian.Uint32(old.AvatarOptions[2:]) != 301 {
		t.Fatal("input instance mutated")
	}
	if again, refunds, changed, err := s.Normalize(next); err != nil || changed || len(refunds) != 0 || !reflect.DeepEqual(again, next) {
		t.Fatal("normalization was not idempotent", changed, refunds, err)
	}
	old.Durability = 9
	if next, _, _, err := s.Normalize(old); err != nil || next.Durability != 0 {
		t.Fatal("illegal option did not become unselected", next.Durability, err)
	}
}

func TestAvatarStandardSpecialAndSourceExclusions(t *testing.T) {
	for _, kind := range []string{"[skin avatar]", "[weapon avatar]", "[aurora avatar]"} {
		d := standardTestDefinition(100, kind)
		s := &AvatarStandardizer{Equipment: &EquipmentCatalog{index: map[uint32]EquipmentDefinition{100: d}}}
		old := BagEquipment{Slot: 2, Template: 100, Durability: 72, Period: 20, AvatarOptions: standardTestOptions(301, 302), AvatarSockets: []byte{3, 4}}
		next, refunds, changed, err := s.Normalize(old)
		if err != nil || !changed || next.Durability != 0 || next.Period != 0 || len(next.AvatarOptions) != 0 || len(next.AvatarSockets) != 0 || !reflect.DeepEqual(refunds, []uint32{301, 302}) {
			t.Fatal(kind, next, refunds, changed, err)
		}
		d.Fields["[rarity]"][0].Value = 0 // excluded bare/default visual
		if next, refunds, changed, err := s.Normalize(old); err != nil || changed || len(refunds) > 0 || !reflect.DeepEqual(next, old) {
			t.Fatal("excluded source changed", kind, err)
		}
	}
}

func TestAvatarStandardRejectsMalformedOwnedEmblemsWithoutLoss(t *testing.T) {
	d := standardTestDefinition(100, "[skin avatar]")
	s := &AvatarStandardizer{Equipment: &EquipmentCatalog{index: map[uint32]EquipmentDefinition{100: d}}}
	for _, n := range []int{1, 7, 36} {
		old := BagEquipment{Template: 100, AvatarOptions: make([]byte, n)}
		if _, _, _, err := s.Normalize(old); err == nil {
			t.Fatal("malformed embedded assets erased", n)
		}
	}
}
