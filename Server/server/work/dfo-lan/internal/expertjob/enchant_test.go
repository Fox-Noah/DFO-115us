package expertjob

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// stubKinds replaces the equipment catalog in tests; the real wiring passes
// the source GearCatalog whose [equipment type] tokens carry the same
// bracketed form ("[shoes]") the card [string data] sections use.
type stubKinds map[uint32]string

func (s stubKinds) EquipmentKind(id uint32) (string, error) {
	if k, ok := s[id]; ok {
		return k, nil
	}
	return "", fmt.Errorf("equipment absent from source")
}

// enchantFixtureState builds the character state for the captured scenario:
// seagab card at slot 234, solvent 3227 and crystal 3166 covering recipe
// 10015129's costs, leather shoes (kind "[shoes]") at slot 10 carrying a
// pre-existing record, and a level-1 enchanter at full device endurance.
func enchantFixtureState(t *testing.T, materials map[uint16]struct {
	template, amount uint32
}, expert *State) json.RawMessage {
	t.Helper()
	record := protocol.OrdinaryItem(10, 18400, 0)
	record[40] = 0xAB // record bytes beyond the enchant cell must survive
	b := inventory.Bag{
		Version: "ordinary-bag-v1",
		Gold:    1000,
		Items:   []inventory.BagItem{},
		Equipment: []inventory.BagEquipment{
			{Slot: 10, Template: 18400, Durability: 20, Record: append([]byte(nil), record[:]...)},
		},
	}
	for slot, m := range materials {
		b.Items = append(b.Items, inventory.BagItem{Slot: slot, Template: m.template, Amount: m.amount})
	}
	state, e := inventory.SaveBag(json.RawMessage(`{}`), b)
	if e != nil {
		t.Fatal(e)
	}
	if expert != nil {
		state, e = SaveState(state, *expert)
		if e != nil {
			t.Fatal(e)
		}
	}
	return state
}

func enchantFixtureMaterials() map[uint16]struct {
	template, amount uint32
} {
	return map[uint16]struct {
		template, amount uint32
	}{
		234: {3619, 1},  // seagab card
		233: {3227, 11}, // magic-power solvent (recipe needs 5)
		123: {3166, 26}, // low elemental crystal (recipe needs 20)
	}
}

func TestEnchantIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	fixture, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer fixture.Close()
	s := fixture.Storage()
	account, err := s.DevelopmentAccount(ctx, "expertjob-fixture")
	if err != nil {
		t.Fatal(err)
	}
	cat := loadNativeTestCatalog(t)
	req := protocol.EnchantStoreRequest{
		StoreRef: 0xdd27, RecipeID: 10015129, Mode: 2, TargetSlot: 10, CardSlot: 234,
	}
	svc := &EnchantService{
		Store:   s,
		Catalog: cat,
		Source:  stubKinds{18400: "[shoes]"},
		// The capture roll was 2 inside [1,3].
		EnduranceRoll: func(lo, hi uint32) uint32 { return 2 },
	}
	newRole := func(state json.RawMessage, name string) database.Character {
		role, e := s.CreateCharacter(ctx, database.Character{AccountID: account, Name: name, Request: []byte{0}, State: state, ConfigVersion: "0000000000000000000000000000000000000000000000000000000000000001"}, 24)
		if e != nil {
			t.Fatal(e)
		}
		return role
	}

	t.Run("captured run commits card+materials+record+bookkeeping", func(t *testing.T) {
		role := newRole(enchantFixtureState(t, enchantFixtureMaterials(), &State{Job: JobEnchanter, Exp: 25, Endurance: 300}), "Enchanter")
		saved, _, outcome, applied, e := svc.Enchant(ctx, role, req)
		if e != nil || !applied {
			t.Fatalf("enchant: applied=%v err=%v", applied, e)
		}
		r := outcome.Receipt
		if r.CardID != 3619 || r.RecipeID != 10015129 || r.Endurance != 298 || r.Level != 1 || r.Exp != 125 {
			t.Fatalf("receipt %+v", r)
		}
		b, e := inventory.ReadBag(saved.State)
		if e != nil {
			t.Fatal(e)
		}
		counts := map[uint32]uint32{}
		for _, it := range b.Items {
			counts[it.Template] += it.Amount
			if it.Slot == 234 {
				t.Fatal("card slot still occupied")
			}
		}
		if counts[3227] != 6 || counts[3166] != 6 {
			t.Fatalf("materials after consume: %v", counts)
		}
		var target *inventory.BagEquipment
		for i := range b.Equipment {
			if b.Equipment[i].Slot == 10 {
				target = &b.Equipment[i]
			}
		}
		if target == nil || len(target.Record) != protocol.CurrentItemRecordSize {
			t.Fatal("enchanted equipment missing")
		}
		if got := binary.LittleEndian.Uint32(target.Record[14:18]); got != 3619 {
			t.Fatalf("enchant cell %d", got)
		}
		if target.Record[40] != 0xAB {
			t.Fatal("unrelated record bytes were clobbered")
		}
		expert, e := ReadState(saved.State)
		if e != nil || expert.Exp != 125 || expert.Endurance != 298 {
			t.Fatalf("expert state %+v err=%v", expert, e)
		}

		// Idempotent replay of the identical packet: no second consumption,
		// the stored receipt answers instead.
		replayed, _, again, applied, e := svc.Enchant(ctx, saved, req)
		if e != nil || applied {
			t.Fatalf("replay: applied=%v err=%v", applied, e)
		}
		if again.Receipt.EventKey != r.EventKey || again.Receipt.Endurance != r.Endurance {
			t.Fatalf("replay receipt %+v vs %+v", again.Receipt, r)
		}
		b2, e := inventory.ReadBag(replayed.State)
		if e != nil {
			t.Fatal(e)
		}
		counts2 := map[uint32]uint32{}
		for _, it := range b2.Items {
			counts2[it.Template] += it.Amount
		}
		if counts2[3227] != 6 || counts2[3166] != 6 {
			t.Fatalf("replay consumed again: %v", counts2)
		}
	})

	t.Run("job change proven lazily seeds the subtree", func(t *testing.T) {
		// Old save: completed enchanter_5 (11009) but no expert_job subtree -
		// the first enchant initializes it in the same commit instead of
		// refusing.
		role := newRole(enchantFixtureState(t, enchantFixtureMaterials(), nil), "LateEnchanter")
		use := &EnchantService{
			Store: s, Catalog: cat, Source: stubKinds{18400: "[shoes]"},
			EnduranceRoll: svc.EnduranceRoll,
			IsEnchanter:   func(context.Context, int64, int64) (bool, error) { return true, nil },
		}
		saved, _, outcome, applied, e := use.Enchant(ctx, role, req)
		if e != nil || !applied {
			t.Fatalf("lazy init enchant: applied=%v err=%v", applied, e)
		}
		if outcome.Receipt.Endurance != 298 || outcome.Receipt.Exp != 100 || outcome.Receipt.Level != 1 {
			t.Fatalf("lazy receipt %+v", outcome.Receipt)
		}
		expert, e := ReadState(saved.State)
		if e != nil || expert.Job != JobEnchanter || expert.Endurance != 298 {
			t.Fatalf("seeded state %+v err=%v", expert, e)
		}
	})

	failures := []struct {
		name    string
		expert  *State
		edit    func(map[uint16]struct{ template, amount uint32 }) map[uint16]struct{ template, amount uint32 }
		source  stubKinds
		request protocol.EnchantStoreRequest
	}{
		{"not enchanter", nil, nil, nil, req},
		{"endurance exhausted", &State{Job: JobEnchanter, Exp: 25, Endurance: 0}, nil, nil, req},
		{"materials short", &State{Job: JobEnchanter, Exp: 25, Endurance: 300},
			func(m map[uint16]struct{ template, amount uint32 }) map[uint16]struct{ template, amount uint32 } {
				m[233] = struct{ template, amount uint32 }{3227, 4}
				return m
			}, nil, req},
		{"card slot empty", &State{Job: JobEnchanter, Exp: 25, Endurance: 300},
			func(m map[uint16]struct{ template, amount uint32 }) map[uint16]struct{ template, amount uint32 } {
				delete(m, 234)
				return m
			}, nil, req},
		{"wrong equipment part", &State{Job: JobEnchanter, Exp: 25, Endurance: 300}, nil, stubKinds{18400: "[weapon]"}, req},
		{"recipe level too low", &State{Job: JobEnchanter, Exp: 25, Endurance: 300}, nil, nil,
			protocol.EnchantStoreRequest{StoreRef: 0xdd27, RecipeID: 10015131, Mode: 2, TargetSlot: 10, CardSlot: 234}},
		{"mode mismatch", &State{Job: JobEnchanter, Exp: 25, Endurance: 300}, nil, nil,
			protocol.EnchantStoreRequest{StoreRef: 0xdd27, RecipeID: 10015129, Mode: 3, TargetSlot: 10, CardSlot: 234}},
	}
	for _, tc := range failures {
		t.Run("refuses/"+tc.name, func(t *testing.T) {
			materials := enchantFixtureMaterials()
			if tc.edit != nil {
				materials = tc.edit(materials)
			}
			role := newRole(enchantFixtureState(t, materials, tc.expert), "Fail"+tc.name)
			use := svc
			if tc.source != nil {
				use = &EnchantService{Store: s, Catalog: cat, Source: tc.source, EnduranceRoll: svc.EnduranceRoll}
			}
			_, _, _, applied, e := use.Enchant(ctx, role, tc.request)
			if e == nil || applied {
				t.Fatalf("expected refusal, got applied=%v err=%v", applied, e)
			}
			// Failed applies roll back: the fixture bag must still hold
			// card + full materials in the persisted character row.
			roles, e := s.Characters(ctx, account)
			if e != nil {
				t.Fatal(e)
			}
			var fresh *database.Character
			for i := range roles {
				if roles[i].ID == role.ID {
					fresh = &roles[i]
				}
			}
			if fresh == nil {
				t.Fatal("fixture character missing")
			}
			b, e := inventory.ReadBag(fresh.State)
			if e != nil {
				t.Fatal(e)
			}
			counts := map[uint32]uint32{}
			for _, it := range b.Items {
				counts[it.Template] += it.Amount
			}
			// The persisted bag must equal the fixture exactly - a partial
			// consume would show up as a shortfall against it.
			for _, m := range materials {
				if counts[m.template] != m.amount {
					t.Fatalf("rollback lost materials: %v", counts)
				}
			}
		})
	}
}
