package quest

import (
	"context"
	"dfolan/internal/character"
	"dfolan/internal/dungeon"
	"strings"
)

// EnemyDeath advances an accepted single-target hunt after the current run
// confirms the source monster's death in that quest's dedicated maze. A
// scripted death counts as a death for the objective even when killer FFFF
// leaves it unowned for drops and experience.
func (s *Service) EnemyDeath(ctx context.Context, role character.Character, run *dungeon.Session, entity uint16) (bool, error) {
	if s.Local != nil {
		return s.localEnemyDeath(ctx, role, run, entity)
	}
	if run == nil || run.Maze.Quest == 0 {
		return false, nil
	}
	qid := run.Maze.Quest
	en := s.Index().Entries[uint32(qid)]
	if en == nil {
		return false, nil
	}
	var target uint32
	switch en.Model {
	case SingleHuntEnemy:
		target = en.HuntEnemy
	case SingleHuntMonster:
		target = en.HuntMonster
	default:
		return false, nil
	}
	if !singleKillMatch(en, run, entity, target) {
		return false, nil
	}
	return s.Store.CompleteQuestObjective(ctx, role.AccountID, role.ID, qid, s.Catalog.Source.SaveIdentity(), en.Model)
}

func singleHuntMatch(en *Entry, run *dungeon.Session, entity uint16) bool {
	return en != nil && en.Model == SingleHuntEnemy && singleKillMatch(en, run, entity, en.HuntEnemy)
}

func singleKillMatch(en *Entry, run *dungeon.Session, entity uint16, target uint32) bool {
	if en == nil || !en.Implemented || target == 0 ||
		run == nil || !run.Loaded || !run.Dead[entity] ||
		en.ID != uint32(run.Maze.Quest) || run.Definition.ID != en.HuntDungeon {
		return false
	}
	for _, monster := range run.Monsters {
		if monster.Entity == entity && monster.SourceTemplate() == target {
			return true
		}
	}
	return false
}

func (s *Service) localEnemyDeath(ctx context.Context, role character.Character, run *dungeon.Session, entity uint16) (bool, error) {
	if run == nil {
		return false, nil
	}
	var matches []QuestAcceptance
	var targets []QuestTargetMatch
	for _, en := range s.Index().Entries {
		// Only counted source hunts run in ordinary questless mazes.
		if run.Maze.Quest == 0 && en.Model != CountedHuntEnemy {
			continue
		}
		if huntMatch(en, run, entity) || en.Model == SingleHuntMonster && singleKillMatch(en, run, entity, en.HuntMonster) {
			matches = append(matches, QuestAcceptance{ID: uint16(en.ID), Initial: en.Initial, Model: en.Model})
		}
		if goal, ok := multiHuntMatch(en, run, entity); ok {
			targets = append(targets, QuestTargetMatch{Quest: QuestAcceptance{ID: uint16(en.ID), Initial: en.Initial, Model: en.Model}, Goal: uint16(goal), Amount: en.HuntTargets[goal].Amount})
		}
	}
	if len(matches) == 0 && len(targets) == 0 {
		return false, nil
	}
	return s.Local.RecordQuestEnemyDeath(ctx, role.AccountID, role.ID, run.RunID, entity, run.StartedAt, matches, targets...)
}

func huntMatch(en *Entry, run *dungeon.Session, entity uint16) bool {
	// A single-target story hunt counts its confirmed source target even
	// when the cinematic reports no killer. Counted, APC and wildcard hunts
	// still require owned deaths; drops and experience keep their own guard.
	if en == nil || !en.Implemented || (en.Model != SingleHuntEnemy && en.Model != CountedHuntEnemy && !strings.HasPrefix(en.Model, APCHuntPrefix) && !strings.HasPrefix(en.Model, PhysicalMonsterWildcardPrefix)) || en.ID == 0 || en.ID >= 65535 ||
		run == nil || !run.Loaded || !run.Dead[entity] ||
		(run.Unowned[entity] && en.Model != SingleHuntEnemy) || run.Definition.ID != en.HuntDungeon {
		return false
	}
	questMaze := en.ID == uint32(run.Maze.Quest) || en.MainQuest != 0 && en.MainQuest == uint32(run.Maze.Quest)
	// A counted QST names its dungeon and template without requiring a
	// dedicated story maze. Its accepted-before-run and N-kill decrement
	// remain owned by RecordQuestEnemyDeath.
	if !questMaze && (en.Model != CountedHuntEnemy || run.Maze.Quest != 0) {
		return false
	}
	for _, monster := range run.Monsters {
		apc := strings.HasPrefix(en.Model, APCHuntPrefix)
		wildcard := strings.HasPrefix(en.Model, PhysicalMonsterWildcardPrefix)
		if monster.Entity == entity && (wildcard || monster.SourceTemplate() == en.HuntEnemy) && !monster.NonCombat && monster.APC == apc && (!apc || monster.Team == 100) {
			return true
		}
	}
	return false
}
