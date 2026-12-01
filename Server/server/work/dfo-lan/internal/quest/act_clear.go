package quest

import (
	"dfolan/internal/character"
	"fmt"
	"slices"
)

// ActClearPlan selects only epic quests that the character has already
// accepted. CMD1422 does not carry a quest ID, so the persisted accepted set is
// the only source-backed boundary for the current Act quest(s). In particular,
// completing one quest must not recursively add its newly unlocked successor.
func (s *Service) ActClearPlan(role character.Character, states []QuestState) ([]uint16, error) {

	ids := make([]uint16, 0, 1)
	for _, q := range states {
		if q.Status != "accepted" {
			continue
		}

		d, sourceErr := s.Catalog.Definition(uint32(q.ID))
		ok := sourceErr == nil
		if !ok {
			return nil, fmt.Errorf("accepted quest %d absent from source index", q.ID)
		}
		if d.Kind == "[question]" {
			return nil, fmt.Errorf("question %d requires its recorded choice and reward settlement", q.ID)
		}
		if mainQuest(d) != 0 || isSequence(q.ProgressModel) {
			continue
		}
		grade := cells(d.Script.Cells, "[grade]")
		if len(grade) == 1 && grade[0].Type == 6 && grade[0].Text == "[epic]" {
			ids = append(ids, q.ID)
		}
	}
	slices.Sort(ids)
	return ids, nil
}
