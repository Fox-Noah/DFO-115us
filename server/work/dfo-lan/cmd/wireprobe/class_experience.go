package main

import (
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"fmt"
)

func (client *gameConnection) dispatchClassExperience(req *clientRequest) dispatchAction {
	w := client.worldState
	if !client.bootstrapped || w == nil || w.role.ID == 0 || w.role.ID != client.selectedCharacterID || req.frame.Type != 1 {
		return dispatchNext
	}
	if !w.classExperience {
		if req.frame.ID != 15 {
			return dispatchNext
		}
		id, err := protocol.DecodeDungeonGate(req.plaintext)
		if err != nil || id != dungeon.ClassExperienceDungeon {
			return dispatchNext
		}
		if !req.verified {
			return dispatchHandled
		}
		if w.activeDungeon != nil || w.dungeons == nil || !dungeon.IsClassExperience(*w.dungeons, id) {
			if client.output.send(1, 15, protocol.Refusal(4)) != nil {
				return dispatchClose
			}
			return dispatchHandled
		}
		w.classExperience = true
		w.selectingDungeon = true
		w.approvedDungeonGate = id
		w.advancementCommandReset = advancementCommandReset{}
		return client.sendClassExperience([]outboundPacket{
			{"class_experience_gate_ack", 1, 15, []byte{1}},
			{"class_experience_selection", 0, 27, protocol.EnterDungeonSelection()},
		})
	}
	if !req.verified {
		return dispatchHandled
	}
	switch req.frame.ID {
	case 16:
		selection, err := protocol.DecodeDungeonSelection(req.plaintext)
		if err != nil || w.activeDungeon != nil || !w.selectingDungeon || w.approvedDungeonGate != dungeon.ClassExperienceDungeon {
			return client.refuseClassExperience(16, fmt.Errorf("class experience has no owned selection"))
		}
		session, err := dungeon.SelectClassExperience(*w.dungeons, selection)
		if err != nil {
			return client.refuseClassExperience(16, err)
		}
		seed, err := randomSeed()
		if err != nil {
			return dispatchClose
		}
		start, err := w.startMapPacket(session, protocol.StartMapState{Position: session.Maze.Start, Seed: seed, Map: session.Room.Map, Monsters: session.Monsters})
		if err != nil {
			return client.refuseClassExperience(16, err)
		}
		plan := []outboundPacket{{"class_experience_select_ack", 1, 16, []byte{1}}}
		if w.soloPartyBootstrap {
			party, err := protocol.SoloPartyInfo(w.role.WireID)
			if err != nil {
				return dispatchClose
			}
			plan = append(plan, outboundPacket{"class_experience_party", 0, 9, party})
		}
		plan = append(plan,
			outboundPacket{"class_experience_dungeon", 0, 28, protocol.DungeonInfo(protocol.DungeonInfoState{ID: selection.ID, Maze: session.Maze.Index, Boss: session.Maze.Boss})},
			outboundPacket{"class_experience_map", 0, 29, start})
		w.activeDungeon = session
		w.selectingDungeon = false
		w.approvedDungeonGate = 0
		w.leaveScene()
		result := client.sendClassExperience(plan)
		if result == dispatchHandled && w.soloPartyBootstrap {
			w.soloPartyReady = true
		}
		return result
	case 37:
		if w.activeDungeon == nil || len(req.plaintext) != 16 {
			return client.refuseClassExperience(37, fmt.Errorf("class experience loading has no room"))
		}
		for _, b := range req.plaintext {
			if b != 0 {
				return client.refuseClassExperience(37, fmt.Errorf("invalid class experience loading"))
			}
		}
		state, err := protocol.UserState(w.role.WireID, protocol.UserStateDungeon)
		if err != nil {
			return dispatchClose
		}
		w.activeDungeon.Loaded = true
		return client.sendClassExperience([]outboundPacket{
			{"class_experience_loading_ack", 1, 37, []byte{1}},
			{"class_experience_actor_state", 0, 3, state},
			{"class_experience_loaded", 0, 30, protocol.DungeonLoaded()},
		})
	case 42, 132:
		if len(req.plaintext) != 0 {
			return dispatchHandled
		}
		return client.returnFromClassExperience(req.frame.ID)
	case 777, 1881:
		// An explicit permanent job confirmation leaves the temporary actor
		// first, then goes through the ordinary owned-character transaction.
		if result := client.returnFromClassExperience(132); result == dispatchClose {
			return result
		}
		return dispatchNext
	case 3, 7, 1301:
		// Closing the session cannot commit a trial build or move the town origin.
		w.classExperience = false
		w.activeDungeon = nil
		w.selectingDungeon = false
		w.approvedDungeonGate = 0
		return dispatchNext
	case 331, 332:
		// These mutate the native temporary command manager only. The common
		// result callback releases its pending operation; no owned data changes.
		return client.sendClassExperience([]outboundPacket{{"class_experience_commands_ack", 1, req.frame.ID, []byte{1, 0, 0}}})
	case 1706, 2178:
		return dispatchNext // connection security/auxiliary traffic
	default:
		// Trial combat/skills/targets are native local operations. In particular,
		// never feed trial kills, inventory or skill edits into persistent domains.
		return dispatchHandled
	}
}

func (client *gameConnection) sendClassExperience(plan []outboundPacket) dispatchAction {
	if client.sendPlan(plan, func(p outboundPacket) {
		client.event(map[string]any{"kind": p.Name, "id": p.ID, "character_id": client.selectedCharacterID})
	}) != nil {
		return dispatchClose
	}
	return dispatchHandled
}

func (client *gameConnection) refuseClassExperience(id uint16, err error) dispatchAction {
	client.event(map[string]any{"kind": "class_experience_refused", "id": id, "error": err.Error()})
	if client.output.send(1, id, protocol.Refusal(4)) != nil {
		return dispatchClose
	}
	return client.returnFromClassExperience(132)
}

func (client *gameConnection) returnFromClassExperience(id uint16) dispatchAction {
	w := client.worldState
	w.activeDungeon = nil
	w.selectingDungeon = true
	plan, err := w.returnFromDungeonSelection(nil)
	if err != nil {
		client.event(map[string]any{"kind": "class_experience_return_failed", "error": err.Error()})
		return dispatchClose
	}
	if id == 42 {
		plan = append([]outboundPacket{{"class_experience_leave_ack", 1, 42, []byte{1}}}, plan...)
	}
	if client.sendClassExperience(plan) == dispatchClose {
		return dispatchClose
	}
	w.classExperience = false
	w.selectingDungeon = false
	w.approvedDungeonGate = 0
	w.advancementCommandReset = advancementCommandReset{}
	if client.characters != nil {
		return client.refreshSavedSkillCommands()
	}
	return dispatchHandled
}
