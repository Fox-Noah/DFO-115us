package achievement

import (
	"context"
	"dfolan/internal/database"
	"encoding/json"
	"testing"
)

// v1 sections only carry values; decode migrates them into flag=1 rows whose
// insertion order is the sorted id list, and the values mirror stays exact.
func TestDecodeStateMigratesV1(t *testing.T) {
	raw := json.RawMessage(`{"achievement":{"version":1,"values":{"5502001":16,"1101035":7}}}`)
	st, e := DecodeState(raw)
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	if st.Version != stateVersion {
		t.Fatalf("version %d, want %d", st.Version, stateVersion)
	}
	if st.Value(5502001) != 16 || st.Value(1101035) != 7 {
		t.Fatalf("values drifted: %+v", st.Values)
	}
	if len(st.Order) != 2 || st.Order[0] != 1101035 || st.Order[1] != 5502001 {
		t.Fatalf("order %v", st.Order)
	}
	if r := st.Rows[5502001]; r.Flag != 1 || r.Value != 16 || r.Timestamp != 0 {
		t.Fatalf("migrated row %+v", r)
	}
	// Roundtrip must re-encode a v2 section that decodes to the same view.
	out, e := EncodeState(raw, st)
	if e != nil {
		t.Fatalf("encode: %v", e)
	}
	back, e := DecodeState(out)
	if e != nil {
		t.Fatalf("re-decode: %v", e)
	}
	if len(back.Order) != 2 || back.Value(5502001) != 16 {
		t.Fatalf("roundtrip state %+v", back)
	}
}

// A row crossing its PVF goal flips to flag=2 with the clock's timestamp;
// later events for the same achievement never move it again.
func TestAdvanceCompletesAtCatalogGoal(t *testing.T) {
	svc := NewService(newFakeStore(json.RawMessage(`{}`)))
	var tick uint32 = 1000
	svc.SetClock(func() uint32 { return tick })
	svc.SetGoals(func(id uint32) (uint32, bool) {
		if id == 5502001 {
			return 20, true
		}
		return 0, false
	})
	res, e := svc.Apply(context.Background(), database.Character{ID: 7, AccountID: 3},
		Event{Kind: KindItemSold, Key: "sell-1", Count: 16})
	if e != nil {
		t.Fatalf("apply: %v", e)
	}
	if len(res.Changed) != 1 || res.Changed[0].Flag != 1 {
		t.Fatalf("in-progress row %+v", res.Changed)
	}
	tick = 2000
	res, e = svc.Apply(context.Background(), res.Role, Event{Kind: KindItemSold, Key: "sell-2", Count: 16})
	if e != nil {
		t.Fatalf("second apply: %v", e)
	}
	got := res.Changed[0]
	if got.Value != 20 || got.Flag != 2 || got.Timestamp != 2000 {
		t.Fatalf("completed row %+v", got)
	}
	// Beyond the goal nothing moves.
	res, e = svc.Apply(context.Background(), res.Role, Event{Kind: KindItemSold, Key: "sell-3", Count: 9})
	if e != nil {
		t.Fatalf("third apply: %v", e)
	}
	if len(res.Changed) != 0 {
		t.Fatalf("completed counter moved: %+v", res.Changed)
	}
	st, e := DecodeState(res.Role.State)
	if e != nil || st.Value(5502001) != 20 {
		t.Fatalf("state drifted past goal: %+v", st)
	}
}

// A migrated v1 counter already past its catalog goal is silently upgraded to
// flag=2 on the next committed write, without a fabricated timestamp.
func TestAdvanceReconcilesStaleCompleteRows(t *testing.T) {
	raw := json.RawMessage(`{"achievement":{"version":1,"values":{"5502001":16}}}`)
	svc := NewService(newFakeStore(raw))
	svc.SetGoals(func(id uint32) (uint32, bool) {
		if id == 5502001 {
			return 10, true
		}
		return 0, false
	})
	res, e := svc.Apply(context.Background(), database.Character{ID: 7, AccountID: 3},
		Event{Kind: KindQuestCompleted, Key: "quest-1", Count: 1})
	if e != nil {
		t.Fatalf("apply: %v", e)
	}
	st, e := DecodeState(res.Role.State)
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	if r := st.Rows[5502001]; r.Flag != 2 || r.Timestamp != 0 {
		t.Fatalf("stale row not reconciled: %+v", r)
	}
	if st.Value(1101035) != 1 {
		t.Fatalf("quest counter missing: %+v", st.Values)
	}
}

// Entries returns insertion order (the official NOTI2168 B-section order),
// not id order.
func TestEntriesFollowInsertionOrder(t *testing.T) {
	svc := NewService(newFakeStore(json.RawMessage(`{}`)))
	res, e := svc.Apply(context.Background(), database.Character{ID: 7, AccountID: 3},
		Event{Kind: KindItemSold, Key: "sell-1", Count: 1})
	if e != nil {
		t.Fatalf("apply: %v", e)
	}
	res, e = svc.Apply(context.Background(), res.Role,
		Event{Kind: KindQuestCompleted, Key: "quest-1", Count: 1})
	if e != nil {
		t.Fatalf("second apply: %v", e)
	}
	st, e := DecodeState(res.Role.State)
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	entries := st.Entries()
	if len(entries) != 2 || entries[0].ID != 5502001 || entries[1].ID != 1101035 {
		t.Fatalf("insertion order lost: %+v", entries)
	}
}
