package main

import (
	"context"
	"dfolan/internal/adventurecollection"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"dfolan/internal/quest"
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdventureCollectionCommitsCatalogRegistrationAndQuestTogether(t *testing.T) {
	for _, consume := range []bool{false, true} {
		t.Run(map[bool]string{false: "keep-material", true: "consume-material"}[consume], func(t *testing.T) {
			ctx := context.Background()
			store, err := database.Open(ctx, database.Config{Driver: database.DriverSQLite, SQLitePath: filepath.Join(t.TempDir(), "collection.sqlite")})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { store.Close() })
			if err = store.Migrate(ctx); err != nil {
				t.Fatal(err)
			}
			account, err := store.DevelopmentAccount(ctx, "collection-fixture")
			if err != nil {
				t.Fatal(err)
			}
			source := pvf.ArchiveSnapshot{Checksum: strings.Repeat("a", 64)}
			state, err := inventory.SaveBag(json.RawMessage(`{"level":15,"future":{"keep":true}}`), inventory.Bag{Version: "ordinary-bag-v1", Equipment: []inventory.BagEquipment{{Slot: 9, Template: 41}, {Slot: 10, Template: 41}}})
			if err != nil {
				t.Fatal(err)
			}
			role, err := store.CreateCharacter(ctx, database.Character{AccountID: account, Name: "CollectionFixture", ConfigVersion: source.SaveIdentity(), State: state, Request: []byte{0, 255}}, 24)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = store.AcceptQuestGroups(ctx, account, role.ID, 701, source.SaveIdentity(), 1, 100, nil, 1, quest.RegisterAdventureEquipment); err != nil {
				t.Fatal(err)
			}
			c := &adventurecollection.Catalog{Model: adventurecollection.Model, SourcePath: "fixture.cos", OpenQuestState: 2, DeleteMaterial: consume, Items: []uint32{42}, ForcedConvert: map[uint32]uint32{41: 42}}
			if err = c.Validate(); err != nil {
				t.Fatal(err)
			}
			qs := &quest.Service{Store: store, Collection: c, Catalog: catalog.QuestCatalog{Source: source, Quests: map[uint32]catalog.QuestDefinition{701: {ID: 701, Kind: "[register adventure collection equip item]", ObjectiveCells: []pvf.Token{{Type: 0, Value: 41}}}}}}
			w := &worldSession{store: store, characters: &character.Service{Store: store}, quests: qs, role: role, account: account}
			r := make([]byte, 32)
			binary.LittleEndian.PutUint32(r[17:], 1)
			r[21] = 35
			binary.LittleEndian.PutUint32(r[22:], 9)
			if _, err = w.registerAdventureCollection(ctx, r, r, "fixture"); err != nil {
				t.Fatal(err)
			}
			registered, err := store.AdventureCollectionEquipment(ctx, account, role.ID)
			if err != nil || !registered[42] || registered[41] {
				t.Fatalf("registered: %v %v", registered, err)
			}
			rows, err := store.Quests(ctx, account, role.ID)
			if err != nil || len(rows) != 1 || rows[0].Progress != 0 {
				t.Fatalf("quest state: %v %v", rows, err)
			}
			bag, err := inventory.ReadBag(w.role.State)
			want := 2
			if consume {
				want = 1
			}
			if err != nil || len(bag.Equipment) != want {
				t.Fatalf("material: %v %v", bag.Equipment, err)
			}
			// Different request, same canonical item: preserve the second slot.
			binary.LittleEndian.PutUint32(r[22:], 10)
			if _, err = w.registerAdventureCollection(ctx, r, r, "fixture"); err != nil {
				t.Fatal(err)
			}
			bag, err = inventory.ReadBag(w.role.State)
			if err != nil || len(bag.Equipment) != want {
				t.Fatalf("duplicate consumed material: %v %v", bag.Equipment, err)
			}
		})
	}
}
