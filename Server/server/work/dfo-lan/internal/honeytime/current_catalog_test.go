package honeytime

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCurrentDailyCapacityAndStateBeyondHistoricalCap(t *testing.T) {
	text := strings.Replace(realPeriodFixture, "3600000", "18000000", 1)
	cat, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	cap := cat.DailyCapacity()
	if cap != 21601 || cat.StepNumber(cap) != 4 {
		t.Fatalf("current capacity=%d step=%d", cap, cat.StepNumber(cap))
	}
	st := State{Version: 1, EventID: EventID, CycleStart: cat.CycleStart(), Day: 1, Claimed: 1}
	if !st.AddSeconds(^uint32(0), cap) || st.Seconds != cap {
		t.Fatalf("current capacity did not saturate: %+v", st)
	}
	raw, err := WriteState(json.RawMessage(`{"local_save":{"gold":123}}`), st)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ReadState(raw)
	if err != nil || back != st || !strings.Contains(string(raw), "local_save") {
		t.Fatalf("progress/save roundtrip: %+v %s %v", back, raw, err)
	}
	if st.AddSeconds(1, cap) {
		t.Fatal("saturated state changed")
	}
}

func TestCurrentWindowDefinesCycleAndPeriodFinalTier(t *testing.T) {
	cat, err := Parse(realPeriodFixture)
	if err != nil {
		t.Fatal(err)
	}
	if cat.CycleStart() != CycleStart || cat.WindowEndUnix != 1785801600 {
		t.Fatalf("current window differs from existing save cycle: %+v", cat)
	}
	if cat.PeriodCapacity() != 288001 || cat.PeriodStepNumber(cat.PeriodCapacity()) != 4 {
		t.Fatal("period final tier cannot be reached at capacity")
	}
	changed, err := Parse(strings.Replace(realPeriodFixture, "2026-07-09", "2026-07-10", 1))
	if err != nil || changed.CycleStart() != cat.CycleStart()+86400 {
		t.Fatalf("window change not reflected: %v", err)
	}
	st := State{Version: 1, EventID: EventID, CycleStart: cat.CycleStart(), Day: 1, Seconds: 600, Claimed: 1, PeriodSeconds: 72000, PeriodClaimed: 1}
	if st.Normalize(cat.CycleStart(), 1) != st {
		t.Fatal("unchanged current window reset claims")
	}
	if next := st.Normalize(changed.CycleStart(), 1); next.Claimed != 0 || next.PeriodClaimed != 0 {
		t.Fatal("changed window did not reset cycle")
	}
}

func TestClientMillisBoundAppliesToCurrentDurations(t *testing.T) {
	text := strings.Replace(realPeriodFixture, "3600000", "4294967000", 1)
	if _, err := Parse(text); err == nil {
		t.Fatal("accepted total duration beyond client milliseconds")
	}
}

func TestCurrentWindowRetainsNOTI108Uint32Boundary(t *testing.T) {
	const maxUnix = int64(^uint32(0))
	kst := time.FixedZone("KST", 9*60*60)
	format := func(unix int64) string {
		return time.Unix(unix, 0).In(kst).Format("2006-01-02 15:04:05")
	}
	for _, tc := range []struct {
		name       string
		start, end int64
		valid      bool
	}{
		{"full wire range", 0, maxUnix, true},
		{"last representable second", maxUnix, maxUnix, true},
		{"negative start", -1, maxUnix, false},
		{"overflow end", 0, maxUnix + 1, false},
		{"overflow start and end", maxUnix + 1, maxUnix + 2, false},
		{"reversed window", 2, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(realPeriodFixture, "2026-07-09 09:00:00", format(tc.start), 1)
			text = strings.Replace(text, "2026-08-04 09:00:00", format(tc.end), 1)
			cat, err := Parse(text)
			if !tc.valid {
				if err == nil {
					t.Fatal("out-of-range window accepted for u32 NOTI108 fields")
				}
				return
			}
			if err != nil || cat.WindowStartUnix != tc.start || cat.WindowEndUnix != tc.end {
				t.Fatalf("valid u32 window did not retain exact Unix values: %+v %v", cat, err)
			}
		})
	}
}
