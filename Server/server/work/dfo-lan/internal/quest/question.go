package quest

import (
	"context"
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"encoding/json"
	"fmt"
)

type QuestionObjective struct {
	NPC, Options uint32
	Model        string
}

func Question(d catalog.QuestDefinition) (QuestionObjective, bool) {
	c := d.ObjectiveCells
	if len(d.Pending) > 0 || d.Kind != "[question]" || len(c) != 1 || c[0].Type != 0 || c[0].Value <= 0 || reachSubtype(d) != -1 {
		return QuestionObjective{}, false
	}
	n := 0
	for _, t := range d.Script.Cells {
		if t.Type == 3 && t.Text == "[question info]" {
			n++
		}
	}
	info := cells(d.Script.Cells, "[question info]")
	if n != 1 || len(info) < 3 || len(info) > 258 {
		return QuestionObjective{}, false
	}
	text := make([]string, len(info))
	for i, t := range info {
		switch {
		case t.Type == 6 && t.Text != "":
			text[i] = "literal:" + t.Text
		case t.Type == 8 && t.Reference != "":
			text[i] = "reference:" + t.Reference
		default:
			return QuestionObjective{}, false
		}
	}
	raw, _ := json.Marshal(struct {
		NPC  int32
		Text []string
	}{c[0].Value, text})
	return QuestionObjective{uint32(c[0].Value), uint32(len(info) - 2), fmt.Sprintf("%s%x", QuestQuestionPrefix, sha256.Sum256(raw))}, true
}

func (s *Service) answerRequirements(d catalog.QuestDefinition) ([]QuestAnswerRequirement, error) {
	c := cells(d.Script.Cells, "[pre required quest answer]")
	if len(c) == 0 {
		return nil, nil
	}
	n := 0
	for _, t := range d.Script.Cells {
		if t.Type == 3 && t.Text == "[pre required quest answer]" {
			n++
		}
	}
	if n != 1 || len(c) != 2 || c[0].Type != 0 || c[1].Type != 0 || c[0].Value <= 0 || c[0].Value >= 65535 || c[1].Value < 0 || c[1].Value > 255 {
		return nil, fmt.Errorf("unsupported quest answer prerequisite")
	}
	parent, sourceErr := s.Catalog.Definition(uint32(c[0].Value))
	found := sourceErr == nil
	q, ok := Question(parent)
	if !found || !ok || uint32(c[1].Value) >= q.Options {
		return nil, fmt.Errorf("quest answer source missing or changed")
	}
	return []QuestAnswerRequirement{{Quest: uint16(parent.ID), Answer: byte(c[1].Value), Model: q.Model}}, nil
}

func collisionQuests(d catalog.QuestDefinition) ([]uint16, error) {
	c := cells(d.Script.Cells, "[collision quest]")
	var out []uint16
	seen := map[uint16]bool{}
	for _, t := range c {
		if t.Type != 0 || t.Value <= 0 || t.Value >= 65535 || seen[uint16(t.Value)] {
			return nil, fmt.Errorf("unsupported quest collision condition")
		}
		seen[uint16(t.Value)] = true
		// A self collision forbids repeating this quest. Its own accepted/completed
		// lifecycle is already enforced by the storage owner; adding it to the
		// cross-quest exclusion list would make accepting its valid source impossible.
		if uint32(t.Value) == d.ID {
			continue
		}
		out = append(out, uint16(t.Value))
	}
	return out, nil
}

func (s *Service) roleEligibility(d catalog.QuestDefinition) func(character.Character) error {
	return func(role character.Character) error {
		var st character.State
		if err := json.Unmarshal(role.State, &st); err != nil {
			return err
		}
		job := s.Professions.Professions[role.Profession].Job
		if !jobAllowed(d.Jobs, job) || !characterTargetAllows(d, job, st) {
			return fmt.Errorf("quest character requirement not met")
		}
		for _, g := range cells(d.Script.Cells, "[grow type]") {
			if g.Type != 0 || g.Value >= 0 && g.Value != int32(st.Advancement) {
				return fmt.Errorf("quest advancement requirement not met")
			}
		}
		return s.creatureEligibility(d, role.State)
	}
}

func (s *Service) acceptanceConditions(d catalog.QuestDefinition) (*QuestAcceptanceConditions, error) {
	a, err := s.answerRequirements(d)
	if err != nil {
		return nil, err
	}
	excluded, err := collisionQuests(d)
	if err != nil {
		return nil, err
	}
	return &QuestAcceptanceConditions{Answers: a, Excluded: excluded, CheckRole: s.roleEligibility(d)}, nil
}

func (s *Service) AnswerQuestion(ctx context.Context, role character.Character, id uint16, answer byte, npc uint32) error {
	d, sourceErr := s.Catalog.Definition(uint32(id))
	found := sourceErr == nil
	q, ok := Question(d)
	if !found || !ok || npc != q.NPC {
		return fmt.Errorf("question NPC or source does not match")
	}
	return s.Local.RecordQuestAnswer(ctx, role.AccountID, role.ID, id, answer, q.Options, q.Model, s.roleEligibility(d))
}
