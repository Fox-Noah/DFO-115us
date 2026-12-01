package main

import (
	"dfolan/internal/catalog"
	"encoding/json"
	"fmt"
	"os"
)

// The native launcher chooses "pvf" for its default entry. Explicit JSON
// coordinates remain an operator policy and must fit the current geometry.
func loadTownEntryPolicy(path string, town catalog.TownArea) (townEntryPolicy, error) {
	var policy townEntryPolicy
	if path == "pvf" {
		policy.X, policy.Y = town.Spawn()
		policy.Flags = [3]byte{0, 1, 1}
	} else {
		data, err := os.ReadFile(path)
		if err != nil {
			return policy, err
		}
		if err := json.Unmarshal(data, &policy); err != nil {
			return policy, err
		}
	}
	if !town.Allows(255, policy.X, policy.Y) {
		return policy, fmt.Errorf("spawn policy lies outside source walkable rectangles")
	}
	return policy, nil
}
