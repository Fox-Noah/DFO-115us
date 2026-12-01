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

type deathFailureStore struct {
	character.ProgressionStore
	fail      bool
	confirmed *bool
}

func (s *deathFailureStore) CommitCharacterEvent(ctx context.Context, account, role int64, source, key, model string, apply func(character.Character) (json.RawMessage, json.RawMessage, error)) (character.Character, bool, error) {
	if strings.HasPrefix(key, "monster:") && s.fail {
		if !*s.confirmed {
			return character.Character{}, false, fmt.Errorf("death was not sent before experience")
		}
		s.fail = false
		return character.Character{}, false, errors.New("injected transient experience failure")
	}
	return s.ProgressionStore.CommitCharacterEvent(ctx, account, role, source, key, model, apply)
}

func TestQuest3843MonsterDeaths(t *testing.T) {
	ctx := context.Background()
	a := catalog.OpenNativeArchive(t)
	dc := catalog.LoadNativeDungeons(t, 191)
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
	store, err := database.Open(ctx, database.Config{Driver: database.DriverSQLite, SQLitePath: filepath.Join(t.TempDir(), "quest3843.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	for _, migrate := range []func(context.Context) error{store.Migrate, store.MigrateQuests, store.MigrateCharacterEvents, store.MigratePremiums} {
		if err := migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	account, err := store.DevelopmentAccount(ctx, "quest3843-fixture")
	if err != nil {
		t.Fatal(err)
	}
	p := professions.Professions[12]
	raw, err := json.Marshal(character.State{Level: 50, Attributes: p.InitialAttributes, InitialSkills: p.InitialSkills})
	if err != nil {
		t.Fatal(err)
	}
	role, err := store.CreateCharacter(ctx, database.Character{AccountID: account, Name: "Quest3843", Profession: 12, ConfigVersion: pc.Source.SaveIdentity(), State: raw, Request: []byte{0, 255}}, 24)
	if err != nil {
		t.Fatal(err)
	}
	role.WireID = 11
	initial, model, err := quest.InitialProgress(qc.Quests[3843])
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.AcceptQuestGroups(ctx, account, role.ID, 3843, qc.Source.SaveIdentity(), 50, 10000, nil, initial, model); err != nil {
		t.Fatal(err)
	}
	run, err := dungeon.Select(dc, protocol.DungeonSelection{ID: 191, Difficulty: 1, Party: 65535, Quest: 3843}, 50, map[uint16]bool{3843: true})
	if err != nil {
		t.Fatal(err)
	}
	qs := &quest.Service{Store: store, Local: store, Catalog: qc}
	ps := &character.ProgressionService{Store: store, Catalog: pc, Professions: professions, Rules: rules}
	w := &worldSession{store: store, account: account, role: role, level: 50, quests: qs, progression: ps, activeDungeon: run, deathSent: map[uint16]bool{}, loot: &loot.Service{Catalog: lc, Tables: tables, Rules: dropRules, Equipment: gear}}
	first := true
	for _, xy := range [][2]byte{{0, 0}, {1, 0}, {2, 0}, {2, 1}, {1, 1}, {0, 1}} {
		if xy != [2]byte{0, 0} {
			run, err = run.Move(dc, xy)
			if err != nil {
				t.Fatal(err)
			}
			w.activeDungeon = run
		}
		run.Loaded = true
		for _, m := range run.Monsters {
			death := make([]byte, 112)
			binary.LittleEndian.PutUint32(death, uint32(m.Entity))
			binary.LittleEndian.PutUint16(death[4:], role.WireID)
			if first {
				first = false
				sent := false
				ps.Store = &deathFailureStore{ProgressionStore: store, fail: true, confirmed: &sent}
				prefixCount := 0
				emit := func(plan []outboundPacket) error {
					for _, p := range plan {
						w.markMonsterDeathPacket(p)
						if p.Kind == 0 && p.ID == 38 {
							sent = true
							prefixCount++
						}
					}
					return nil
				}
				_, injected := w.monsterDeathWithEmitter(death, func(map[string]any) {}, emit)
				if injected == nil || !strings.Contains(injected.Error(), "injected transient") || !sent || !w.hasMonsterDeathRetries() {
					t.Fatalf("confirmation/retry after failure: sent=%v error=%v pending=%v", sent, injected, w.hasMonsterDeathRetries())
				}
				if retry := w.monsterDeathRetries[w.monsterSettlementKey(m.Entity)]; retry.room != run.Room.Map || retry.run != run.RunID || retry.after.Before(time.Now()) {
					t.Fatal("retry lost source room or scheduling")
				}
				if _, err := w.monsterDeathWithEmitter(death, func(map[string]any) {}, emit); err != nil {
					t.Fatal(err)
				}
				if w.hasMonsterDeathRetries() || prefixCount != 1 {
					t.Fatalf("retry left pending work or repeated NOTI38: %d", prefixCount)
				}
				before := append([]byte(nil), w.role.State...)
				if _, err := w.monsterDeathWithEmitter(death, func(map[string]any) {}, emit); err != nil {
					t.Fatal(err)
				}
				if string(before) != string(w.role.State) || prefixCount != 1 {
					t.Fatal("replayed death duplicated reward")
				}
				ps.Store = store
				continue
			}
			plan, err := w.monsterDeath(death, func(map[string]any) {})
			if err != nil {
				t.Fatalf("quest3843 map=%d entity=%d template=%d level=%d rank=%d: %v", run.Room.Map, m.Entity, m.Template, m.Level, m.Rank, err)
			}
			found := false
			for _, packet := range plan {
				if packet.Kind == 0 && packet.ID == 38 {
					found = true
				}
			}
			if !found {
				t.Fatalf("map=%d entity=%d: death confirmation missing", run.Room.Map, m.Entity)
			}
			w.deathSent[m.Entity] = true
		}
	}
}
