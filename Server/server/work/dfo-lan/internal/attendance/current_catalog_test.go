package attendance

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type indexedSource map[string]string

func (s indexedSource) Text(path string) (string, error) {
	if text, ok := s[path]; ok {
		return text, nil
	}
	return "", fmt.Errorf("missing script %s", path)
}

func declaredScript(days int) string {
	var text strings.Builder
	text.WriteString("[allow accumulate attendance] 1 [reward infos] ")
	for day := 0; day < days; day++ {
		fmt.Fprintf(&text, "[reward info] [day] %d [reward items] %d 1 [/reward items] [/reward info] ", day, 1000+day)
	}
	text.WriteString("[/reward infos]")
	return text.String()
}

func TestCurrentIndexAndDeclaredDaysDriveProgress(t *testing.T) {
	const path = "live/event/current/attendance.evt"
	for _, days := range []int{3, 8, 28} {
		cat, err := Load(indexedSource{"list/event.lst": "313 `other.evt` 331 `Live/Event/Current/Attendance.evt`", path: declaredScript(days), ScriptPath: "old script must not be read"})
		if err != nil || cat.DayCount() != days || cat.ScriptPath != path {
			t.Fatalf("days=%d current index: %+v %v", days, cat, err)
		}
		st := State{Version: 1, EventID: EventID, CycleStart: EventStart, LastClaimDay: -1}
		for day := 0; day < days; day++ {
			if reward, ok := cat.DayRewards(day); !ok || reward[0].Template != uint32(1000+day) {
				t.Fatal("current day reward missing")
			}
			st, err = st.Claim(int64(20000+day), cat.DayCount())
			if err != nil || st.ClaimedDays != day+1 || st.AvailableToday(int64(20000+day), cat.DayCount()) {
				t.Fatalf("current claim/same day: %+v %v", st, err)
			}
		}
		if st.AvailableToday(30000, cat.DayCount()) {
			t.Fatal("undeclared next day became claimable")
		}
		raw, err := WriteState(json.RawMessage(`{"existing_save":true}`), st)
		back, readErr := ReadState(raw)
		if err != nil || readErr != nil || back != st || !strings.Contains(string(raw), "existing_save") {
			t.Fatalf("current progress roundtrip: %s %v %v", raw, err, readErr)
		}
	}
}

func TestCurrentDaysRetainRealSlotAndContiguousIndexBounds(t *testing.T) {
	if _, err := Parse(declaredScript(29)); err == nil {
		t.Fatal("accepted day beyond actual 28 slots")
	}
	if _, err := Parse(strings.Replace(declaredScript(3), "[day] 1", "[day] 4", 1)); err == nil {
		t.Fatal("accepted a day gap that progress cannot cross")
	}
}
