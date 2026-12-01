package catalog

import (
	"dfolan/internal/catalog/pvf"
	"path"
	"sort"
	"strings"
)

// QuestCinematicRewardDeath is generated from a quest's own maze, map action
// and a same-map CMT DESTROY with IS REWARD 1. It authorizes quest materials
// for that source actor, independently of ordinary loot/experience ownership.
type QuestCinematicRewardDeath struct {
	Quest         uint32 `json:"quest"`
	Dungeon       uint32 `json:"dungeon"`
	Map           uint32 `json:"map"`
	SourceIndex   uint32 `json:"source_index"`
	Template      uint32 `json:"template"`
	Cinematic     uint32 `json:"cinematic"`
	CinematicPath string `json:"cinematic_path"`
}

func importQuestCinematicRewardDeaths(a pvf.Reader, quests map[uint32]QuestDefinition) ([]QuestCinematicRewardDeath, error) {
	var out []QuestCinematicRewardDeath
	type candidate struct {
		quest   QuestDefinition
		dungeon uint32
		targets map[uint32]bool
	}
	var candidates []candidate
	for _, quest := range quests {
		if dungeon, targets, ok := questCinematicSeekingTargets(quest); ok {
			candidates = append(candidates, candidate{quest, dungeon, targets})
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	indices := make([]map[uint32]string, 3)
	for i, name := range []string{"list/dungeon.lst", "list/map.lst", "list/cinematic.lst"} {
		script, err := ReadScript(a, name)
		if err != nil {
			return nil, err
		}
		rows, err := ParseIndex(script.Cells)
		if err != nil {
			return nil, err
		}
		indices[i] = map[uint32]string{}
		for _, row := range rows {
			indices[i][row.ID] = row.Path
		}
	}
	seen := map[[4]uint32]bool{}
	for _, candidate := range candidates {
		quest, dungeon, targets := candidate.quest, candidate.dungeon, candidate.targets
		dungeonPath := indices[0][dungeon]
		if dungeonPath == "" {
			continue
		}
		script, err := ResolveScript(a, dungeonPath)
		if err != nil {
			return nil, err
		}
		definition, err := ParseDungeon(dungeon, script)
		if err != nil {
			return nil, err
		}
		maps := map[uint32]bool{}
		for _, maze := range definition.Mazes {
			if uint32(maze.Quest) != quest.ID {
				continue
			}
			for _, room := range maze.Rooms {
				maps[room.Map] = true
				for _, id := range room.Alternates {
					maps[id] = true
				}
			}
			for _, layer := range maze.Layers {
				for _, id := range layer.Maps {
					maps[id] = true
				}
			}
		}
		for mapID := range maps {
			if indices[1][mapID] == "" {
				continue
			}
			m, err := ResolveScript(a, indices[1][mapID])
			if err != nil {
				return nil, err
			}
			basic := sectionCells(m.Cells, "[basic action]")
			if len(basic) != 1 || basic[0].Type != 6 || basic[0].Text == "" {
				continue
			}
			actionPath := path.Join(path.Dir(m.Path), strings.ReplaceAll(basic[0].Text, "\\", "/"))
			action, err := ResolveScript(a, actionPath)
			if err != nil {
				return nil, err
			}
			monsters := questCinematicMapMonsters(m.Cells)
			for i, token := range action.Cells {
				if token.Type != 3 || token.Text != "[CINEMATIC]" || i+1 >= len(action.Cells) || action.Cells[i+1].Type != 0 || action.Cells[i+1].Value <= 0 {
					continue
				}
				id := uint32(action.Cells[i+1].Value)
				cmtPath := indices[2][id]
				if cmtPath == "" {
					continue
				}
				cmt, err := ResolveScript(a, cmtPath)
				if err != nil {
					return nil, err
				}
				for _, index := range questCinematicRewardIndices(cmt.Cells, mapID) {
					if int(index) >= len(monsters) || !targets[monsters[index]] {
						continue
					}
					key := [4]uint32{quest.ID, dungeon, mapID, index}
					if seen[key] {
						continue
					}
					seen[key] = true
					out = append(out, QuestCinematicRewardDeath{Quest: quest.ID, Dungeon: dungeon, Map: mapID,
						SourceIndex: index, Template: monsters[index], Cinematic: id, CinematicPath: cmt.Path})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Quest != b.Quest {
			return a.Quest < b.Quest
		}
		if a.Dungeon != b.Dungeon {
			return a.Dungeon < b.Dungeon
		}
		if a.Map != b.Map {
			return a.Map < b.Map
		}
		return a.SourceIndex < b.SourceIndex
	})
	return out, nil
}

// This mirrors only the source shape that has deterministic monster quest
// materials. Runtime still validates the complete SeekingItems model.
func questCinematicSeekingTargets(q QuestDefinition) (uint32, map[uint32]bool, bool) {
	if len(q.Pending) != 0 || q.Kind != "[seeking]" || len(q.ObjectiveCells) < 2 || len(q.ObjectiveCells)%2 != 0 {
		return 0, nil, false
	}
	grade, sub := sectionCells(q.Script.Cells, "[grade]"), sectionCells(q.Script.Cells, "[sub type]")
	info, rewards := sectionCells(q.Script.Cells, "[dungeon info]"), sectionCells(q.Script.Cells, "[monster reward item]")
	if len(grade) != 1 || grade[0].Type != 6 || grade[0].Text != "[epic]" || len(sub) != 1 || sub[0].Type != 0 || sub[0].Value != -1 ||
		len(info) != 2 || info[0].Type != 0 || info[0].Value <= 0 || info[1].Type != 0 || info[1].Value != -1 || len(rewards) == 0 || len(rewards)%7 != 0 {
		return 0, nil, false
	}
	need, covered, targets := map[int32]bool{}, map[int32]bool{}, map[uint32]bool{}
	for i := 0; i < len(q.ObjectiveCells); i += 2 {
		item, amount := q.ObjectiveCells[i], q.ObjectiveCells[i+1]
		if item.Type != 0 || item.Value <= 0 || amount.Type != 0 || amount.Value <= 0 || need[item.Value] {
			return 0, nil, false
		}
		need[item.Value] = true
	}
	for i := 0; i < len(rewards); i += 7 {
		r := rewards[i : i+7]
		for _, cell := range r {
			if cell.Type != 0 {
				return 0, nil, false
			}
		}
		if r[0].Value <= 0 || r[1].Value != info[0].Value || r[2].Value != -1 || !need[r[3].Value] || r[4].Value <= 0 || r[5].Value != 100 || r[6].Value < r[4].Value {
			return 0, nil, false
		}
		targets[uint32(r[0].Value)], covered[r[3].Value] = true, true
	}
	if len(covered) != len(need) {
		return 0, nil, false
	}
	return uint32(info[0].Value), targets, true
}

// Keep the source monster ordinal used by CMT MONSTER INDEX, including
// actors that runtime later classifies as noncombat. Eligibility filters them.
func questCinematicMapMonsters(cells []pvf.Token) []uint32 {
	c := sectionCells(cells, "[monster]")
	var out []uint32
	for i := 0; i < len(c); {
		if i+8 > len(c) {
			return nil
		}
		for _, cell := range c[i : i+8] {
			if cell.Type != 0 {
				return nil
			}
		}
		if c[i].Value <= 0 {
			return nil
		}
		out = append(out, uint32(c[i].Value))
		i += 8
		champion := false
		for i < len(c) && c[i].Type == 6 {
			champion = champion || c[i].Text == "[champion]"
			if c[i].Text == "[NPC]" {
				i++
				if i >= len(c) || c[i].Type != 0 {
					return nil
				}
			}
			i++
		}
		if champion && i < len(c) && c[i].Type == 0 && c[i].Value == 0 {
			i++
		}
	}
	return out
}

// Unlike a flat section scan, this preserves the enclosing GROUP actor and
// its nested children. A reward-0 cleanup and any non-monster actor yield no
// permission, and wildcard/negative actor indices are deliberately declined.
func questCinematicRewardIndices(cells []pvf.Token, mapID uint32) []uint32 {
	m := sectionCells(cells, "[MAP]")
	if len(m) != 1 || m[0].Type != 0 || uint32(m[0].Value) != mapID {
		return nil
	}
	var out []uint32
	for _, behavior := range scriptWarpBlocks(cells, "[BEHAVIOR]") {
		destroy := scriptWarpBlocks(behavior, "[DESTROY]")
		if len(destroy) != 1 {
			continue
		}
		reward := sectionCells(destroy[0], "[IS REWARD]")
		if len(reward) != 1 || reward[0].Type != 0 || reward[0].Value != 1 {
			continue
		}
		actors := questCinematicActorBlocks(behavior)
		if len(actors) == 1 {
			out = append(out, questCinematicActorIndices(actors[0])...)
		}
	}
	return out
}

func questCinematicActorBlocks(cells []pvf.Token) [][]pvf.Token {
	var out [][]pvf.Token
	depth, start := 0, 0
	for i, token := range cells {
		if token.Type != 3 {
			continue
		}
		if token.Text == "[ACTOR]" {
			if depth == 0 {
				start = i + 1
			}
			depth++
		}
		if token.Text == "[/ACTOR]" && depth > 0 {
			depth--
			if depth == 0 {
				out = append(out, cells[start:i])
			}
		}
	}
	if depth != 0 {
		return nil
	}
	return out
}

func questCinematicActorIndices(cells []pvf.Token) []uint32 {
	var kind string
	var index int32 = -1
	for i, token := range cells {
		if token.Type == 3 && token.Text == "[GROUP INFO]" {
			break
		}
		if token.Type == 3 && token.Text == "[TYPE]" && i+1 < len(cells) && cells[i+1].Type == 6 {
			kind = cells[i+1].Text
		}
		if token.Type == 3 && token.Text == "[INDEX]" && i+1 < len(cells) && cells[i+1].Type == 0 {
			index = cells[i+1].Value
		}
	}
	if kind == "[MONSTER]" && index >= 0 {
		return []uint32{uint32(index)}
	}
	if kind != "[GROUP]" {
		return nil
	}
	groups := scriptWarpBlocks(cells, "[GROUP INFO]")
	if len(groups) != 1 {
		return nil
	}
	var out []uint32
	for _, child := range questCinematicActorBlocks(groups[0]) {
		out = append(out, questCinematicActorIndices(child)...)
	}
	return out
}
