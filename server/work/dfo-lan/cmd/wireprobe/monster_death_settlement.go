package main

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"dfolan/internal/game/protocol"
)

type monsterSettlementKey struct {
	run    string
	room   uint32
	x, y   byte
	entity uint16
}

// This is unfinished work for an already validated death, not another owner
// of death or reward state. Domain transactions retain their existing receipts.
type monsterDeathRetry struct {
	run           string
	room          uint32
	body          []byte
	drops         []protocol.SceneDrop
	deferredDrops bool
	questDirty    bool
	levelDirty    bool
	after         time.Time
	context       *worldSession
	roomOnly      bool
}

// The native death frame normally carries its ground drops. If authoring
// those drops failed, release the corpse now; its real rewards remain queued.
func (w *worldSession) releaseMonsterDeath(entity uint16, confirmed bool) []outboundPacket {
	plan := []outboundPacket{{"monster_death_ack", 1, 39, []byte{1}},
		{"monster_death_confirmed", 0, 38, protocol.MonsterDeathConfirmed(entity)}}
	if confirmed {
		for _, m := range w.activeDungeon.Monsters {
			if m.Entity != entity {
				continue
			}
			for _, id := range w.activeDungeon.Definition.BossEntranceConditionIDs {
				if m.Template == id {
					plan = append(plan, outboundPacket{"pass_gate_condition_completed", 0, 312, protocol.BossRoomPassGateCompleted(id)})
				}
			}
			break
		}
	}
	return plan
}

var errMonsterDeathTransport = errors.New("monster death transport failed")

func (w *worldSession) takeMonsterDeathRetry(entity uint16) *monsterDeathRetry {
	key := w.monsterSettlementKey(entity)
	r := w.monsterDeathRetries[key]
	delete(w.monsterDeathRetries, key)
	return r
}

func (w *worldSession) monsterSettlementKey(entity uint16) monsterSettlementKey {
	run := w.activeDungeon
	return monsterSettlementKey{run: run.RunID, room: run.Room.Map, x: run.Room.X, y: run.Room.Y, entity: entity}
}

func (w *worldSession) queueMonsterDeathRetry(entity uint16, retry *monsterDeathRetry) {
	if w.monsterDeathRetries == nil {
		w.monsterDeathRetries = map[monsterSettlementKey]*monsterDeathRetry{}
	}
	// enterRoom returns a new Session. This copy continues to own the source
	// room and its domain services even after the live connection moves on.
	source := *w
	retry.context = &source
	retry.after = time.Now().Add(time.Second)
	w.monsterDeathRetries[w.monsterSettlementKey(entity)] = retry
}

func (w *worldSession) hasMonsterDeathRetries() bool {
	return len(w.monsterDeathRetries) != 0
}

func (w *worldSession) markMonsterDeathPacket(p outboundPacket) {
	if p.Name == "monster_death_confirmed" {
		if entity, ok := monsterDeathEntity(p.Payload); ok {
			if w.deathSent == nil {
				w.deathSent = map[uint16]bool{}
			}
			w.deathSent[entity] = true
		}
	}
	if p.Name == "dungeon_clear_enabled" {
		w.completionSent = true
	}
}

func (client *gameConnection) sendMonsterDeathPrefix(plan []outboundPacket) error {
	err := client.sendPlan(plan, func(p outboundPacket) {
		client.logCharacterResponseBody(p)
		client.worldState.markMonsterDeathPacket(p)
	})
	if err != nil {
		return fmt.Errorf("%w: %v", errMonsterDeathTransport, err)
	}
	return nil
}

func (client *gameConnection) processMonsterDeath(body []byte) ([]outboundPacket, error) {
	w := client.worldState
	if run := w.currentPartyCombat(); run != nil {
		if err := client.validatePartyDeath(body); err != nil {
			return nil, err
		}
	}
	plan, err := w.monsterDeathWithEmitter(body, client.event, func(prefix []outboundPacket) error {
		if err := client.sendMonsterDeathPrefix(prefix); err != nil {
			return err
		}
		client.publishPartyDungeonDeaths(prefix)
		return nil
	})
	if err != nil && !errors.Is(err, errMonsterDeathTransport) {
		if r, decodeErr := protocol.DecodeMonsterDeath(body); decodeErr == nil && w.activeDungeon != nil && w.monsterDeathRetries[w.monsterSettlementKey(uint16(r.Entity))] != nil {
			client.event(map[string]any{"kind": "monster_settlement_pending", "entity": r.Entity, "map": w.activeDungeon.Room.Map, "error": err.Error()})
			// The native confirmation may already be written. Send any remaining
			// committed increments and let the connection timer retry the rest.
			return plan, nil
		}
	}
	return plan, err
}

func (client *gameConnection) retryMonsterDeathSettlement(now time.Time) error {
	w := client.worldState
	if !w.hasMonsterDeathRetries() {
		return nil
	}
	var keys []monsterSettlementKey
	for key, r := range w.monsterDeathRetries {
		if !now.Before(r.after) {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		return w.monsterDeathRetries[keys[i]].after.Before(w.monsterDeathRetries[keys[j]].after)
	})
	// Bound one tick's storage work; the live request stream retains its turn.
	if len(keys) == 0 {
		return nil
	}
	key := keys[0]
	retry := w.monsterDeathRetries[key]
	work := retry.context
	owner := work.role.ID == w.role.ID && work.role.AccountID == w.role.AccountID
	currentScene := owner && w.activeDungeon != nil && w.activeDungeon == work.activeDungeon
	if currentScene {
		work = w
	} else if owner {
		// The transactions read the latest persisted character, including any
		// equipment changes made after leaving the source room.
		work.role, work.level = w.role, w.level
	}
	work.monsterDeathRetries = w.monsterDeathRetries
	var plan []outboundPacket
	var err error
	if retry.roomOnly {
		delete(w.monsterDeathRetries, key)
		plan, err = work.recordLocalRoomClear("room-move")
		if err != nil {
			work.queueMonsterDeathRetry(0, retry)
		}
	} else {
		var emit func([]outboundPacket) error
		if currentScene {
			emit = client.sendMonsterDeathPrefix
		}
		plan, err = work.monsterDeathInScene(retry.body, client.event, emit, currentScene)
	}
	if errors.Is(err, errMonsterDeathTransport) {
		return err
	}
	if owner && work != w {
		w.role, w.level = work.role, work.level
		w.slotUnlockDirty = w.slotUnlockDirty || work.slotUnlockDirty
		w.omenReported = max(w.omenReported, work.omenReported)
	}
	if err != nil {
		client.event(map[string]any{"kind": "monster_settlement_pending", "entity": key.entity, "map": key.room, "error": err.Error()})
	}
	if !owner {
		return nil
	}
	if !currentScene {
		// Old scene confirmations must not address actors in the new room.
		// Inventory, experience and quest projections still belong to this role.
		filtered := plan[:0]
		for _, p := range plan {
			if p.Name != "monster_death_ack" && p.Name != "monster_death_confirmed" && p.Name != "pass_gate_condition_completed" {
				filtered = append(filtered, p)
			}
		}
		plan = filtered
	}
	return client.sendPlan(plan, func(p outboundPacket) {
		client.logCharacterResponseBody(p)
		w.markMonsterDeathPacket(p)
	})
}
