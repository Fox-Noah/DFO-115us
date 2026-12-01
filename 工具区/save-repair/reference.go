package main

import (
	"dfolan/internal/catalog"
	"fmt"
	"math"
)

type referenceRole struct {
	ID          int64 `json:"id"`
	Profession  byte  `json:"profession"`
	Level       byte  `json:"level"`
	Advancement byte  `json:"advancement"`
}
type referenceRequest struct {
	Roles []referenceRole `json:"roles"`
}

// The fallback is a current-script level/branch profile, used only for absent
// attributes. Existing valid saved values are retained by Python.
func referenceAttributes(p catalog.Profession, role referenceRole) (map[string]float32, error) {
	growth := p.BaseGrowth
	if role.Advancement != 0 {
		growth = p.AdvancementGrowth[role.Advancement]
	}
	if role.Level < 1 || len(growth) == 0 || len(p.InitialAttributes) == 0 {
		return nil, fmt.Errorf("profession/level/branch has no current native profile")
	}
	out := map[string]float32{}
	for k, v := range p.InitialAttributes {
		out[k] = v
	}
	for k, v := range growth {
		out[k] = float32((math.Round(float64(out[k])*10) + float64(role.Level-1)*math.Round(float64(v)*10)) / 10)
	}
	return out, nil
}

func prepareSaveReference(jobs catalog.Characters, request referenceRequest, checksum string) map[string]any {
	roles := map[int64]any{}
	for _, r := range request.Roles {
		p, ok := jobs.Professions[r.Profession]
		if !ok {
			roles[r.ID] = map[string]any{"error": "profession is not registered in the current script"}
			continue
		}
		attributes, err := referenceAttributes(p, r)
		if err != nil {
			roles[r.ID] = map[string]any{"error": err.Error()}
			continue
		}
		roles[r.ID] = map[string]any{"attributes": attributes, "initial_skill_cells": p.InitialSkills, "source_path": p.Path, "source_sha256": p.RawSHA256}
	}
	return map[string]any{"format": "115us-save-reference-v1", "rule_checksum": checksum, "roles": roles}
}
