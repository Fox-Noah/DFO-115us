package database

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestTowerGriefDeclaredMigrationUsesCurrentFloors(t *testing.T) {
	for _, top := range []int{1, 3, 101} {
		floors := make([]uint32, top+1)
		clears := map[string]uint32{"999999:normal:solo": 1}
		for i := 1; i <= top; i++ {
			floors[i] = uint32(5000 + i)
			clears[fmt.Sprintf("%d:normal:solo", floors[i])] = 1
		}
		raw, _ := json.Marshal(map[string]any{"dungeon_best_times": clears})
		highest, err := legacyTowerGriefDeclaredFloor([]json.RawMessage{raw}, floors)
		if err != nil || highest != uint16(top) {
			t.Fatalf("top %d migration=%d err=%v", top, highest, err)
		}
		delete(clears, fmt.Sprintf("%d:normal:solo", floors[1]))
		raw, _ = json.Marshal(map[string]any{"dungeon_best_times": clears})
		highest, err = legacyTowerGriefDeclaredFloor([]json.RawMessage{raw}, floors)
		if err != nil || highest != 0 {
			t.Fatalf("non-contiguous declared clear accepted: %d %v", highest, err)
		}
	}
}

func TestTowerGriefDeclaredMigrationRejectsMalformedReferences(t *testing.T) {
	for _, floors := range [][]uint32{nil, {0}, {1, 2}, {0, 5, 0}, {0, 5, 5}} {
		if _, err := legacyTowerGriefDeclaredFloor(nil, floors); err == nil {
			t.Fatalf("invalid declared floor lookup accepted: %v", floors)
		}
	}
	if _, err := legacyTowerGriefDeclaredFloor([]json.RawMessage{json.RawMessage(`{"dungeon_best_times":"broken"}`)}, []uint32{0, 7}); err == nil {
		t.Fatal("invalid saved clear record accepted")
	}
}
