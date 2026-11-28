package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/loot"
	"dfolan/internal/quest"
)

type gateFailureStore struct {
	character.ProgressionStore
	fail      bool
	confirmed *bool
}

func (s *gateFailureStore) CommitCharacterEvent(ctx context.Context, account, role int64, source, key, model string, apply func(character.Character) (json.RawMessage, json.RawMessage, error)) (character.Character, bool, error) {
	if strings.HasPrefix(key, "monster:") && s.fail {
		if !*s.confirmed {
			return character.Character{}, false, fmt.Errorf("death was not sent before experience")
		}
		s.fail = false
		return character.Character{}, false, errors.New("injected transient experience failure")
	}
	return s.ProgressionStore.CommitCharacterEvent(ctx, account, role, source, key, model, apply)
}

func TestOldRoomSettlementPaysOnceAfterImmediateMove(t *testing.T) {
	ctx := context.Background()
	a := catalog.OpenNativeArchive(t)
	dc := catalog.LoadNativeDungeons(t, 13)
	qc, err := catalog.ImportQuests(a)
	if err != nil {
		t.Fatal(err)
	}
	pc, err := catalog.ImportProgression(a)
	if err != nil {
		t.Fatal(err)
	}
	professions, err := catalog.LoadCharacters("../../configs/characters.skycastle-release.json")
	if err != nil {
		t.Fatal(err)
	}
	rules, err := character.LoadGrowthRules("../../configs/experience.compat90.json")
	if err != nil {
		t.Fatal(err)
	}
	lc, err := catalog.ImportLoot(a, 130)
	if err != nil {
		t.Fatal(err)
	}
	lc.WorldEquipment, err = catalog.ReadWorldEquipmentPolicy(a)
	if err != nil {
		t.Fatal(err)
	}
	lc.WorldEquipment.BindDungeons(&dc)
	index, err := catalog.ImportItemIndex(a)
	if err != nil {
		t.Fatal(err)
	}
	full, err := inventory.OpenPVFEquipmentCatalog(a, index)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { full.Close() })
	policy, err := inventory.ReadDropPolicy("../../configs/pvf-drop-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	gear, err := inventory.ImportEquipmentSelection(a, index, qc, policy)
	if err != nil {
		t.Fatal(err)
	}
	gear.Full = full
	localPolicy, err := inventory.ReadLocalDropPolicy("../../configs/local-drop-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = inventory.ApplyLocalDropPolicy(gear, localPolicy); err != nil {
		t.Fatal(err)
	}
	tables, err := loot.Parse(lc)
	if err != nil {
		t.Fatal(err)
	}
	dropRules, err := loot.LoadRules("../../configs/drop.current36.json")
	if err != nil {
		t.Fatal(err)
	}
	dropRules.LocalOrdinaryEquipmentFallback = localPolicy.OrdinaryRarityFallback
	dropRules.LocalOrdinaryLinearGrade = localPolicy.OrdinaryLinearGrade
	dropRules.LocalOrdinaryLevelCap = rules.LevelCap
	store, err := database.Open(ctx, database.Config{Driver: database.DriverSQLite, SQLitePath: filepath.Join(t.TempDir(), "quest3170.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	for _, migrate := range []func(context.Context) error{store.Migrate, store.MigrateQuests, store.MigrateCharacterEvents, store.MigratePremiums} {
		if err := migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	account, err := store.DevelopmentAccount(ctx, "quest3170-fixture")
	if err != nil {
		t.Fatal(err)
	}
	p := professions.Professions[11]
	raw, err := json.Marshal(character.State{Level: 17, Advancement: 4, Attributes: p.InitialAttributes, InitialSkills: p.InitialSkills})
	if err != nil {
		t.Fatal(err)
	}
	bag := inventory.Bag{Version: "ordinary-bag-v1", MonsterCompanions: map[uint32]inventory.MonsterCompanionProgress{1000000: {Experience: 910}}}
	pet := inventory.BagEquipment{Slot: 26, Template: 65082}
	row := inventory.EquipmentRow(pet)
	binary.LittleEndian.PutUint32(row[6:10], 1000000)
	binary.LittleEndian.PutUint32(row[24:28], 1000000)
	pet.Record = append([]byte(nil), row[:]...)
	bag.Worn = []inventory.BagEquipment{pet, {Slot: 12, Template: 28240}, {Slot: 24, Template: 28240}}
	raw, err = inventory.SaveBag(raw, bag)
	if err != nil {
		t.Fatal(err)
	}
	role, err := store.CreateCharacter(ctx, database.Character{AccountID: account, Name: "Quest3170", Profession: 11, ConfigVersion: pc.Source.SaveIdentity(), State: raw, Request: []byte{0, 255}}, 24)
	if err != nil {
		t.Fatal(err)
	}
	role.WireID = 11
	initial, model, err := quest.InitialProgress(qc.Quests[3170])
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.AcceptQuestGroups(ctx, account, role.ID, 3170, qc.Source.SaveIdentity(), 17, 10000, nil, initial, model); err != nil {
		t.Fatal(err)
	}
	run, err := dungeon.Select(dc, protocol.DungeonSelection{ID: 13, Difficulty: 1, Party: 65535, Quest: 3170}, 17, map[uint16]bool{3170: true})
	if err != nil {
		t.Fatal(err)
	}
	run.Loaded = true
	qs := &quest.Service{Store: store, Local: store, Catalog: qc}
	ps := &character.ProgressionService{Store: store, Catalog: pc, Professions: professions, Rules: rules}
	w := &worldSession{store: store, account: account, role: role, level: 17, quests: qs, progression: ps, dungeons: &dc, activeDungeon: run, deathSent: map[uint16]bool{}, loot: &loot.Service{Catalog: lc, Tables: tables, Rules: dropRules, Equipment: gear}}

	sent := false
	failed := &gateFailureStore{ProgressionStore: store, fail: true, confirmed: &sent}
	ps.Store = failed
	source := run
	var firstDeath []byte
	first := true
	emit := func(plan []outboundPacket) error {
		for _, p := range plan {
			w.markMonsterDeathPacket(p)
			if p.Kind == 0 && p.ID == 38 {
				sent = true
			}
		}
		return nil
	}
	for _, m := range source.Monsters {
		if m.NonCombat {
			continue
		}
		body := make([]byte, 112)
		binary.LittleEndian.PutUint32(body, uint32(m.Entity))
		binary.LittleEndian.PutUint16(body[4:], role.WireID)
		_, err := w.monsterDeathWithEmitter(body, func(map[string]any) {}, emit)
		if first {
			if err == nil || !strings.Contains(err.Error(), "injected transient") || !sent {
				t.Fatalf("failure was not after native death: %v", err)
			}
			first = false
			firstDeath = body
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if !source.RoomCleared() || !w.hasMonsterDeathRetries() {
		t.Fatal("fixture must have an open gate and unfinished rewards")
	}
	before, err := character.ExperiencePayload(w.role)
	if err != nil {
		t.Fatal(err)
	}
	next, packets, err := w.moveDungeonRoomDecoded(protocol.DungeonRoomTransition{Dungeon: 13, Position: [2]byte{1, 1}})
	if err != nil || next == nil || next.Room.Map != 57914 || len(packets) < 2 {
		t.Fatalf("crossing waited for rewards: next=%v err=%v", next, err)
	}
	w.activeDungeon = next
	// The new room is deliberately not loaded yet. Using it to retry the old
	// death would fail, or award a different monster.
	c, _, _ := newDispatchTestClient()
	c.worldState = w
	for n := 0; n < 8 && w.hasMonsterDeathRetries(); n++ {
		if err := c.retryMonsterDeathSettlement(time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if w.hasMonsterDeathRetries() || w.activeDungeon != next || next.Loaded {
		t.Fatal("source retry lost work or replaced the live room")
	}
	after, err := character.ExperiencePayload(w.role)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) == string(after) {
		t.Fatal("old room's failed experience was not applied")
	}
	duplicate := *w
	duplicate.activeDungeon = source
	if _, err := duplicate.monsterDeath(firstDeath, func(map[string]any) {}); err != nil {
		t.Fatal(err)
	}
	replayed, err := character.ExperiencePayload(duplicate.role)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(replayed) {
		t.Fatal("old death paid experience twice")
	}
}
