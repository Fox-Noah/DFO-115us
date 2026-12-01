package main

import (
	"dfolan/internal/catalog"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/game/wire"
	"dfolan/internal/inventory"
	"encoding/binary"
	"testing"
	"time"
)

func TestRoomMoveIgnoresUnfinishedRewardsAndSpecialEquipment(t *testing.T) {
	dc := catalog.LoadNativeDungeons(t, 13)
	for _, tc := range []struct {
		name       string
		profession uint16
		worn       []inventory.BagEquipment
	}{
		{"sword-emperor-main-and-offhand", 11, []inventory.BagEquipment{{Slot: 12, Template: 28240}, {Slot: 24, Template: 28240}}},
		{"ordinary-main-weapon", 0, []inventory.BagEquipment{{Slot: 12, Template: 28240}}},
		{"knight-additional-slots", 12, []inventory.BagEquipment{{Slot: 12, Template: 28240}, {Slot: 15, Template: 28240}, {Slot: 26, Template: 65082}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run, err := dungeon.Select(dc, protocol.DungeonSelection{ID: 13, Difficulty: 1, Party: 65535, Quest: 3170}, 17, map[uint16]bool{3170: true})
			if err != nil {
				t.Fatal(err)
			}
			run.Loaded = true
			var entity uint16
			for _, m := range run.Monsters {
				if !m.NonCombat {
					entity = m.Entity
					if _, err := run.ConfirmDeath(uint32(m.Entity), 11, 11); err != nil {
						t.Fatal(err)
					}
				}
			}
			c, conn, _ := newDispatchTestClient()
			w := c.worldState
			w.dungeons, w.activeDungeon = &dc, run
			w.role.ID, w.role.AccountID, w.role.WireID = 1, 1, 11
			w.role.Profession = byte(tc.profession)
			w.role.State, err = inventory.SaveBag([]byte(`{"level":17,"advancement":4}`), inventory.Bag{Version: "ordinary-bag-v1", Worn: tc.worn})
			if err != nil {
				t.Fatal(err)
			}
			body := make([]byte, 112)
			binary.LittleEndian.PutUint32(body, uint32(entity))
			binary.LittleEndian.PutUint16(body[4:], 11)
			w.deathSent = map[uint16]bool{entity: true}
			pending := &monsterDeathRetry{run: run.RunID, room: run.Room.Map, body: body}
			w.queueMonsterDeathRetry(entity, pending)
			move := make([]byte, 160)
			move[0], move[1] = 1, 1
			request := &clientRequest{frame: wire.Frame{Type: 1, ID: 45}, plaintext: move, verified: true}
			if c.dispatchDungeon(request) != dispatchHandled || w.activeDungeon.Room.Map != 57914 || conn.Len() == 0 {
				t.Fatal("legal crossing waited for rewards or equipment")
			}
			if pending.context.activeDungeon.Room.Map != 57912 {
				t.Fatal("settlement lost its source room")
			}
			if err := c.retryMonsterDeathSettlement(time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if w.activeDungeon.Room.Map != 57914 {
				t.Fatal("old reward retry replaced the live room")
			}
			for w.hasMonsterDeathRetries() {
				if err := c.retryMonsterDeathSettlement(time.Now().Add(time.Hour)); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestRoomSettlementKeysKeepDifferentRunsAndRooms(t *testing.T) {
	c, _, _ := newDispatchTestClient()
	w := c.worldState
	for _, v := range []struct {
		run  string
		room uint32
	}{{"run-a", 57912}, {"run-a", 57914}, {"run-b", 57912}} {
		w.activeDungeon = &dungeon.Session{RunID: v.run, Room: catalog.DungeonRoom{Map: v.room}}
		w.queueMonsterDeathRetry(4096, &monsterDeathRetry{run: v.run, room: v.room})
	}
	if len(w.monsterDeathRetries) != 3 {
		t.Fatal("different source events replaced each other")
	}
	w.activeDungeon = nil
	if !w.hasMonsterDeathRetries() {
		t.Fatal("leaving a room discarded unfinished work")
	}
}
