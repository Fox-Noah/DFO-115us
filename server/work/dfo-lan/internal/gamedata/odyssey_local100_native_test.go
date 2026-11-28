package gamedata

import (
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/game/protocol"
	"dfolan/internal/savecontract"
	"dfolan/internal/world"
	"encoding/json"
	"os"
	"testing"
)

// Explicit local release check, using the normal native consumers. It opens no
// storage, starts no server/client, and does not qualify content by an old hash.
func TestOdysseyLocal100NativeConsumers(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" || os.Getenv("DFO_ODYSSEY_LOCAL100_TEST") != "1" {
		t.Skip("set native archive and DFO_ODYSSEY_LOCAL100_TEST=1 for the full 50-stage release check")
	}
	c, err := prepareCatalogsForTest(t, "dungeons,world,progression,odyssey-growth,odyssey-chapters,odyssey-routes", path, "", "", "", "", "", CatalogInputs{
		DerivedCacheDir: "-", ContentPolicyPath: "../../configs/pvf-mine-policy.json", ScenePolicyPath: "../../configs/pvf-scene-policy.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	chars, err := catalog.LoadCharacters("../../configs/characters.alljobs-pilot.json")
	if err != nil {
		t.Fatal(err)
	}
	g, chapters := c.OdysseyGrowth, c.OdysseyChapters
	if len(g.EntryLevels) != 50 || len(g.ClearLevels) != 50 || chapters.ChapterCount != 7 || chapters.DungeonCount != 50 || len(c.OdysseyRoutes.Nodes) != 29 {
		t.Fatal("original full route shape", len(g.EntryLevels), len(g.ClearLevels), chapters.ChapterCount, chapters.DungeonCount, len(c.OdysseyRoutes.Nodes))
	}
	if len(g.Gifts) != 3 || len(g.LevelActions[50]) != 1 || g.LevelActions[50][0] != "first awakening" ||
		len(g.LevelActions[75]) != 1 || g.LevelActions[75][0] != "second awakening" ||
		len(g.LevelActions[100]) != 1 || g.LevelActions[100][0] != "third awakening" || g.GraduateReward != 10420561 {
		t.Fatal("awakening/reward milestones changed")
	}
	s := &character.ProgressionService{Catalog: *c.Progression, Professions: chars, Odyssey: g, Chapters: chapters, Rules: character.GrowthRules{LevelCap: 100}}
	if err := c.BindOdysseyRoutes(s); err != nil {
		t.Fatal(err)
	}
	req := append([]byte{0, 4, 0, 0, 0}, []byte("test")...)
	req = append(req, 0, 0, 0, 0, 0, 0, 255, 0, 1, 0, 2, 0)
	for len(req)%8 != 0 {
		req = append(req, 0)
	}
	prof := chars.Professions[0]
	raw, _ := json.Marshal(character.State{Level: 1, Attributes: prof.InitialAttributes, InitialSkills: prof.InitialSkills, SourcePath: prof.Path})
	role := character.Character{Profession: 0, WireID: 1, ConfigVersion: savecontract.Identity(), Request: req, State: raw}
	previous, total := byte(1), uint64(0)
	var completed []uint32
	for _, node := range c.OdysseyRoutes.Nodes {
		entry := g.EntryLevels[node.Dungeons[0]]
		area, ok := c.World.Areas[catalog.AreaKey(node.Destination[0], node.Destination[1])]
		if !ok || world.RequiredLevel(area, true) > uint32(entry) {
			t.Fatal("journal destination blocks its stage", node.Destination, entry, area.MinimumLevel, area.OdysseyMinimumLevel)
		}
		request := protocol.AreaChangeRequest{Town: node.Destination[0], Area: node.Destination[1], X: uint16(node.Destination[2]), Y: uint16(node.Destination[3]), Flag: 5, TailFlags: [2]byte{0, 2}}
		if !s.OdysseyJournalTeleport(role, request) {
			t.Fatal("actual journal route blocks sequential traversal", node.Destination)
		}
		for _, id := range node.Dungeons {
			target := g.ClearLevels[id]
			definition, ok := c.Dungeons.Dungeons[id]
			if g.EntryLevels[id] != previous || target <= previous || target > 100 || !ok ||
				definition.MinimumLevel != uint32(previous) || definition.BasisLevel != uint32(target) {
				t.Fatal("entry/clear/dungeon progression disagrees", id, previous, target, definition.MinimumLevel, definition.BasisLevel)
			}
			next, gain, err := s.ApplyOdysseyStage(role, id)
			if err != nil {
				t.Fatal(id, err)
			}
			var state character.State
			_ = json.Unmarshal(next.State, &state)
			if state.Level != target {
				t.Fatal("configured stage failed to reach authored milestone", id, state.Level, target)
			}
			completed = append(completed, id)
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(next.State, &fields)
			fields["odyssey_completed_dungeons"], _ = json.Marshal(completed)
			next.State, _ = json.Marshal(fields)
			role = next
			total += gain
			previous = target
		}
	}
	if previous != 100 || total != c.Progression.Thresholds[98] {
		t.Fatal("full story does not cover 1..100", previous, total)
	}
	if ready, err := s.OdysseyGraduationReady(role); err != nil || !ready {
		t.Fatal("complete actual route cannot graduate", ready, err)
	}
	if len(g.Quests.ClearedAt(100)) < 300 {
		t.Fatal("graduation lost native story-clear instructions")
	}
	t.Logf("native consumers PASS: 7 chapters, 29 nodes, all 50 entry/clear intervals; fixed EXP=%d; town/dungeon admission and journal target checks; graduation ready", total)
}
