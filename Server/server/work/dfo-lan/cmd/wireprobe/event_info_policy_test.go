package main

import (
	"bytes"
	"context"
	"dfolan/internal/aradpass"
	"dfolan/internal/attendance"
	"dfolan/internal/database"
	"dfolan/internal/extradrop"
	"dfolan/internal/gamedata"
	"dfolan/internal/honeytime"
	"dfolan/internal/oracleresearch"
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"
)

func resetActivityPolicy(t *testing.T) {
	t.Helper()
	for _, key := range []string{"DFO_EVENT_INFO_ACTIVITY", "DFO_EVENT_INFO_ATTENDANCE", "DFO_EVENT_INFO_HONEYTIME", "DFO_EVENT_INFO_ARADPASS", "DFO_BOOSTUP_EVENT"} {
		t.Setenv(key, "1")
	}
	t.Setenv("DFO_EVENT_INFO_EXTRADROP", "0")
	t.Setenv("DFO_EVENT_INFO_ORACLE685", "0")
}

func TestImportedActivityPolicyDefaultsClosed(t *testing.T) {
	resetActivityPolicy(t)
	t.Setenv("DFO_EVENT_INFO_EXTRADROP", "")
	t.Setenv("DFO_EVENT_INFO_ORACLE685", "")
	source := &gamedata.Catalogs{ExtraDrop: &extradrop.Catalog{}, Oracle685: &oracleresearch.Catalog{}}
	runtime := runtimeActivityCatalogs(source)
	if runtime.extraDrop != nil || runtime.oracle685 != nil || activityEventEnabled(extraDropEventID) || activityEventEnabled(simResearchEventID) {
		t.Fatal("importing catalogs enabled a new activity without an explicit local choice")
	}
	body, ok := buildTownEventInfoTable(false, (*honeytime.Catalog)(nil))
	if !ok {
		t.Fatal("snapshot construction failed")
	}
	for _, id := range activitySnapshotIDs(t, body) {
		if id == extraDropEventID || id == simResearchEventID {
			t.Fatalf("closed imported activity %d was announced", id)
		}
	}
}

func TestActivityPolicyFourDisabledKeepsChannelGates(t *testing.T) {
	resetActivityPolicy(t)
	for _, key := range []string{"DFO_EVENT_INFO_ATTENDANCE", "DFO_EVENT_INFO_HONEYTIME", "DFO_EVENT_INFO_ARADPASS", "DFO_BOOSTUP_EVENT"} {
		t.Setenv(key, "0")
	}
	// challenge=false alone previously left 662/10017/10018 enabled.
	for _, challenge := range []bool{false, true} {
		got, ok := buildTownEventInfoTable(challenge, &honeytime.Catalog{})
		if !ok || !bytes.Equal(got, eventInfoTable) {
			t.Fatalf("four disabled must send only the existing channel gates: challenge=%v ok=%v", challenge, ok)
		}
	}
}

func TestActivityPolicyIndependentRowsAndRuntime(t *testing.T) {
	for _, tc := range []struct {
		name, enabled string
		ids           []uint16
	}{
		{"attendance", "DFO_EVENT_INFO_ATTENDANCE", []uint16{331}},
		{"honeytime", "DFO_EVENT_INFO_HONEYTIME", []uint16{313}},
		{"aradpass", "DFO_EVENT_INFO_ARADPASS", []uint16{516, 10005}},
		{"boost", "DFO_BOOSTUP_EVENT", []uint16{10017, 10018, 662, 665}},
		{"extradrop", "DFO_EVENT_INFO_EXTRADROP", []uint16{1093}},
		{"oracle685", "DFO_EVENT_INFO_ORACLE685", []uint16{685}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetActivityPolicy(t)
			for _, key := range []string{"DFO_EVENT_INFO_ATTENDANCE", "DFO_EVENT_INFO_HONEYTIME", "DFO_EVENT_INFO_ARADPASS", "DFO_BOOSTUP_EVENT"} {
				t.Setenv(key, "0")
			}
			t.Setenv(tc.enabled, "1")
			source := &gamedata.Catalogs{Attendance: &attendance.Catalog{}, HoneyTime: &honeytime.Catalog{}, AradPass: &aradpass.Catalog{}, ExtraDrop: &extradrop.Catalog{}, Oracle685: &oracleresearch.Catalog{}}
			runtime := runtimeActivityCatalogs(source)
			if (runtime.attendance != nil) != (tc.name == "attendance") || (runtime.honeyTime != nil) != (tc.name == "honeytime") || (runtime.aradPass != nil) != (tc.name == "aradpass") || (runtime.extraDrop != nil) != (tc.name == "extradrop") || (runtime.oracle685 != nil) != (tc.name == "oracle685") {
				t.Fatal("runtime consumers do not match the selected activity")
			}
			if source.Attendance == nil || source.HoneyTime == nil || source.AradPass == nil || source.ExtraDrop == nil || source.Oracle685 == nil {
				t.Fatal("disabling runtime consumers mutated the imported source")
			}
			body, ok := buildTownEventInfoTable(true, runtime.honeyTime)
			if !ok {
				t.Fatal("snapshot construction failed")
			}
			ids := activitySnapshotIDs(t, body)
			base := activitySnapshotIDs(t, eventInfoTable)
			if len(ids) != len(base)+len(tc.ids) {
				t.Fatalf("snapshot ids=%v, expected %d channel gates plus %v", ids, len(base), tc.ids)
			}
			for i, id := range tc.ids {
				if ids[len(base)+i] != id {
					t.Fatalf("snapshot ended with %v, want %v", ids[len(base):], tc.ids)
				}
			}
		})
	}
}

