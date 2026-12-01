package inventory

import (
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"math"
	"math/rand"
	"testing"
)

func sealRulesFixture(t *testing.T) (*RandomOptionCatalog, *EquipmentCatalog) {
	t.Helper()
	d := RandomOptionData{Model: "current115-randomoption-v1"}
	d.Source.Checksum = "fixture"
	d.ValueRatios = []struct {
		Low, High float32
		Weight    int32
	}{{0, .24, 4000}, {.25, .59, 3500}, {.60, .84, 2000}, {.85, 1, 500}}
	d.QuantityWeights = map[int32][][2]int32{2: {{1, 60}, {2, 30}, {3, 10}}, 3: {{1, 60}, {2, 30}, {3, 10}}}
	d.OptionGroups = map[int32][][2]int32{9000: {{15, 100}, {16, 100}, {17, 100}, {18, 100}, {41, 25}}}
	equipment := &EquipmentCatalog{index: map[uint32]EquipmentDefinition{}}
	for _, rarity := range []int32{0, 1, 2, 3, 4, 6, 7, 8} {
		for typ := int32(1); typ <= 3; typ++ {
			d.OptionQuantities = append(d.OptionQuantities, struct{ Rarity, OptionType, Level, Min, Max int32 }{rarity, typ, 13, 1, 3})
			d.DifferentWeights = append(d.DifferentWeights, struct{ Rarity, OptionType, Min, Max int32 }{rarity, typ, 0, 100})
		}
		for qty := int32(1); qty <= 3; qty++ {
			d.GroupChoices = append(d.GroupChoices, struct {
				Rarity   int32
				Group    string
				Quantity int32
				Groups   [3]int32
			}{rarity, "amulet", qty, [3]int32{9000, 9000, 9000}})
		}
		d.OptionTypeWeights = append(d.OptionTypeWeights, struct {
			Rarity, Level int32
			Weights       [3]int32
		}{rarity, 13, [3]int32{1, 1, 1}})
		d.BreakSealCosts = append(d.BreakSealCosts, struct{ Rarity, Level, Part, Cost int32 }{rarity, 13, 3, 100})
		id := uint32(100 + rarity)
		equipment.index[id] = EquipmentDefinition{ID: id, Fields: map[string][]pvf.Token{
			"[random option]": {{Type: 0, Value: 1}}, "[rarity]": {{Type: 0, Value: rarity}}, "[minimum level]": {{Type: 0, Value: 13}}, "[item group name]": {{Type: 6, Text: "amulet"}},
		}}
	}
	d.ModificationCosts = append(d.ModificationCosts, struct{ Level, Min, Max int32 }{13, 50000, 50000})
	c, err := NewRandomOptionCatalog(d, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	return c, equipment
}

func TestMagicSealCountsQualityAndAllRarities(t *testing.T) {
	c, ec := sealRulesFixture(t)
	rng := rand.New(rand.NewSource(41))
	var counts [4]int
	var tiers [4]int
	var scores [101]bool
	for id, def := range ec.index {
		for i := 0; i < 10000; i++ {
			r, err := c.Roll(def, rng)
			if err != nil {
				t.Fatalf("%d: %v", id, err)
			}
			counts[r.Count]++
			seen := map[byte]bool{}
			for j := 0; j < int(r.Count); j++ {
				o := r.Options[j]
				if seen[o.ID] || o.ValueA != o.ValueB || o.ValueA > 100 {
					t.Fatalf("invalid quality or duplicate: %+v", r)
				}
				seen[o.ID] = true
				scores[o.ValueA] = true
			}
			s := r.Options[0].ValueA
			switch {
			case s < 25:
				tiers[0]++
			case s < 60:
				tiers[1]++
			case s < 85:
				tiers[2]++
			default:
				tiers[3]++
			}
		}
	}
	for i, want := range []float64{0, .6, .3, .1} {
		if i > 0 && math.Abs(float64(counts[i])/80000-want) > .008 {
			t.Fatalf("quantity frequency: %v", counts)
		}
	}
	for i, want := range []float64{.4, .35, .2, .05} {
		if math.Abs(float64(tiers[i])/80000-want) > .008 {
			t.Fatalf("quality frequency: %v", tiers)
		}
	}
	for value, seen := range scores {
		if !seen {
			t.Fatalf("score %d unreachable", value)
		}
	}
	def := ec.index[102]
	def.Fields["[rarity]"] = []pvf.Token{{Type: 0, Value: 5}}
	if _, ok := magicSealTarget(def); ok {
		t.Fatal("Chronicle accepted")
	}
	// EquipmentDefinition maps are aliased only in this last assertion.
}

func TestMagicSealPaidChangePreservesInstanceAndOtherAffixes(t *testing.T) {
	c, ec := sealRulesFixture(t)
	rng := rand.New(rand.NewSource(9))
	roll := RandomOptionRoll{Count: 3, OptionType: 1, Options: [3]RolledOption{{15, 20, 20}, {16, 60, 60}, {17, 90, 90}}}
	item := BagEquipment{Slot: 10, Template: 102, Durability: 70}
	row := applyRandomOptions(EquipmentRow(item), roll)
	row[20] = 17
	item.Record = append([]byte(nil), row[:]...)
	for _, space := range []byte{0, 3} {
		b := Bag{Version: "ordinary-bag-v1", Gold: 100000}
		if space == 0 {
			b.Equipment = []BagEquipment{item}
		} else {
			b.Worn = []BagEquipment{item}
		}
		req := protocol.MagicSealChangeRequest{Slot: 10, Space: space, Option: 1}
		updated, got, cost, err := b.ChangeMagicSeal(ec, c, req, rng)
		if err != nil {
			t.Fatal(err)
		}
		if cost != 50000 || updated.Gold != 50000 || updated.MagicSealChangeSeq != 1 {
			t.Fatalf("cost/sequence: %+v", updated)
		}
		for offset := range row {
			if offset == 62 || offset == 65 || offset == 68 {
				continue
			}
			if got[offset] != row[offset] {
				t.Fatalf("unrelated byte %d changed", offset)
			}
		}
		if got[62] == 15 || got[62] == 17 {
			t.Fatal("duplicate of retained affix")
		}
		state, err := SaveBag(json.RawMessage(`{"keep":true}`), updated)
		if err != nil {
			t.Fatal(err)
		}
		restored, err := ReadBag(state)
		if err != nil || restored.MagicSealChangeSeq != 1 || restored.Gold != 50000 {
			t.Fatal("save roundtrip", err)
		}
		poor := b
		poor.Gold = 49999
		if _, _, _, err = poor.ChangeMagicSeal(ec, c, req, rng); err == nil {
			t.Fatal("insufficient gold accepted")
		}
		if b.Gold != 100000 || EquipmentRow(item) != row {
			t.Fatal("failed transformation mutated original state")
		}
	}
}
