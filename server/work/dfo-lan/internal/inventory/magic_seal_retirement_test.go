package inventory

import (
	"bytes"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"testing"
)

func TestDisabledMagicSealCleanupPreservesEveryOtherInstanceByte(t *testing.T) {
	for _, rarity := range []int32{2, 3, 4, 6, 7, 8} {
		c, options := customFixture(rarity)
		for _, prepared := range []bool{false, true} {
			raw := protocol.OrdinaryItem(9, 100, 0)
			for n := range raw {
				raw[n] = byte(n)
			}
			item := BagEquipment{Slot: 9, Template: 100, Durability: 40, Record: raw[:],
				CustomOptionsVersion: customOptionsVersion, CustomOptionsTemplate: 100,
				CustomOptionExperience: []uint16{123, 234, 345, 456}}
			catalog := options
			if !prepared {
				catalog = nil
			}
			got, err := c.WithCustomOptions(catalog, item)
			if err != nil {
				t.Fatal(err)
			}
			for n, value := range got.Record {
				want := raw[n]
				if n >= RandomOptionCountOffset && n < RandomOptionBlockEnd {
					want = 0
				}
				if value != want {
					t.Fatalf("rarity %d byte %d = %d want %d", rarity, n, value, want)
				}
			}
			if !bytes.Equal(item.Record, raw[:]) || got.CustomOptionExperience[0] != 123 {
				t.Fatal("cleanup changed source memory or custom growth")
			}
			second, err := c.WithCustomOptions(catalog, got)
			if err != nil || !bytes.Equal(second.Record, got.Record) {
				t.Fatal("cleanup not idempotent")
			}
		}
	}
}

func TestRetiredCustomFamilyKeepsSavedLevelWhenNoLongerInDropPool(t *testing.T) {
	c, _ := customFixture(4)
	options := growthFixture()
	options.Groups[1] = options.Groups[1][1:]
	raw := protocol.OrdinaryItem(12, 100, 0)
	for slot := 0; slot < 4; slot++ {
		binary.LittleEndian.PutUint16(raw[CustomOptionOffset+slot*2:], uint16(10000+slot*15+7))
	}
	item := BagEquipment{Template: 100, Record: raw[:], CustomOptionsVersion: 1, CustomOptionsTemplate: 100}
	got, err := c.WithCustomOptions(options, item)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw[CustomOptionOffset:CustomOptionOffset+8], got.Record[CustomOptionOffset:CustomOptionOffset+8]) {
		t.Fatal("retired saved family or another saved level was rerolled")
	}
	for _, experience := range got.CustomOptionExperience {
		if experience != options.Growth.Thresholds[7] {
			t.Fatal("legacy growth level changed")
		}
	}
}

func TestEnabledMagicSealAndNonCombatContainersKeepTheirOwnFields(t *testing.T) {
	c, options := customFixture(4)
	d := c.index[100]
	raw := protocol.OrdinaryItem(1, 100, 0)
	raw[RandomOptionCountOffset] = 3
	item := BagEquipment{Template: 100, Record: raw[:], CustomOptionsVersion: customOptionsVersion, CustomOptionsTemplate: 100}
	for _, kind := range []string{"[weapon]", "[avatar]"} {
		d.Fields["[equipment type]"] = []pvf.Token{{Type: 6, Text: kind}}
		d.Fields["[random option]"] = []pvf.Token{{Type: 0, Value: 1}}
		if kind == "[avatar]" {
			d.Fields["[random option]"][0].Value = 0
		}
		c.index[100] = d
		got, err := c.WithCustomOptions(options, item)
		if err != nil || !bytes.Equal(got.Record, item.Record) {
			t.Fatal("unrelated instance modified")
		}
	}
}
