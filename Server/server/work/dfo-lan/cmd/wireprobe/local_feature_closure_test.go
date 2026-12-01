package main

import (
	"context"
	"dfolan/internal/achievement"
	"dfolan/internal/database"
	"encoding/binary"
	"encoding/json"
	"testing"
)

type localAchievementReceiptStore struct {
	role database.Character
	keys map[string]bool
}

func (s *localAchievementReceiptStore) CommitAchievement(_ context.Context, _, _ int64, _, key string, apply func(database.Character) (json.RawMessage, json.RawMessage, error)) (database.Character, bool, error) {
	if s.keys[key] {
		return s.role, false, nil
	}
	state, _, err := apply(s.role)
	if err != nil {
		return s.role, false, err
	}
	s.role.State, s.keys[key] = state, true
	return s.role, true, nil
}

func TestQuestAchievementPersistsWithoutIncrementalPush(t *testing.T) {
	store := &localAchievementReceiptStore{role: database.Character{ID: 7, AccountID: 3, State: json.RawMessage(`{"future":{"keep":true}}`)}, keys: map[string]bool{}}
	client := &gameConnection{worldState: &worldSession{role: store.role}, gatewayRuntime: &gatewayRuntime{achievementService: achievement.NewService(store)}}
	for i := 0; i < 2; i++ {
		plan, err := client.applyAchievementEvent(achievement.Event{Kind: achievement.KindQuestCompleted, Key: "quest:31"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan) != 0 {
			t.Fatalf("quest completion emitted incremental frames: %v", plan)
		}
	}
	st, err := achievement.DecodeState(client.worldState.role.State)
	if err != nil || st.Value(1101035) != 1 {
		t.Fatalf("persisted counter: %v %v", st.Value(1101035), err)
	}
	request := make([]byte, 16)
	binary.LittleEndian.PutUint32(request, 1101035)
	plan, tracked, err := client.achievementTriggerPackets(request)
	if err != nil || !tracked || len(plan) != 1 || binary.LittleEndian.Uint32(plan[0].Payload[5:]) != 1 {
		t.Fatalf("read-only consumer: %v %v %v", plan, tracked, err)
	}
}

func TestAuxiliaryLocalReplyKeeps48AndDefersOwnedCommands(t *testing.T) {
	body, ok := auxiliaryReply(48, []byte{7})
	if !ok || len(body) != 8 || body[0] != 1 || body[1] != 7 {
		t.Fatalf("CMD48 local reply: %x %v", body, ok)
	}
	for _, id := range []uint16{1421, 2420, 782, 680, 1418} {
		if _, ok := auxiliaryReply(id, nil); ok {
			t.Fatalf("CMD%d shadowed its upstream state owner", id)
		}
	}
}
