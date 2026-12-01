package workflow

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/quest"
	"dfolan/internal/testfixture"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalQuestSequencePaysEachFixedStepOnceAcrossReopen(t *testing.T) {
	for _, odyssey := range []bool{false, true} {
		name := "ordinary"
		if odyssey {
			name = "odyssey"
		}
		t.Run(name, func(t *testing.T) { testLocalQuestSequenceMode(t, odyssey) })
	}
}
func testLocalQuestSequenceMode(t *testing.T, odyssey bool) {
	ctx := context.Background()
	fixture, err := database.OpenTestFixture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fixture.Close() })
	db := fixture.Storage()
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = db.MigrateQuests(ctx); err != nil {
		t.Fatal(err)
	}
	chars, err := catalog.LoadCharacters("../../configs/characters.skycastle-release.json")
	if err != nil {
		t.Fatal(err)
	}
	xp, err := catalog.LoadProgression(testfixture.ProgressionPath(t))
	if err != nil {
		t.Fatal(err)
	}
	qcat := catalog.QuestCatalog{Source: chars.Source, Quests: map[uint32]catalog.QuestDefinition{}}
	header := func(name string) pvf.Token { return pvf.Token{Type: 3, Text: name} }
	number := func(n int32) pvf.Token { return pvf.Token{Type: 0, Value: n} }
	qcat.Quests[10] = catalog.QuestDefinition{ID: 10, Kind: "[quest clear]", MinimumLevel: 1, MaximumLevel: 100, ObjectiveCells: []pvf.Token{number(11), number(12)}, Script: catalog.ScriptRecord{Path: "test/parent.qst", Cells: []pvf.Token{header("[sub type]"), number(2)}}}
	for _, id := range []uint32{11, 12} {
		qcat.Quests[id] = catalog.QuestDefinition{ID: id, Kind: "[meet npc]", MinimumLevel: 1, MaximumLevel: 100, ObjectiveCells: []pvf.Token{number(29)}, Script: catalog.ScriptRecord{Path: "test/child" + string(rune('a'+id-11)) + ".qst", Cells: []pvf.Token{header("[main quest]"), number(10)}}}
	}
	policy := quest.NormalStoryPacing{Model: quest.NormalStoryPacingModel, Combat: character.DefaultNormalCombatExperienceRules()}
	for _, id := range []uint32{11, 12} {
		policy.Entries = append(policy.Entries, quest.NormalStoryPacingEntry{Quest: id, Path: qcat.Quests[id].Script.Path, RewardExperience: "1000", AwardPolicy: "fixed"})
	}
	raw, _ := json.Marshal(policy)
	path := filepath.Join(t.TempDir(), "pacing.json")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	pacing, err := quest.LoadNormalStoryPacing(path, qcat, xp)
	if err != nil {
		t.Fatal(err)
	}
	progress := &character.ProgressionService{Catalog: xp, Professions: chars, Rules: character.GrowthRules{LevelCap: 100, Model: "reference90-solo-v1"}}
	account, err := db.DevelopmentAccount(ctx, "sequence-consumer")
	if err != nil {
		t.Fatal(err)
	}
	prof := chars.Professions[12]
	state, _ := json.Marshal(character.State{Level: 1, Attributes: prof.InitialAttributes, SourcePath: prof.Path, SourceSHA256: "edited-digest", InitialSkills: prof.InitialSkills})
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(state, &fields)
	fields["unknown"] = json.RawMessage(`{"keep":true}`)
	state, _ = json.Marshal(fields)
	request := []byte{1}
	wantGain := uint32(1000)
	if odyssey {
		request = append([]byte{0, 4, 0, 0, 0}, []byte("test")...)
		request = append(request, 0, 0, 0, 0, 0, 0, 255, 0, 1, 0, 2, 0)
		for len(request)%8 != 0 {
			request = append(request, 0)
		}
		wantGain = 0 // Synthetic children have no source XP reward; normal authored XP must not leak.
	}
	role, err := db.CreateCharacter(ctx, database.Character{AccountID: account, Name: "SequenceConsumer", Request: request, Profession: 12, State: state, ConfigVersion: chars.Source.SaveIdentity()}, 24)
	if err != nil {
		t.Fatal(err)
	}
	service := &quest.Service{Store: db, Local: db, Catalog: qcat, Professions: chars, Progression: progress, NormalPacing: pacing}
	flow := &QuestService{Store: db, Quest: service}
	if _, err = service.Accept(ctx, role, 10); err != nil {
		t.Fatal(err)
	}
	for step := uint16(11); step <= 12; step++ {
		if _, err = db.CompleteLocalQuestObjective(ctx, account, role.ID, step, quest.SingleMeetNPC); err != nil {
			t.Fatal(err)
		}
		results, err := flow.AdvanceSequences(ctx, role)
		if err != nil || len(results) != 1 || results[0].Receipt.Quest != step || results[0].Receipt.Experience != wantGain {
			t.Fatalf("step %d results=%+v err=%v", step, results, err)
		}
		role = results[0].Role
		results, err = flow.AdvanceSequences(ctx, role)
		if err != nil || len(results) != 0 {
			t.Fatalf("step replay=%+v err=%v", results, err)
		}
	}
	active, err := service.Active(ctx, role)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range active {
		if q.ID == 10 && q.Progress != 0 {
			t.Fatal("parent remains pending")
		}
	}
	done, err := flow.Finish(ctx, role, protocol.QuestSubmitRequest{ID: 10, RewardSelection: 65535, Option: 1})
	if err != nil || !done.Applied {
		t.Fatalf("parent finish %+v %v", done, err)
	}
	reopened, err := fixture.Reopen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	service.Store, service.Local = reopened, reopened
	flow.Store = reopened
	again, err := flow.Finish(ctx, done.Role, protocol.QuestSubmitRequest{ID: 10, RewardSelection: 65535, Option: 1})
	if err != nil || again.Applied {
		t.Fatalf("reopen replay %+v %v", again, err)
	}
	var got map[string]json.RawMessage
	_ = json.Unmarshal(again.Role.State, &got)
	if string(got["unknown"]) != `{"keep":true}` {
		t.Fatal("unknown state lost")
	}
	var final character.State
	_ = json.Unmarshal(again.Role.State, &final)
	if final.Experience != uint64(2*wantGain) {
		t.Fatal("fixed step experience replayed", final.Experience)
	}
}
