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

func TestQuestFixedExperienceSettlementOnce(t *testing.T) {
	for _, odyssey := range []bool{false, true} {
		name := "ordinary"
		if odyssey {
			name = "odyssey"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			fixture, err := database.OpenTestFixture(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { fixture.Close() })
			db := fixture.Storage()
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
			header := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
			number := func(n int32) pvf.Token { return pvf.Token{Type: 0, Value: n} }
			d := catalog.QuestDefinition{ID: 71, Kind: "[meet npc]", MinimumLevel: 1, MaximumLevel: 100, ObjectiveCells: []pvf.Token{number(29)}, Script: catalog.ScriptRecord{Path: "contents/epic_quest/open.qst"}}
			qcat := catalog.QuestCatalog{Source: chars.Source, Quests: map[uint32]catalog.QuestDefinition{71: d, 72: {ID: 72, MinimumLevel: 5, ImagineLevel: 9, Prerequisites: []uint32{71}, Script: catalog.ScriptRecord{Path: "contents/epic_quest/next.qst", Cells: []pvf.Token{header("[imagine level]"), number(9)}}}}}
			policy := quest.NormalStoryPacing{Model: quest.NormalStoryPacingModel, Combat: character.DefaultNormalCombatExperienceRules(), Entries: []quest.NormalStoryPacingEntry{{Quest: 71, Path: d.Script.Path, RewardExperience: "1000", AwardPolicy: "fixed"}}}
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
			account, err := db.DevelopmentAccount(ctx, "target-"+name)
			if err != nil {
				t.Fatal(err)
			}
			prof := chars.Professions[12]
			options := make([]byte, 12)
			if odyssey {
				options[10] = 2
			}
			state, _ := json.Marshal(character.State{Level: 2, Experience: xp.Thresholds[0] + 100, CreationOptions: options, Attributes: prof.InitialAttributes, SkillPoints: [2]uint16{10, 10}, SourcePath: prof.Path, InitialSkills: prof.InitialSkills})
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(state, &fields)
			fields["unknown"] = json.RawMessage(`{"keep":true}`)
			state, _ = json.Marshal(fields)
			creation := []byte{1}
			if odyssey {
				creation = append([]byte{0, 4, 0, 0, 0}, []byte("test")...)
				creation = append(creation, 0, 0, 0, 0, 0, 0, 255, 0, 1, 0, 2, 0)
				for len(creation)%8 != 0 {
					creation = append(creation, 0)
				}
			}
			role, err := db.CreateCharacter(ctx, database.Character{AccountID: account, Name: "TargetConsumer", Request: creation, Profession: 12, State: state, ConfigVersion: chars.Source.SaveIdentity()}, 24)
			if err != nil {
				t.Fatal(err)
			}
			service := &quest.Service{Store: db, Local: db, Catalog: qcat, Professions: chars, Progression: progress, NormalPacing: pacing}
			flow := &QuestService{Store: db, Quest: service}
			if _, err = service.Accept(ctx, role, 71); err != nil {
				t.Fatal(err)
			}
			if _, err = db.CompleteLocalQuestObjective(ctx, account, role.ID, 71, quest.SingleMeetNPC); err != nil {
				t.Fatal(err)
			}
			request := protocol.QuestSubmitRequest{ID: 71, RewardSelection: 65535, Option: 1}
			stale := role
			var staleState character.State
			_ = json.Unmarshal(role.State, &staleState)
			staleState.Experience = 0
			stale.State, _ = json.Marshal(staleState)
			done, err := flow.Finish(ctx, stale, request)
			if err != nil || !done.Applied {
				t.Fatalf("first settlement %+v: %v", done, err)
			}
			want := uint32(1000)
			if odyssey {
				want = 0
			}
			if done.Receipt.Experience != want {
				t.Fatalf("gain=%d want=%d", done.Receipt.Experience, want)
			}
			var saved character.State
			_ = json.Unmarshal(done.Role.State, &saved)
			if odyssey && (saved.Level != 2 || saved.Experience != xp.Thresholds[0]+100) || !odyssey && saved.Level >= 5 {
				t.Fatal("mode target mismatch", saved.Level)
			}
			// A current declaration edit must not reopen an already paid reward.
			next := service.Catalog.Quests[72]
			next.MinimumLevel, next.ImagineLevel = 9, 115
			service.Catalog.Quests[72] = next
			reopened, err := fixture.Reopen(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			service.Store, service.Local, flow.Store = reopened, reopened, reopened
			again, err := flow.Finish(ctx, role, request) // Stale role must not supply the total.
			if err != nil || again.Applied || again.Receipt.Experience != want || string(again.Role.State) != string(done.Role.State) {
				t.Fatalf("replay %+v: %v", again, err)
			}
			_ = json.Unmarshal(again.Role.State, &fields)
			if string(fields["unknown"]) != `{"keep":true}` {
				t.Fatal("unknown state lost")
			}
		})
	}
}