func TestActivityPolicyGlobalOffWinsAndAbsentBoostCannotBeAnnounced(t *testing.T) {
	resetActivityPolicy(t)
	t.Setenv("DFO_EVENT_INFO_EXTRADROP", "1")
	t.Setenv("DFO_EVENT_INFO_ORACLE685", "1")
	t.Setenv("DFO_EVENT_INFO_ACTIVITY", "0")
	source := &gamedata.Catalogs{Attendance: &attendance.Catalog{}, HoneyTime: &honeytime.Catalog{}, AradPass: &aradpass.Catalog{}, ExtraDrop: &extradrop.Catalog{}, Oracle685: &oracleresearch.Catalog{}}
	runtime := runtimeActivityCatalogs(source)
	if runtime.attendance != nil || runtime.honeyTime != nil || runtime.aradPass != nil || runtime.extraDrop != nil || runtime.oracle685 != nil {
		t.Fatal("global operational activity gate did not close runtime consumers")
	}
	// bootstrap supplies includeBoost=false until the actual Boost catalog is bound.
	body, ok := buildTownEventInfoSnapshot(false, true, runtime.honeyTime)
	if !ok || !bytes.Equal(body, eventInfoTable) {
		t.Fatal("an absent/disabled Boost runtime still announced its helper activities")
	}
}

func TestActivityPolicyTownEntryUsesFrozenRuntimeSnapshot(t *testing.T) {
	resetActivityPolicy(t)
	stale, ok := buildTownEventInfoSnapshot(true, true, &honeytime.Catalog{})
	if !ok {
		t.Fatal("stale enabled snapshot construction failed")
	}
	previous := townEventInfoTable
	townEventInfoTable = stale
	t.Cleanup(func() { townEventInfoTable = previous })
	for _, key := range []string{"DFO_EVENT_INFO_ATTENDANCE", "DFO_EVENT_INFO_HONEYTIME", "DFO_EVENT_INFO_ARADPASS"} {
		t.Setenv(key, "0")
	}
	// Boost remains enabled in policy but is absent from the bound runtime.
	frozen, ok := buildTownEventInfoSnapshot(false, true, nil)
	if !ok || !bytes.Equal(frozen, eventInfoTable) {
		t.Fatal("missing Boost runtime did not preserve the channel-only snapshot")
	}
	for _, tc := range []struct {
		name     string
		snapshot []byte
		want     []byte
	}{
		{"runtime", frozen, frozen},
		{"diagnostic_fallback", nil, stale},
	} {
		t.Run(tc.name, func(t *testing.T) {
			packets := (entryPayloads{ChannelEventInfo: tc.snapshot}).packets()
			count := 0
			for _, packet := range packets {
				if packet.Kind != 0 || packet.ID != 108 {
					continue
				}
				count++
				if !bytes.Equal(packet.Payload, tc.want) {
					t.Fatal("town entry replaced the bound runtime snapshot with stale package activity rows")
				}
				activitySnapshotIDs(t, packet.Payload)
			}
			if count != 1 {
				t.Fatalf("town entry sent %d NOTI108 tables, want one complete snapshot", count)
			}
		})
	}
}

func TestDisabledHoneyTimeTickDoesNotTouchSavedState(t *testing.T) {
	anchor := time.Unix(1800000000, 0)
	raw := json.RawMessage(`invalid state must remain unread while disabled`)
	w := &worldSession{role: database.Character{ID: 1, State: raw}, honeyTimeAnchor: anchor}
	logged := false
	packets, err := w.honeyTimeTick(context.Background(), anchor.Add(time.Minute), func(map[string]any) { logged = true })
	if err != nil || len(packets) != 0 || logged || !w.honeyTimeAnchor.Equal(anchor) || !bytes.Equal(w.role.State, raw) {
		t.Fatalf("disabled tick touched state: packets=%v err=%v logged=%v", packets, err, logged)
	}
}

// Read the actual NOTI108 count and variable-length fields so a missing helper row,
// stale row, incorrect count or lost terminal byte cannot pass as a closed activity.
func activitySnapshotIDs(t *testing.T, raw []byte) []uint16 {
	t.Helper()
	if len(raw) < 3 {
		t.Fatal("short event snapshot")
	}
	o := 2
	take := func(n int) []byte {
		if n < 0 || n > len(raw)-o {
			t.Fatalf("event snapshot truncated at %d needing %d", o, n)
		}
		out := raw[o : o+n]
		o += n
		return out
	}
	skipString := func() { take(int(binary.LittleEndian.Uint32(take(4)))) }
	ids := make([]uint16, 0, int(binary.LittleEndian.Uint16(raw)))
	for n := int(binary.LittleEndian.Uint16(raw)); n > 0; n-- {
		ids = append(ids, binary.LittleEndian.Uint16(take(2)))
		if take(1)[0] == 0 {
			continue
		}
		take(2)
		for i := 0; i < 3; i++ {
			skipString()
		}
		take(8)
		skipString()
		skipString()
		take(1)
	}
	if o != len(raw)-1 || raw[o] != 0 {
		t.Fatalf("snapshot count does not cover the whole body: end=%d bytes=%d", o, len(raw))
	}
	return ids
}
