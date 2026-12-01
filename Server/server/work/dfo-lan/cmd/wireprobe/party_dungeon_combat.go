package main

import (
	"encoding/binary"
	"fmt"
	"sync"

	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
)

type partyDungeonDeath struct {
	mapID   uint32
	entity  uint16
	unowned bool
}

type partyDungeonEvent struct {
	death  partyDungeonDeath
	move   *partyDungeonMove
	boss   *protocol.BossCheckRequest
	source uint16
}

type partyDungeonMove struct {
	source  uint32
	target  uint32
	seed    uint32
	request protocol.DungeonRoomTransition
}

type partyDungeonCombat struct {
	roomRevision uint64
	mu           sync.Mutex
	events       []partyDungeonEvent
	seen         map[partyDungeonDeathKey]bool
}

type partyDungeonDeathKey struct {
	mapID    uint32
	entity   uint16
	revision uint64
}

func (c *partyDungeonCombat) appendDeath(event partyDungeonDeath, revision uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := partyDungeonDeathKey{mapID: event.mapID, entity: event.entity, revision: revision}
	if revision != c.roomRevision || c.seen[key] {
		return false
	}
	if c.seen == nil {
		c.seen = make(map[partyDungeonDeathKey]bool)
	}
	c.seen[key] = true
	c.events = append(c.events, partyDungeonEvent{death: event})
	return true
}

func (c *partyDungeonCombat) eventAt(index int) (partyDungeonEvent, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if index >= len(c.events) {
		return partyDungeonEvent{}, false
	}
	return c.events[index], true
}

func (w *worldSession) currentPartyCombat() *partyDungeonRun {
	if w == nil || w.partyCombatRun == nil || w.activeDungeon == nil ||
		w.activeDungeon.SharedEntities != w.partyCombatRun.entities {
		return nil
	}
	return w.partyCombatRun
}

func (client *gameConnection) validatePartyDeath(body []byte) error {
	s := client.worldState.activeDungeon
	if !s.Loaded {
		return fmt.Errorf("party room has not loaded")
	}
	request, err := protocol.DecodeMonsterDeath(body)
	if err != nil {
		return err
	}
	for _, monster := range s.Monsters {
		if uint32(monster.Entity) == request.Entity {
			return nil
		}
	}
	return fmt.Errorf("party death entity %d is not in the current room", request.Entity)
}

func (client *gameConnection) publishPartyDungeonDeaths(plan []outboundPacket) {
	w := client.worldState
	run := w.currentPartyCombat()
	if run == nil {
		return
	}
	group, leases := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || group.ID != run.selection.group.ID {
		return
	}
	for _, packet := range plan {
		if packet.Kind != 0 || packet.ID != 38 {
			continue
		}
		entity, ok := monsterDeathEntity(packet.Payload)
		if !ok {
			continue
		}
		event := partyDungeonDeath{w.activeDungeon.Room.Map, entity, w.activeDungeon.Unowned[entity]}
		if run.combat.appendDeath(event, w.partyRoomRevision) {
			// 队伍归属已经由 NetworkGroup(group.ID == run.selection.group.ID) 核过；
			// 不要再拿进本时冻结的 lease 逐条比对——成员重连后 Generation 变了，
			// 老快照会把他排除在唤醒之外，死亡事件留在队列里直到下一次别的唤醒。
			// 表现就是队员整场不掉东西，只有报告死亡的人有掉落。
			client.partyHub.WakeMembers(leases)
		}
	}
}

