package main

import (
	"bytes"
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/gamedata"
	"dfolan/internal/inventory"
	"dfolan/internal/workflow"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestMagicSealChangeNativeSQLite(t *testing.T) {
	archive := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if archive == "" {
		t.Skip("set native PVF for isolated SQLite transaction regression")
	}
	source, err := gamedata.Open(gamedata.Options{Mode: gamedata.PVF, ArchivePath: archive})
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	index, err := source.ItemIndex("")
	if err != nil {
		t.Fatal(err)
	}
	full, err := source.Equipment(index)
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()
	data, err := source.RandomOptions()
	if err != nil {
		t.Fatal(err)
	}
	options, err := inventory.NewRandomOptionCatalog(data, source.Snapshot().Checksum)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	fixture, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer fixture.Close()
	store := fixture.Storage()
	if err = store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = store.MigrateCharacterEvents(ctx); err != nil {
		t.Fatal(err)
	}
	account, err := store.DevelopmentAccount(ctx, "magic-seal-fixture")
	if err != nil {
		t.Fatal(err)
	}
	service := &workflow.UnsealService{Store: store, Equipment: &inventory.EquipmentCatalog{Full: full}, RandomOptions: options, Model: "current115-randomoption-v1"}
	item := inventory.BagEquipment{Slot: 10, Template: 100310840}
	row := inventory.EquipmentRow(item)
	row[60] = 3
	row[70] = 1
	row[71] = 255
	for i := 0; i < 3; i++ {
		row[61+i] = byte(15 + i)
		row[64+i] = 50
		row[67+i] = 50
	}
	row[20] = 17
	item.Record = append([]byte(nil), row[:]...)
	bag := inventory.Bag{Version: "ordinary-bag-v1", Gold: 200000, Equipment: []inventory.BagEquipment{item}}
	state, err := inventory.SaveBag(json.RawMessage(`{"unrelated":{"preserve":true}}`), bag)
	if err != nil {
		t.Fatal(err)
	}
	role, err := store.CreateCharacter(ctx, database.Character{AccountID: account, Name: "MagicSealFixture", Request: []byte{0}, ConfigVersion: source.Snapshot().SaveIdentity(), State: state}, 24)
	if err != nil {
		t.Fatal(err)
	}
	w := worldSession{role: role}
	request := []byte{10, 0, 0, 0, 0, 1, 0, 0}
	plan, err := w.changeMagicSeal(service, request)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 3 || plan[0].ID != 14 || plan[1].ID != 14 || plan[2].ID != 429 || !bytes.Equal(plan[2].Payload, []byte{1}) {
		t.Fatalf("authoritative item before ACK: %+v", plan)
	}
	updated, err := inventory.ReadBag(w.role.State)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Gold != 150000 || updated.MagicSealChangeSeq != 1 {
		t.Fatal("fee/sequence", updated.Gold, updated.MagicSealChangeSeq)
	}
	newrow := inventory.EquipmentRow(updated.Equipment[0])
	for offset := range row {
		if offset == 62 || offset == 65 || offset == 68 {
			continue
		}
		if row[offset] != newrow[offset] {
			t.Fatalf("unrelated byte %d changed", offset)
		}
	}
	duplicate, err := w.changeMagicSeal(service, request)
	if err != nil || len(duplicate) != 3 || !bytes.Equal(duplicate[1].Payload, plan[1].Payload) {
		t.Fatal("duplicate did not replay", err)
	}
	still, err := inventory.ReadBag(w.role.State)
	if err != nil || still.Gold != 150000 || still.MagicSealChangeSeq != 1 {
		t.Fatal("duplicate charged twice", err)
	}
	// A stale retry of the same durable sequence replays its persisted outcome.
	saved, receipt, applied, err := service.ChangeMagicSeal(ctx, role, protocol.MagicSealChangeRequest{Slot: 10, Space: 0, Option: 1})
	if err != nil || applied || receipt.NewGold != 150000 || !bytes.Equal(receipt.Record, newrow[:]) {
		t.Fatal("durable retry rerolled", err)
	}
	check, err := inventory.ReadBag(saved.State)
	if err != nil || inventory.EquipmentRow(check.Equipment[0]) != newrow {
		t.Fatal("record changed on durable reload", err)
	}
	if !bytes.Contains(saved.State, []byte(`"preserve":true`)) {
		t.Fatal("unrelated save state lost")
	}
	events, err := fixture.EventCount(ctx, role.ID)
	if err != nil || events != 1 {
		t.Fatal("duplicate committed more than once", events, err)
	}
	// After the native button's one-second interval a new click is a new paid
	// roll, even when the random outcome happens to be byte-identical.
	w.magicSealChange = nil
	if _, err = w.changeMagicSeal(service, request); err != nil {
		t.Fatal(err)
	}
	last, err := inventory.ReadBag(w.role.State)
	if err != nil || last.Gold != 100000 || last.MagicSealChangeSeq != 2 {
		t.Fatal("next intentional roll did not commit", err)
	}
}
