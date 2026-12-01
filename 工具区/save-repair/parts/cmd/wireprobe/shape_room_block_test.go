package main

import (
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/testfixture"
	"encoding/json"
	"strings"
	"testing"
)

func TestOfflineMissingAttributesRecoverRealGrowthConsumer(t *testing.T) {
	jobs, err := catalog.LoadCharacters("../../configs/characters.skycastle-release.json")
	if err != nil {
		t.Fatal(err)
	}
	pc, err := catalog.LoadProgression(testfixture.ProgressionPath(t))
	if err != nil {
		t.Fatal(err)
	}
	rules, err := character.LoadGrowthRules("../../configs/experience.compat90.json")
	if err != nil {
		t.Fatal(err)
	}
	ps := character.ProgressionService{Catalog: pc, Professions: jobs, Rules: rules}
	p := jobs.Professions[0]
	state := character.State{Level: 14, Experience: pc.Thresholds[12], Attributes: p.InitialAttributes, InitialSkills: p.InitialSkills, SourcePath: p.Path, SourceSHA256: p.RawSHA256}
	raw, _ := json.Marshal(state)
	good := database.Character{ID: 1, AccountID: 1, WireID: 11, Name: "fixture", Profession: 0, ConfigVersion: jobs.Source.SaveIdentity(), State: raw}
	if _, _, err = ps.ApplyGain(good, 1); err != nil {
		t.Fatal("healthy role failed settlement", err)
	}
	state.Attributes = nil
	raw, _ = json.Marshal(state)
	bad := good
	bad.ID = 2
	bad.State = raw
	if _, _, err = ps.ApplyGain(bad, 1); err == nil || !strings.Contains(err.Error(), "missing source character attributes") {
		t.Fatal("damaged role did not reproduce persistent settlement failure", err)
	}
	// The offline tool's source profile supplies only missing attributes.
	// No live request repairs or rewrites this character.
	state.Attributes, err = referenceAttributes(p, referenceRole{ID: 2, Profession: 0, Level: 14})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(state)
	bad.State = raw
	if _, _, err = ps.ApplyGain(bad, 1); err != nil {
		t.Fatal("canonical attributes did not restore the real settlement consumer", err)
	}
}