func (client *gameConnection) applyPartyDungeonCombat() error {
	w := client.worldState
	run := w.currentPartyCombat()
	if run == nil || !w.activeDungeon.Loaded {
		return nil
	}
	group, _ := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || group.ID != run.selection.group.ID {
		return nil
	}
	send := func(plan []outboundPacket) error {
		filtered := make([]outboundPacket, 0, len(plan))
		for _, packet := range plan {
			if packet.Kind != 1 || packet.ID != 39 {
				filtered = append(filtered, packet)
			}
		}
		return client.sendMonsterDeathPrefix(filtered)
	}
	for {
		entry, ok := run.combat.eventAt(w.partyCombatCursor)
		if !ok {
			return nil
		}
		if entry.move != nil {
			if err := client.applyPartyRoomMove(entry.move); err != nil {
				return err
			}
			w.partyCombatCursor++
			return nil
		}
		if entry.boss != nil {
			if entry.source != client.partyLease.Actor {
				request := *entry.boss
				request.Actor = client.partyLease.Actor
				plan, err := w.bossCheckDecoded(request, client.event)
				if err != nil {
					return err
				}
				// A boss check (CMD117) does not itself carry the native death
				// confirmation. The killer's N38 reaches peers only through the
				// party death channel; when the boss was reported solely as a
				// boss check, peers never receive N38 and their client keeps the
				// remaining room monsters alive and attacking (single-player is
				// unaffected because the killer's own N38 is always emitted).
				//
				// ★ 2026-12-01：这里原来补一条**空 N38**。它把实体标记为已死，
				// 于是后面到达的真实 N38 死亡事件被 `Dead[entity]` 直接跳过，
				// 队员整场掷不到 BOSS 地面掉落 —— 实机表现就是「只有队长掉落」，
				// 队员去捡队长那份又会被 Owned 拒绝成通用「背包已满」。
				// 改为让队员走完整的本地死亡路径：同样清场，但掉落按自己的
				// loot.Session 掷、Owner 写自己。bossCheck 与死亡路径都各自幂等。
				needAck := !w.deathSent[request.Target] && !w.activeDungeon.Dead[request.Target]
				if needAck {
					body := make([]byte, 64)
					binary.LittleEndian.PutUint32(body, uint32(request.Target))
					binary.LittleEndian.PutUint16(body[4:], w.role.WireID)
					drops, dropErr := w.monsterDeathInScene(body, client.event, nil, true)
					if dropErr != nil {
						return dropErr
					}
					plan = append(drops, plan...)
				} else {
					plan = w.prependPartyBossDeathAck(request.Target, plan)
				}
				if err := send(plan); err != nil {
					return err
				}
				client.event(map[string]any{"kind": "party_boss_check_applied", "party_id": run.selection.group.ID, "character_id": w.role.ID, "target": request.Target, "completed": w.activeDungeon.Completed(), "death_ack_prepended": needAck})
			}
			w.partyCombatCursor++
			continue
		}
		event := entry.death
		if w.activeDungeon.Dead[event.entity] {
			w.partyCombatCursor++
			continue
		}
		if event.mapID != w.activeDungeon.Room.Map {
			return fmt.Errorf("party death belongs to room %d, current room %d", event.mapID, w.activeDungeon.Room.Map)
		}
		killer := w.role.WireID
		if event.unowned {
			killer = 65535
		}
		body := make([]byte, 64)
		binary.LittleEndian.PutUint32(body, uint32(event.entity))
		binary.LittleEndian.PutUint16(body[4:], killer)
		plan, err := w.monsterDeathWithEmitter(body, client.event, send)
		if err != nil {
			return err
		}
		if err := send(plan); err != nil {
			return err
		}
		w.partyCombatCursor++
	}
}

// prependPartyBossDeathAck makes sure a peer that only received the boss check
// (CMD117) still sees the native N38 death confirmation, which is what drives
// the client to clear the boss room's remaining monsters. BossCheck itself
// carries no N38, and the killer's N38 only reaches peers through the party
// death channel; a boss reported solely as a CMD117 leaves peers with live,
// attacking monsters after the boss falls. Single-player is unaffected: the
// killer's own N38 is always emitted by monsterDeathInScene.
//
// Idempotent: a boss that was also reported through CMD39 has already marked
// deathSent, so no duplicate N38 is produced. ConfirmDeath and tryComplete are
// both idempotent and safe after BossCheck has established completionTarget.
func (w *worldSession) prependPartyBossDeathAck(target uint16, plan []outboundPacket) []outboundPacket {
	if w == nil || w.activeDungeon == nil || target == 0 || target == 65535 || w.deathSent[target] {
		return plan
	}
	if !w.activeDungeon.Dead[target] {
		w.activeDungeon.ConfirmDeath(uint32(target), 65535, w.role.WireID)
	}
	death := outboundPacket{"monster_death_confirmed", 0, 38, protocol.MonsterDeathConfirmed(target)}
	w.markMonsterDeathPacket(death)
	return append([]outboundPacket{death}, plan...)
}

func (client *gameConnection) handlePartyBossCheck(body []byte) ([]outboundPacket, error) {
	w := client.worldState
	run := w.currentPartyCombat()
	if run == nil {
		return w.bossCheck(body, client.event)
	}
	if err := client.applyPartyDungeonCombat(); err != nil {
		return nil, err
	}
	request, err := protocol.DecodeBossCheck(body)
	if err != nil {
		return nil, err
	}
	if !w.activeDungeon.Loaded || !client.partyMembershipCurrent(run.selection) {
		return nil, fmt.Errorf("party boss check requires a loaded room and current membership")
	}
	if err := w.activeDungeon.BossCheck(request, w.role.WireID); err != nil {
		return nil, err
	}
	client.publishPartyBossCheck(run, request)
	return w.finishBossCheck(client.event)
}

