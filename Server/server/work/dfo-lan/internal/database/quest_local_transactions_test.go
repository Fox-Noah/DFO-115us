package database

import (
	"context"
	"dfolan/internal/quest"
	"dfolan/internal/savecontract"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var _ quest.LocalStore = (*Store)(nil)
var _ quest.LocalRewardStore = (*Store)(nil)

func localQuestFixture(t *testing.T) (*Store, context.Context, Character) {
	t.Helper()
	s, ctx := sqlcTestStore(t)
	account, e := s.DevelopmentAccount(ctx, "local-quest")
	if e != nil {
		t.Fatal(e)
	}
	role, e := s.CreateCharacter(ctx, Character{AccountID: account, Name: "LocalQuest", ConfigVersion: savecontract.Identity(), Request: []byte("quest"), State: json.RawMessage(`{"level":30,"gold":10,"unknown":{"keep":true}}`)}, 24)
	if e != nil {
		t.Fatal(e)
	}
	return s, ctx, role
}
func localQuestProgress(t *testing.T, s *Store, ctx context.Context, id int64, qid uint16) uint32 {
	t.Helper()
	var n uint32
	if e := s.localQuestQueryRow(ctx, `SELECT progress FROM character_quests WHERE character_id=?1 AND quest_id=?2`, id, qid).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}
func TestLocalQuestAnswersAtomicRewardAndPrerequisites(t *testing.T) {
	s, ctx, c := localQuestFixture(t)
	a, id := c.AccountID, c.ID
	model := QuestQuestionPrefix + "fixture"
	if _, e := s.AcceptLocalQuestGroups(ctx, a, id, 100, 1, 100, nil, 1, model); e != nil {
		t.Fatal(e)
	}
	if e := s.RecordQuestAnswer(ctx, a, id, 100, 1, 2, model, nil); e != nil {
		t.Fatal(e)
	}
	currentModel := model + "-edited-text"
	if e := s.RecordQuestAnswer(ctx, a, id, 100, 1, 2, currentModel, nil); e != nil {
		t.Fatal("same choice rejected after text edit", e)
	}
	if e := s.RecordQuestAnswer(ctx, a, id, 100, 0, 2, model, nil); e == nil {
		t.Fatal("choice replacement accepted")
	}
	apply := func(c Character) (json.RawMessage, json.RawMessage, error) {
		return json.RawMessage(`{"level":30,"gold":20,"unknown":{"keep":true}}`), json.RawMessage(`{"gold":10}`), nil
	}
	calls := 0
	reward, e := s.CommitLocalQuestReward(ctx, a, id, 100, currentModel, "question-reward", func(c Character) (json.RawMessage, json.RawMessage, error) { calls++; return apply(c) })
	if e != nil || !reward.Applied {
		t.Fatalf("reward: %+v %v", reward, e)
	}
	reward, e = s.CommitLocalQuestReward(ctx, a, id, 100, currentModel, "question-reward", func(c Character) (json.RawMessage, json.RawMessage, error) { calls++; return apply(c) })
	if e != nil || reward.Applied || calls != 1 {
		t.Fatalf("replay applied %v calls %d err %v", reward.Applied, calls, e)
	}
	cond := &QuestAcceptanceConditions{Answers: []QuestAnswerRequirement{{Quest: 100, Answer: 0, Model: model}}}
	if _, e = s.AcceptQuestBundleConditioned(ctx, a, id, 101, 1, 100, nil, 1, "single", nil, cond); e == nil {
		t.Fatal("wrong answer prerequisite accepted")
	}
	cond.Answers[0].Answer = 1
	if _, e = s.AcceptQuestBundleConditioned(ctx, a, id, 101, 1, 100, nil, 1, "single", nil, cond); e != nil {
		t.Fatal(e)
	}
	answers, e := s.CompletedQuestAnswers(ctx, a, id)
	if e != nil || answers[100].Answer != 1 {
		t.Fatalf("answers %v %v", answers, e)
	}
}
func TestLocalQuestBundleDeathDedupAndHuntTargets(t *testing.T) {
	s, ctx, c := localQuestFixture(t)
	a, id := c.AccountID, c.ID
	kids := []QuestAcceptance{{ID: 201, Initial: 3, Model: "hunt"}, {ID: 202, Initial: 1, Model: "count"}}
	if _, e := s.AcceptQuestBundle(ctx, a, id, 200, 1, 100, nil, 2, "composite", kids); e != nil {
		t.Fatal(e)
	}
	started := time.Now().Add(time.Second)
	run := strings.Repeat("a", 32)
	targets := QuestTargetMatch{Quest: kids[0], Goal: 0, Amount: 2}
	changed, e := s.RecordQuestEnemyDeath(ctx, a, id, run, 1, started, []QuestAcceptance{kids[1]}, targets)
	if e != nil || !changed {
		t.Fatalf("death %v %v", changed, e)
	}
	changed, e = s.RecordQuestEnemyDeath(ctx, a, id, run, 1, started, []QuestAcceptance{kids[1]}, targets)
	if e != nil || changed {
		t.Fatalf("duplicate %v %v", changed, e)
	}
	if n := localQuestProgress(t, s, ctx, id, 201); n != 2 {
		t.Fatal(n)
	}
	if e = s.RefreshDependentQuest(ctx, a, id, 200, "composite", kids); e != nil {
		t.Fatal(e)
	}
	if n := localQuestProgress(t, s, ctx, id, 200); n != 1 {
		t.Fatal(n)
	}
	if e = s.abandonQuestBundle(ctx, a, id, 201); e == nil {
		t.Fatal("child abandonment accepted")
	}
	if e = s.abandonQuestBundle(ctx, a, id, 200); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AcceptQuestBundle(ctx, a, id, 200, 1, 100, nil, 2, "composite", kids); e != nil {
		t.Fatal(e)
	}
	changed, e = s.RecordQuestEnemyDeath(ctx, a, id, run, 1, started, kids)
	if e != nil || changed {
		t.Fatalf("receipt reused after abandonment %v %v", changed, e)
	}
	if n := localQuestProgress(t, s, ctx, id, 201); n != 3 {
		t.Fatal(n)
	}
}
func TestLocalQuestSequenceSettlementRollbackAndNextActivation(t *testing.T) {
	s, ctx, c := localQuestFixture(t)
	a, id := c.AccountID, c.ID
	plan := QuestSequencePlan{Parent: 300, Model: QuestSequencePrefix + "fixture", Steps: []QuestSequenceStep{{QuestAcceptance: QuestAcceptance{ID: 301, Initial: 1, Model: "room"}, RewardModel: "step1"}, {QuestAcceptance: QuestAcceptance{ID: 302, Initial: 1, Model: "npc"}, RewardModel: "step2"}}}
	if _, e := s.AcceptSequentialQuest(ctx, a, id, 1, 100, nil, plan); e != nil {
		t.Fatal(e)
	}
	if _, e := s.OwnedDependentQuest(ctx, a, id, 302, 300); e == nil {
		t.Fatal("future step accepted")
	}
	if _, e := s.RecordQuestSequenceRoomClear(ctx, a, id, strings.Repeat("b", 32), 1, "room", 301, plan, time.Now().Add(time.Second)); e != nil {
		t.Fatal(e)
	}
	fail := errors.New("full bag")
	if _, e := s.CommitLocalQuestSequenceReward(ctx, a, id, 301, "room", "step1", plan, func(Character, json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
		return nil, nil, nil, fail
	}); !errors.Is(e, fail) {
		t.Fatal(e)
	}
	if _, e := s.OwnedDependentQuest(ctx, a, id, 302, 300); e == nil {
		t.Fatal("failed reward activated next")
	}
	apply := func(c Character, m json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
		return c.State, m, json.RawMessage(`{"paid":true}`), nil
	}
	reward, e := s.CommitLocalQuestSequenceReward(ctx, a, id, 301, "room", "step1", plan, apply)
	if e != nil || !reward.Applied {
		t.Fatalf("step1 %+v %v", reward, e)
	}
	if _, e = s.OwnedDependentQuest(ctx, a, id, 302, 300); e != nil {
		t.Fatal(e)
	}
	if n := localQuestProgress(t, s, ctx, id, 300); n != 1 {
		t.Fatal(n)
	}
	reward, e = s.CommitLocalQuestSequenceReward(ctx, a, id, 301, "room", "step1", plan, apply)
	if e != nil || reward.Applied {
		t.Fatalf("step replay %+v %v", reward, e)
	}
}
func TestLocalQuestTriggerPackedAndDungeonReceiptEligibility(t *testing.T) {
	s, ctx, c := localQuestFixture(t)
	a, id := c.AccountID, c.ID
	if _, e := s.AcceptLocalQuestGroups(ctx, a, id, 400, 1, 100, nil, 1|(1<<9), QuestSeekMeetProgressModel); e != nil {
		t.Fatal(e)
	}
	changed, e := s.RefreshQuestTriggerObjectives(ctx, a, id, []QuestTriggerObjective{{ID: 400, Model: QuestSeekMeetProgressModel, Advance: func(Character, json.RawMessage, uint32) (uint32, error) { return 1 << 9, nil }}})
	if e != nil || len(changed) != 1 || localQuestProgress(t, s, ctx, id, 400) != 1<<9 {
		t.Fatalf("packed %v %v", changed, e)
	}
	if _, e = s.AcceptLocalQuestGroups(ctx, a, id, 401, 1, 100, nil, 1, "dungeon"); e != nil {
		t.Fatal(e)
	}
	run := strings.Repeat("c", 32)
	ok, e := s.RecordQuestDungeonObjective(ctx, a, id, run, time.Now().Add(-time.Hour), 401, "dungeon")
	if e != nil || ok {
		t.Fatalf("retrospective run %v %v", ok, e)
	}
	ok, e = s.RecordQuestDungeonObjective(ctx, a, id, run, time.Now().Add(time.Second), 401, "dungeon")
	if e != nil || !ok {
		t.Fatalf("eligible run %v %v", ok, e)
	}
}
func TestLocalQuestItemUseWorldAtomicAndReplay(t *testing.T) {
	s, ctx, c := localQuestFixture(t)
	a, id := c.AccountID, c.ID
	if _, e := s.AcceptLocalQuestGroups(ctx, a, id, 500, 1, 100, nil, 1, "use-airship"); e != nil {
		t.Fatal(e)
	}
	old, e := s.LoadWorld(ctx, a, id, 0, WorldPosition{Town: 1}, savecontract.Identity())
	if e != nil {
		t.Fatal(e)
	}
	received := time.Now().Add(time.Second)
	source := QuestItemUseSource{Template: 42, Action: 206, Slot: 69}
	callbacks := 0
	apply := func(c Character, w WorldState) (WorldPosition, error) {
		callbacks++
		return WorldPosition{Town: 2, Area: 3}, nil
	}
	out, e := s.CommitQuestItemUse(ctx, a, id, 500, "use-airship", old, received, source, apply)
	if e != nil || !out.Applied || out.World.Position.Town != 2 || out.World.Revision != old.Revision+1 {
		t.Fatalf("world %+v %v", out, e)
	}
	out, e = s.CommitQuestItemUse(ctx, a, id, 500, "use-airship", old, received, source, apply)
	if e != nil || out.Applied || callbacks != 1 {
		t.Fatalf("replay %+v calls %d %v", out, callbacks, e)
	}
	if n := localQuestProgress(t, s, ctx, id, 500); n != 0 {
		t.Fatal(n)
	}
}

func TestLocalQuestLegacySeekMeetSequencePlanPreservesChildAndReceipt(t *testing.T) {
	for _, completed := range []bool{false, true} {
		label := "active"
		if completed {
			label = "completed"
		}
		t.Run(label, func(t *testing.T) {
			s, ctx, c := localQuestFixture(t)
			a, id := c.AccountID, c.ID
			plan := QuestSequencePlan{Parent: 600, Model: QuestSequencePrefix + "legacy", Steps: []QuestSequenceStep{{QuestAcceptance: QuestAcceptance{ID: 601, Initial: 1, Model: QuestSeekMeetProgressModel}, RewardModel: "same-reward"}}}
			if _, e := s.AcceptSequentialQuest(ctx, a, id, 1, 100, nil, plan); e != nil {
				t.Fatal(e)
			}
			if completed {
				if _, e := s.CompleteLocalQuestObjective(ctx, a, id, 601, QuestSeekMeetProgressModel); e != nil {
					t.Fatal(e)
				}
				if _, e := s.CommitLocalQuestReward(ctx, a, id, 601, QuestSeekMeetProgressModel, "same-reward", func(c Character) (json.RawMessage, json.RawMessage, error) {
					return c.State, json.RawMessage(`{"kept":true}`), nil
				}); e != nil {
					t.Fatal(e)
				}
			}
			var before, after json.RawMessage
			if completed {
				if e := s.localQuestQueryRow(ctx, `SELECT receipt FROM character_quest_rewards WHERE character_id=?1 AND quest_id=601`, id).Scan(&before); e != nil {
					t.Fatal(e)
				}
			}
			progress := localQuestProgress(t, s, ctx, id, 601)
			plan.Steps[0].Initial = 1 | (1 << 9)
			if _, e := s.AcceptSequentialQuest(ctx, a, id, 1, 100, nil, plan); e != nil {
				t.Fatal(e)
			}
			if got := localQuestProgress(t, s, ctx, id, 601); got != progress {
				t.Fatalf("child progress changed %d -> %d", progress, got)
			}
			if completed {
				if e := s.localQuestQueryRow(ctx, `SELECT receipt FROM character_quest_rewards WHERE character_id=?1 AND quest_id=601`, id).Scan(&after); e != nil {
					t.Fatal(e)
				}
				if string(before) != string(after) {
					t.Fatalf("receipt changed %s -> %s", before, after)
				}
			}
			plan.Model = QuestSequencePrefix + "current-id-order"
			plan.Steps[0].RewardModel = "different-reward"
			if e := s.RefreshQuestSequence(ctx, a, id, plan); e != nil {
				t.Fatal("login metadata refresh", e)
			}
			if got := localQuestProgress(t, s, ctx, id, 601); got != progress {
				t.Fatalf("metadata reset progress %d -> %d", progress, got)
			}
			if completed {
				if e := s.localQuestQueryRow(ctx, `SELECT receipt FROM character_quest_rewards WHERE character_id=?1 AND quest_id=601`, id).Scan(&after); e != nil || string(before) != string(after) {
					t.Fatalf("metadata changed receipt %s %v", after, e)
				}
			}

			if completed {
				if _, e := s.CommitLocalQuestSequenceReward(ctx, a, id, 600, plan.Model, "parent-reward", plan, func(c Character, m json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
					return c.State, m, json.RawMessage(`{"parent":true}`), nil
				}); e != nil {
					t.Fatal(e)
				}
				if e := s.RefreshQuestSequence(ctx, a, id, plan); e == nil {
					t.Fatal("completed parent reopened")
				}
			}
			plan.Steps[0].ID = 602
			if _, e := s.AcceptSequentialQuest(ctx, a, id, 1, 100, nil, plan); e == nil {
				t.Fatal("child structure change silently accepted")
			}

		})
	}
}

func TestLocalQuestMaterialsAtomicRollbackReplayAndReversibleReadiness(t *testing.T) {
	s, ctx, c := localQuestFixture(t)
	a, id := c.AccountID, c.ID
	pool := s.engine.(*sqliteEngine).db
	if _, e := pool.ExecContext(ctx, `INSERT INTO account_material_storage(account_id,counts) VALUES(?1,?2)`, a, json.RawMessage(`{"100":4}`)); e != nil {
		t.Fatal(e)
	}
	if _, e := s.AcceptLocalQuestGroups(ctx, a, id, 700, 1, 100, nil, 1, "items"); e != nil {
		t.Fatal(e)
	}
	check := QuestItemObjective{ID: 700, Model: "items", Ready: func(Character, json.RawMessage) (bool, error) { return true, nil }}
	if _, e := s.RefreshItemQuestObjectives(ctx, a, id, []QuestItemObjective{check}); e != nil {
		t.Fatal(e)
	}
	if n := localQuestProgress(t, s, ctx, id, 700); n != 0 {
		t.Fatal(n)
	}
	check.Ready = func(Character, json.RawMessage) (bool, error) { return false, nil }
	if _, e := s.RefreshItemQuestObjectives(ctx, a, id, []QuestItemObjective{check}); e != nil {
		t.Fatal(e)
	}
	if n := localQuestProgress(t, s, ctx, id, 700); n != 1 {
		t.Fatal("item readiness never reverted", n)
	}
	if _, e := s.CompleteLocalQuestObjective(ctx, a, id, 700, "items"); e != nil {
		t.Fatal(e)
	}
	callbacks := 0
	apply := func(c Character, m json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
		callbacks++
		var counts map[string]uint32
		if e := json.Unmarshal(m, &counts); e != nil {
			return nil, nil, nil, e
		}
		if counts["100"] < 2 {
			return nil, nil, nil, errors.New("not enough materials")
		}
		counts["100"] -= 2
		raw, _ := json.Marshal(counts)
		return c.State, raw, json.RawMessage(`{"consumed":2}`), nil
	}
	out, e := s.CommitQuestRewardWithMaterials(ctx, a, id, 700, "items", "reward", apply)
	if e != nil || !out.Applied {
		t.Fatalf("material reward %+v %v", out, e)
	}
	out, e = s.CommitQuestRewardWithMaterials(ctx, a, id, 700, "items", "reward", apply)
	if e != nil || out.Applied || callbacks != 1 {
		t.Fatalf("material replay %+v callbacks %d err %v", out, callbacks, e)
	}
	var raw json.RawMessage
	if e := s.localQuestQueryRow(ctx, `SELECT counts FROM account_material_storage WHERE account_id=?1`, a).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var counts map[string]uint32
	_ = json.Unmarshal(raw, &counts)
	if counts["100"] != 2 {
		t.Fatal("consumption did not commit once", counts)
	}
	if _, e := s.AcceptLocalQuestGroups(ctx, a, id, 701, 1, 100, nil, 0, "items"); e != nil {
		t.Fatal(e)
	}
	if _, e := s.CommitQuestRewardWithMaterials(ctx, a, id, 701, "items", "reward", func(Character, json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
		return nil, json.RawMessage(`{"100":0}`), json.RawMessage(`{"consumed":2}`), nil
	}); e == nil {
		t.Fatal("invalid reward accepted")
	}
	if e := s.localQuestQueryRow(ctx, `SELECT counts FROM account_material_storage WHERE account_id=?1`, a).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	_ = json.Unmarshal(raw, &counts)
	if counts["100"] != 2 {
		t.Fatal("failed reward spent materials", counts)
	}
}

func TestLocalQuestConcurrentRewardReplayPaysOnce(t *testing.T) {
	s, ctx, c := localQuestFixture(t)
	a, id := c.AccountID, c.ID
	if _, e := s.AcceptLocalQuestGroups(ctx, a, id, 800, 1, 100, nil, 0, "ready"); e != nil {
		t.Fatal(e)
	}
	var callbacks, applied atomic.Int32
	var wg sync.WaitGroup
	failures := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, e := s.CommitLocalQuestReward(ctx, a, id, 800, "ready", "fixture", func(c Character) (json.RawMessage, json.RawMessage, error) {
				callbacks.Add(1)
				return json.RawMessage(`{"level":30,"gold":20}`), json.RawMessage(`{"gold":10}`), nil
			})
			if e != nil {
				failures <- e
			}
			if out.Applied {
				applied.Add(1)
			}
		}()
	}
	wg.Wait()
	close(failures)
	for e := range failures {
		t.Error(e)
	}
	if callbacks.Load() != 1 || applied.Load() != 1 {
		t.Fatalf("callbacks %d paid %d", callbacks.Load(), applied.Load())
	}
	var state json.RawMessage
	if e := s.localQuestQueryRow(ctx, `SELECT state FROM characters WHERE id=?1`, id).Scan(&state); e != nil {
		t.Fatal(e)
	}
	var saved struct {
		Gold uint32 `json:"gold"`
	}
	_ = json.Unmarshal(state, &saved)
	if saved.Gold != 20 {
		t.Fatal("saved gold", saved.Gold)
	}
}
