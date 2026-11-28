package quest

import (
	"dfolan/internal/catalog"
	"dfolan/internal/character"
)

type TargetCharacter struct {
	Job             string
	Grow, Awakening int32
}

// Each three-cell alternative names one job, growtype and awakening; -1 is
// a wildcard. Source 3597 names fifteen mutually exclusive jobs, so matching
// all tuples simultaneously would make its mainline impossible. Preserve the
// alternatives and their individual stage constraints instead of dropping
// the whole field or widening it to every present-day profession.
func CharacterTargets(d catalog.QuestDefinition) (targets []TargetCharacter, present, valid bool) {
	return parseCharacterTargets(d, "[target character]")
}

func nonCharacterTargets(d catalog.QuestDefinition) ([]TargetCharacter, bool, bool) {
	return parseCharacterTargets(d, "[non target character]")
}

func parseCharacterTargets(d catalog.QuestDefinition, tag string) (targets []TargetCharacter, present, valid bool) {
	c := cells(d.Script.Cells, tag)
	if len(c) == 0 {
		return nil, false, true
	}
	if len(c)%3 != 0 {
		return nil, true, false
	}
	for i := 0; i < len(c); i += 3 {
		if c[i].Type != 6 || c[i].Text == "" || c[i+1].Type != 0 || c[i+2].Type != 0 || c[i+1].Value < -1 || c[i+1].Value > 15 || c[i+2].Value < -1 || c[i+2].Value > 3 {
			return nil, true, false
		}
		targets = append(targets, TargetCharacter{c[i].Text, c[i+1].Value, c[i+2].Value})
	}
	return targets, true, true
}

// Single-target compatibility view used by the awakening fixture generator.
// It must not silently choose a profession from a multi-target source row.
func CharacterTarget(d catalog.QuestDefinition) (job string, grow, awakening int32, present, valid bool) {
	a, present, valid := CharacterTargets(d)
	if !present {
		return "", 0, 0, false, true
	}
	if !valid || len(a) != 1 {
		return "", 0, 0, true, false
	}
	return a[0].Job, a[0].Grow, a[0].Awakening, true, true
}

func characterTargetAllows(d catalog.QuestDefinition, job string, state character.State) bool {
	a, present, valid := CharacterTargets(d)
	if !valid {
		return false
	}
	excluded, _, exValid := nonCharacterTargets(d)
	if !exValid {
		return false
	}
	for _, t := range excluded {
		if targetCharacterMatches(t, job, state) {
			return false
		}
	}
	if !present {
		return true
	}
	for _, t := range a {
		if targetCharacterMatches(t, job, state) {
			return true
		}
	}
	return false
}

func targetCharacterMatches(t TargetCharacter, job string, state character.State) bool {
	return (t.Job == "[all]" || t.Job == job) && (t.Grow < 0 || t.Grow == int32(state.Advancement)) && (t.Awakening < 0 || t.Awakening == int32(state.Awakening))
}
