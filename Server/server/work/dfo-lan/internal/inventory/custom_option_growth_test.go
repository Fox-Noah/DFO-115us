package inventory

import (
	"bytes"
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func growthFixture() *CustomOptionCatalog {
	c := &CustomOptionCatalog{Policies: map[uint16]CustomOptionPolicy{}, Groups: map[int32][]CustomOptionChoice{}}
	g := &CustomOptionGrowth{Thresholds: []uint16{0, 100, 250, 450, 700, 1000, 1400, 1900, 2500, 3200, 4000, 5000, 6200, 7600, 9200},
		ByFamily: map[string][]uint16{}, LevelByID: map[uint16]int{}, ClearExperience: 40, DifficultyExperience: 10}
	for family, name := range []string{"white", "yellow", "skill", "shield"} {
		for level := 1; level <= 15; level++ {
			id := uint16(10000 + family*15 + level - 1)
			c.Policies[id] = CustomOptionPolicy{Job: "all", Family: name, Growtypes: 255}
			g.ByFamily[name] = append(g.ByFamily[name], id)
			g.LevelByID[id] = level
		}
		c.Groups[1] = append(c.Groups[1], CustomOptionChoice{g.ByFamily[name][0], 100})
	}
	c.Growth = g
	return c
}

func TestCustomGrowthLegacyAnchorsAndIndependentProgress(t *testing.T) {
	c, _ := customFixture(4)
	options := growthFixture()
	row := protocol.OrdinaryItem(12, 100, 0)
	levels := []int{1, 8, 15, 8}
	for slot, level := range levels {
		binary.LittleEndian.PutUint16(row[CustomOptionOffset+slot*2:], uint16(10000+slot*15+level-1))
	}
	row[60], row[61] = 17, 23 // retired seal bytes are cleared before custom growth
	item := BagEquipment{Slot: 12, Template: 100, Durability: 40, Record: row[:], CustomOptionsVersion: 1, CustomOptionsTemplate: 100}
	migrated, err := c.WithCustomOptions(options, item)
	if err != nil {
		t.Fatal(err)
	}
	for slot, level := range levels {
		if migrated.CustomOptionExperience[slot] != options.Growth.Thresholds[level-1] {
			t.Fatal("legacy strength was not preserved")
		}
	}
	before := append([]byte(nil), migrated.Record...)
	next, gain, err := options.Growth.Award(migrated, options.Policies, 130)
	if err != nil || gain != 390 {
		t.Fatalf("award=%d err=%v", gain, err)
	}
	nextRow := EquipmentRow(next)
	if nextRow[60] != 0 || nextRow[61] != 0 || binary.LittleEndian.Uint16(nextRow[127:]) != 10001 ||
		binary.LittleEndian.Uint16(nextRow[140:]) != 30 || binary.LittleEndian.Uint16(nextRow[144:]) != 0 {
		t.Fatal("effect ID, independent progress, cap or magic-seal bytes incorrect")
	}
	if !bytes.Equal(before, migrated.Record) || item.CustomOptionExperience != nil {
		t.Fatal("award mutated its input")
	}
	data, err := json.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	var restored BagEquipment
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored.Record, next.Record) || restored.CustomOptionExperience[0] != 130 {
		t.Fatal("relogin lost growth")
	}
	again, err := c.WithCustomOptions(options, restored)
	if err != nil || !bytes.Equal(again.Record, next.Record) {
		t.Fatal("reading a grown variant rerolled it")
	}
	maximum, gain, err := options.Growth.Award(next, options.Policies, 1<<20)
	if err != nil || gain == 0 {
		t.Fatal(err)
	}
	capped, gain, err := options.Growth.Award(maximum, options.Policies, 1<<20)
	if err != nil || gain != 0 || !bytes.Equal(capped.Record, maximum.Record) {
		t.Fatal("level15 did not stop growing")
	}
	for slot := 0; slot < 4; slot++ {
		if capped.CustomOptionExperience[slot] != 9200 || options.Growth.LevelByID[binary.LittleEndian.Uint16(capped.Record[127+slot*2:])] != 15 {
			t.Fatal("cap changed family or failed to choose its actual level15 effect")
		}
	}
}

func TestCustomGrowthOnlyWornEquipmentAndDifficultyAward(t *testing.T) {
	options := growthFixture()
	SetCustomGrowthSource(options)
	defer SetCustomGrowthSource(nil)
	row := protocol.OrdinaryItem(12, 100, 0)
	binary.LittleEndian.PutUint16(row[127:], 10000)
	item := BagEquipment{Slot: 12, Template: 100, Durability: 40, Record: row[:], CustomOptionsVersion: 2, CustomOptionsTemplate: 100}
	bagItem := item
	bagItem.Slot = 9
	legacy := item
	legacy.Slot = 13
	legacyRow := protocol.OrdinaryItem(13, 100, 0)
	legacy.Record = legacyRow[:]
	binary.LittleEndian.PutUint16(legacy.Record[CustomOptionOffset:], 49574)
	legacy.CustomOptionExperience = []uint16{17, 0, 0, 0}
	state, err := SaveBag(json.RawMessage("{\"future_field\":77}"), Bag{Version: "ordinary-bag-v1", Worn: []BagEquipment{legacy, item}, Equipment: []BagEquipment{bagItem}})
	if err != nil {
		t.Fatal(err)
	}
	state, gain, err := AwardEquippedCustomOptionExperience(state, 3)
	if err != nil || gain != 3 {
		t.Fatalf("gain=%d err=%v", gain, err)
	}
	bag, err := ReadBag(state)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bag.Worn[0].Record, legacy.Record) || bag.Worn[0].CustomOptionExperience[0] != 17 ||
		bag.Worn[0].CustomOptionGrowthVersion != legacy.CustomOptionGrowthVersion {
		t.Fatal("unregistered option changed")
	}
	if bag.Worn[1].CustomOptionExperience[0] != 3 || len(bag.Equipment[0].CustomOptionExperience) != 0 ||
		!bytes.Contains(state, []byte("\"future_field\":77")) {
		t.Fatal("unworn gear or unrelated state changed")
	}
}
