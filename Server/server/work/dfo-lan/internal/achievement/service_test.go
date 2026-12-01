package achievement

import (
	"context"
	"dfolan/internal/database"
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

// fakeStore emulates database.Store.CommitAchievement offline: the character row
// lock becomes a mutex and the once-only event key becomes a map, so every
// guarantee the domain relies on is exercised without PostgreSQL.
type fakeStore struct {
	mu      sync.Mutex
	roles   map[int64]database.Character
	applied map[string]json.RawMessage
	calls   int
	fail    error
}

func newFakeStore(state json.RawMessage) *fakeStore {
	return &fakeStore{
		roles:   map[int64]database.Character{7: {ID: 7, AccountID: 3, State: state}},
		applied: map[string]json.RawMessage{},
	}
}

func (f *fakeStore) CommitAchievement(ctx context.Context, account, characterID int64, version, actionKey string,
	apply func(database.Character) (json.RawMessage, json.RawMessage, error)) (database.Character, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.fail != nil {
		return database.Character{}, false, f.fail
	}
	if _, ok := f.applied[actionKey]; ok {
		return f.roles[characterID], false, nil
	}
	role := f.roles[characterID]
	state, outcome, e := apply(role)
	if e != nil {
		return role, false, e
	}
	role.State = state
	f.roles[characterID] = role
	f.applied[actionKey] = outcome
	return role, true, nil
}

func TestApplySellCountsEverySoldItem(t *testing.T) {
	// Capture: one CMD22 carrying 16 slots produced values 1..16 for 5502001.
	svc := NewService(newFakeStore(json.RawMessage(`{}`)))
	res, e := svc.Apply(context.Background(), database.Character{ID: 7, AccountID: 3}, Event{Kind: KindItemSold, Key: "sell-1", Count: 16})
	if e != nil {
		t.Fatalf("apply: %v", e)
	}
	if len(res.Changed) != 1 || res.Changed[0].ID != 5502001 || res.Changed[0].Value != 16 {
		t.Fatalf("changed=%+v", res.Changed)
	}
	if !res.Committed {
		t.Fatal("first submission must commit")
	}
	st, e := DecodeState(res.Role.State)
	if e != nil || st.Value(5502001) != 16 {
		t.Fatalf("state=%+v err=%v", st, e)
	}
}

func TestApplyRepeatedEventCountsOnce(t *testing.T) {
	f := newFakeStore(json.RawMessage(`{}`))
	svc := NewService(f)
	role := database.Character{ID: 7, AccountID: 3}
	first, e := svc.Apply(context.Background(), role, Event{Kind: KindItemSold, Key: "sell-1", Count: 2})
	if e != nil {
		t.Fatalf("first: %v", e)
	}
	second, e := svc.Apply(context.Background(), first.Role, Event{Kind: KindItemSold, Key: "sell-1", Count: 2})
	if e != nil {
		t.Fatalf("second: %v", e)
	}
	if second.Committed || len(second.Changed) != 0 {
		t.Fatalf("repeat committed=%v changed=%+v", second.Committed, second.Changed)
	}
	st, _ := DecodeState(second.Role.State)
	if st.Value(5502001) != 2 {
		t.Fatalf("value=%d, want 2", st.Value(5502001))
	}
}

func TestApplyCrossesGoalWithoutOvershoot(t *testing.T) {
	svc := NewService(newFakeStore(json.RawMessage(`{}`)))
	svc.SetRules(RuleSet{KindQuestCompleted: {{ID: 1101035, Goal: 3}}})
	role := database.Character{ID: 7, AccountID: 3}
	for i := 1; i <= 4; i++ {
		res, e := svc.Apply(context.Background(), role, Event{Kind: KindQuestCompleted, Key: string(rune('a' + i))})
		if e != nil {
			t.Fatalf("apply %d: %v", i, e)
		}
		role = res.Role
		if i <= 3 {
			if len(res.Changed) != 1 || res.Changed[0].Value != uint32(i) {
				t.Fatalf("step %d changed=%+v", i, res.Changed)
			}
			continue
		}
		if len(res.Changed) != 0 {
			t.Fatalf("completed achievement still grew: %+v", res.Changed)
		}
	}
	st, _ := DecodeState(role.State)
	if st.Value(1101035) != 3 {
		t.Fatalf("value=%d, want 3", st.Value(1101035))
	}
}

func TestApplyConcurrentSameKeyCountsOnce(t *testing.T) {
	f := newFakeStore(json.RawMessage(`{}`))
	svc := NewService(f)
	var wg sync.WaitGroup
	var mu sync.Mutex
	commits := 0
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, e := svc.Apply(context.Background(), database.Character{ID: 7, AccountID: 3}, Event{Kind: KindItemSold, Key: "sell-parallel", Count: 1})
			if e != nil {
				t.Errorf("apply: %v", e)
				return
			}
			if res.Committed {
				mu.Lock()
				commits++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if commits != 1 {
		t.Fatalf("commits=%d, want 1", commits)
	}
	st, _ := DecodeState(f.roles[7].State)
	if st.Value(5502001) != 1 {
		t.Fatalf("value=%d, want 1", st.Value(5502001))
	}
}

func TestApplySurvivesReload(t *testing.T) {
	f := newFakeStore(json.RawMessage(`{}`))
	svc := NewService(f)
	role := database.Character{ID: 7, AccountID: 3}
	for i := 0; i < 3; i++ {
		res, e := svc.Apply(context.Background(), role, Event{Kind: KindQuestCompleted, Key: string(rune('a' + i))})
		if e != nil {
			t.Fatalf("apply %d: %v", i, e)
		}
		role = res.Role
	}
	// Reload: only the persisted character state is available, exactly like a
	// fresh process reading the row back.
	reloaded := NewService(newFakeStore(role.State))
	snap, e := reloaded.Snapshot(role)
	if e != nil {
		t.Fatalf("snapshot: %v", e)
	}
	if len(snap.Entries()) != 1 || snap.Entries()[0].ID != 1101035 || snap.Entries()[0].Value != 3 {
		t.Fatalf("snapshot=%+v", snap.Entries())
	}
}

func TestApplyUnmappedEventDoesNotWrite(t *testing.T) {
	f := newFakeStore(json.RawMessage(`{}`))
	svc := NewService(f)
	// Dissolve and pickup produced no NOTI2168 in the capture, so they stay
	// unmapped by default: no counter moves and no row is written.
	for _, ev := range []Event{{Kind: KindItemDissolved, Key: "dis-1"}, {Kind: KindItemPickedUp, Key: "pick-1"}, {Kind: KindDungeonCleared, Key: "clear-1"}} {
		res, e := svc.Apply(context.Background(), database.Character{ID: 7, AccountID: 3}, ev)
		if e != nil || len(res.Changed) != 0 || res.Committed {
			t.Fatalf("%s: changed=%+v committed=%v err=%v", ev.Kind, res.Changed, res.Committed, e)
		}
	}
	if f.calls != 0 {
		t.Fatalf("store touched %d times for unmapped events", f.calls)
	}
}

func TestApplyRejectsBadEvent(t *testing.T) {
	f := newFakeStore(json.RawMessage(`{}`))
	svc := NewService(f)
	if _, e := svc.Apply(context.Background(), database.Character{ID: 7}, Event{Kind: KindItemSold}); e == nil {
		t.Fatal("missing key accepted")
	}
	if _, e := svc.Apply(context.Background(), database.Character{ID: 7}, Event{Key: "k"}); e == nil {
		t.Fatal("missing kind accepted")
	}
	if f.calls != 0 {
		t.Fatal("store touched for invalid event")
	}
}

func TestApplyKeepsOtherStateSections(t *testing.T) {
	raw := json.RawMessage(`{"inventory":{"version":"ordinary-bag-v1","coin":5000}}`)
	svc := NewService(newFakeStore(raw))
	res, e := svc.Apply(context.Background(), database.Character{ID: 7, AccountID: 3, State: raw}, Event{Kind: KindItemSold, Key: "sell-1"})
	if e != nil {
		t.Fatalf("apply: %v", e)
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(res.Role.State, &fields); e != nil {
		t.Fatalf("state: %v", e)
	}
	if string(fields["inventory"]) != `{"version":"ordinary-bag-v1","coin":5000}` {
		t.Fatalf("inventory section changed: %s", fields["inventory"])
	}
}

func TestApplyFailureLeavesNoGrowth(t *testing.T) {
	f := newFakeStore(json.RawMessage(`{}`))
	f.fail = errors.New("database unavailable")
	svc := NewService(f)
	res, e := svc.Apply(context.Background(), database.Character{ID: 7, AccountID: 3}, Event{Kind: KindItemSold, Key: "sell-1"})
	if e == nil {
		t.Fatal("failure not propagated")
	}
	if len(res.Changed) != 0 || res.Committed {
		t.Fatalf("failure reported growth: %+v", res.Changed)
	}
}

func TestDecodeStateToleratesOldCharacter(t *testing.T) {
	for _, raw := range []string{``, `{}`, `{"inventory":{}}`, `{"achievement":{"version":1,"values":null}}`} {
		st, e := DecodeState(json.RawMessage(raw))
		if e != nil || len(st.Values) != 0 {
			t.Fatalf("%s: state=%+v err=%v", raw, st, e)
		}
	}
	if _, e := DecodeState(json.RawMessage(`not-json`)); e == nil {
		t.Fatal("broken state accepted")
	}
	if _, e := DecodeState(json.RawMessage(`{"achievement":{"version":9}}`)); e == nil {
		t.Fatal("future version accepted")
	}
}

func TestTriggerIsReadOnly(t *testing.T) {
	raw := json.RawMessage(`{}`)
	f := newFakeStore(raw)
	svc := NewService(f)
	role := database.Character{ID: 7, AccountID: 3, State: raw}
	res, e := svc.Apply(context.Background(), role, Event{Kind: KindItemSold, Key: "sell-1", Count: 4})
	if e != nil {
		t.Fatalf("apply: %v", e)
	}
	role = res.Role
	before := string(role.State)
	for i := 0; i < 5; i++ {
		v, known, e := svc.Trigger(role, 5502001)
		if e != nil || !known {
			t.Fatalf("trigger: v=%d known=%v err=%v", v, known, e)
		}
		if v != 4 {
			t.Fatalf("trigger value=%d, want 4", v)
		}
	}
	if string(role.State) != before || f.calls != 1 {
		t.Fatalf("client trigger mutated state or wrote: calls=%d", f.calls)
	}
	if _, known, _ := svc.Trigger(role, 4); known {
		t.Fatal("unknown id reported as known")
	}
}

func TestSnapshotOrderAndEntries(t *testing.T) {
	st := NewState()
	st.Values[9] = 1
	st.Values[2] = 3
	entries := st.Entries()
	if len(entries) != 2 || entries[0].ID != 2 || entries[1].ID != 9 {
		t.Fatalf("entries=%+v", entries)
	}
}
