package main

import (
	"dfolan/internal/catalog"
	"os"
	"path/filepath"
	"testing"
)

func TestTownEntryPolicyAdaptsGeometryAndValidatesExplicitCoordinates(t *testing.T) {
	town := catalog.TownArea{Walkable: [][4]int32{{100, 200, 20, 40}}}
	for _, rect := range [][4]int32{{100, 200, 20, 40}, {800, 700, 40, 80}} {
		town.Walkable[0] = rect
		policy, err := loadTownEntryPolicy("pvf", town)
		x, y := town.Spawn()
		if err != nil || policy.X != x || policy.Y != y || policy.Flags != [3]byte{0, 1, 1} {
			t.Fatalf("current default spawn: %+v %v", policy, err)
		}
	}
	path := filepath.Join(t.TempDir(), "spawn.json")
	if err := os.WriteFile(path, []byte(`{"x":805,"y":705,"flags":[1,0,1]}`), 0600); err != nil {
		t.Fatal(err)
	}
	policy, err := loadTownEntryPolicy(path, town)
	if err != nil || policy.X != 805 || policy.Y != 705 || policy.Flags != [3]byte{1, 0, 1} {
		t.Fatalf("explicit spawn overridden: %+v %v", policy, err)
	}
	town.Walkable[0] = [4]int32{100, 200, 20, 40}
	if _, err := loadTownEntryPolicy(path, town); err == nil {
		t.Fatal("accepted explicit coordinates outside current geometry")
	}
	town.Walkable = nil
	if _, err := loadTownEntryPolicy("pvf", town); err == nil {
		t.Fatal("accepted an empty walkable floor")
	}
}
