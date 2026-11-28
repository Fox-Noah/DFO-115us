package main

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"dfolan/internal/quest"
	"fmt"
	"time"
)

func (w *worldSession) questInteractionAccepted(ctx context.Context, id uint16) ([]outboundPacket, error) {
	active, err := w.quests.Active(ctx, w.role)
	if err != nil {
		return nil, err
	}
	for _, q := range active {
		if q.ID == id {
			scenePlan, err := w.completeTownArrivalCinematic(q)
			if err != nil {
				return nil, err
			}
			body, err := protocol.QuestInteractionAccepted(id, q.Progress)
			if err != nil {
				return nil, err
			}
			// CMD33 changes this live quest in place. The native progress
			// update continues its NPC dialogue; NOTI291 would replace that
			// object and NOTI21 would rebuild its quest UI while it is open.
			// GF quests 3192/3194/3195 send only ACK33 here, then refresh
			// offers after CMD34 commits the completion and reward.
			scenePlan = append(scenePlan, outboundPacket{"quest_interaction_accepted", 1, 33, body})
			return scenePlan, nil
		}
	}
	return nil, fmt.Errorf("quest interaction is not owned")
}
func (w *worldSession) localQuestInteraction(r protocol.QuestInteractionRequest) ([]outboundPacket, bool, error) {
	d, err := w.quests.Catalog.Definition(uint32(r.ID))
	if err != nil {
		return nil, false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if q, ok := quest.Question(d); ok {
		if r.GoalMask != 0 || w.activeDungeon != nil || w.service == nil || !w.service.HasNPC(w.state.Position, q.NPC) {
			return nil, true, fmt.Errorf("question requires source NPC in owned town")
		}
		if err = w.quests.AnswerQuestion(ctx, w.role, r.ID, r.Answer, q.NPC); err != nil {
			return nil, true, err
		}
		plan, err := w.questInteractionAccepted(ctx, r.ID)
		return plan, true, err
	}
	if objective, ok := quest.SeekMeet(d); ok {
		if r.Answer != 0 {
			return nil, true, fmt.Errorf("non-question contains an answer")
		}
		var npc uint32
		if r.GoalMask == 0x20 {
			if w.activeDungeon != nil {
				if w.dungeons == nil {
					return nil, true, fmt.Errorf("owned dungeon source unavailable")
				}
				script, err := w.dungeons.MapScript(w.activeDungeon.Room.Map)
				if err != nil {
					return nil, true, err
				}
				_, err = w.quests.SceneNPCTrigger(ctx, w.role, w.activeDungeon, map[uint32]catalog.ScriptRecord{w.activeDungeon.Room.Map: script}, r.ID)
				if err != nil {
					return nil, true, err
				}
				plan, err := w.questInteractionAccepted(ctx, r.ID)
				return plan, true, err
			}
			if w.service == nil || !w.service.HasNPC(w.state.Position, objective.NPC) {
				return nil, true, fmt.Errorf("meeting NPC absent from owned town")
			}
			npc = objective.NPC
		}
		if err = w.quests.SeekMeetInteraction(ctx, w.role, r.ID, r.GoalMask, npc); err != nil {
			return nil, true, err
		}
		plan, err := w.questInteractionAccepted(ctx, r.ID)
		return plan, true, err
	}
	if r.GoalMask != 0 || r.Answer != 0 {
		return nil, true, fmt.Errorf("unsupported ordinary quest fields")
	}
	if d.Kind == "[meet npc]" && w.activeDungeon != nil {
		if w.dungeons == nil {
			return nil, true, fmt.Errorf("owned dungeon source unavailable")
		}
		script, err := w.dungeons.MapScript(w.activeDungeon.Room.Map)
		if err != nil {
			return nil, true, err
		}
		_, err = w.quests.SceneNPCTrigger(ctx, w.role, w.activeDungeon, map[uint32]catalog.ScriptRecord{w.activeDungeon.Room.Map: script}, r.ID)
		if err != nil {
			return nil, true, err
		}
		plan, err := w.questInteractionAccepted(ctx, r.ID)
		return plan, true, err
	}
	active, err := w.quests.Active(ctx, w.role)
	if err != nil {
		return nil, true, err
	}
	for _, q := range active {
		if q.ID == r.ID && q.Progress == 0 {
			plan, err := w.questInteractionAccepted(ctx, r.ID)
			return plan, true, err
		}
	}
	return nil, false, nil
}