func (client *gameConnection) publishPartyBossCheck(run *partyDungeonRun, request protocol.BossCheckRequest) {
	w := client.worldState
	group, leases := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || group.ID != run.selection.group.ID {
		return
	}
	combat := &run.combat
	combat.mu.Lock()
	if combat.roomRevision != w.partyRoomRevision {
		revision := combat.roomRevision
		combat.mu.Unlock()
		client.event(map[string]any{"kind": "party_boss_check_revision_mismatch", "party_id": group.ID, "character_id": w.role.ID, "room_revision": w.partyRoomRevision, "shared_revision": revision})
		return
	}
	for i := len(combat.events) - 1; i >= 0 && combat.events[i].move == nil; i-- {
		if boss := combat.events[i].boss; boss != nil && boss.Target == request.Target {
			combat.mu.Unlock()
			return
		}
	}
	combat.events = append(combat.events, partyDungeonEvent{boss: &request, source: client.partyLease.Actor})
	combat.mu.Unlock()
	client.partyHub.WakeMembers(leases)
	client.event(map[string]any{"kind": "party_boss_check_published", "party_id": group.ID, "character_id": w.role.ID, "target": request.Target})
}

func (client *gameConnection) movePartyDungeonRoom(body []byte) (*dungeon.Session, []outboundPacket, error) {
	w := client.worldState
	run := w.currentPartyCombat()
	if run == nil {
		return w.moveDungeonRoom(body)
	}
	group, leases := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || group.ID != run.selection.group.ID || run.selection.members[client.partyLease.Actor] != client.partyLease {
		return nil, nil, fmt.Errorf("party room transition requires current run membership")
	}
	request, err := protocol.DecodeDungeonRoomTransition(body)
	if err != nil {
		return nil, nil, err
	}
	source := w.activeDungeon.Room.Map
	for {
		if err := client.applyPartyDungeonCombat(); err != nil {
			return nil, nil, err
		}
		if w.activeDungeon.Room.Map != source {
			// Another member already committed this room transition; its event
			// has now been applied locally and the duplicate door request is done.
			return nil, nil, nil
		}
		if !w.activeDungeon.Loaded {
			return nil, nil, fmt.Errorf("party room has not loaded")
		}
		run.combat.mu.Lock()
		if w.partyCombatCursor < len(run.combat.events) {
			queued := run.combat.events[w.partyCombatCursor]
			run.combat.mu.Unlock()
			if queued.move != nil && queued.move.source == source && queued.move.request == request {
				return nil, nil, client.applyPartyDungeonCombat()
			}
			continue
		}
		if w.partyCombatCursor != len(run.combat.events) {
			run.combat.mu.Unlock()
			return nil, nil, fmt.Errorf("party room cursor is ahead of shared run")
		}
		next, plan, err := w.moveDungeonRoomDecoded(request)
		if err != nil {
			run.combat.mu.Unlock()
			return nil, nil, err
		}
		move := &partyDungeonMove{source: source, target: next.Room.Map, seed: w.lastPartyRoomSeed, request: request}
		run.combat.events = append(run.combat.events, partyDungeonEvent{move: move})
		run.combat.roomRevision++
		w.partyRoomRevision = run.combat.roomRevision
		w.partyCombatCursor++
		run.combat.mu.Unlock()
		client.partyHub.WakeMembers(leases)
		return next, plan, nil
	}
}

func (client *gameConnection) applyPartyRoomMove(move *partyDungeonMove) error {
	w := client.worldState
	if w.activeDungeon.Room.Map != move.source {
		return fmt.Errorf("party transition starts in room %d, current room %d", move.source, w.activeDungeon.Room.Map)
	}
	w.partyRoomSeed = &move.seed
	next, plan, err := w.moveDungeonRoomDecoded(move.request)
	w.partyRoomSeed = nil
	if err != nil {
		return err
	}
	if next.Room.Map != move.target {
		return fmt.Errorf("party transition target %d differs from authoritative room %d", next.Room.Map, move.target)
	}
	packets := plan[:0]
	for _, packet := range plan {
		if packet.Kind != 1 || packet.ID != 45 {
			packets = append(packets, packet)
		}
	}
	if err := client.sendPlan(packets, client.logWorldResponseBody); err != nil {
		return err
	}
	w.activeDungeon = next
	w.partyRoomRevision++
	w.completionSent, w.resultSent = false, false
	w.completionErr = nil
	return nil
}
