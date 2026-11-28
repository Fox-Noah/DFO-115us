package quest

import (
	"context"
	"dfolan/internal/character"
	"encoding/json"
)

func (s *Service) Available(ctx context.Context, role character.Character) ([]uint32, error) {
	var state character.State
	if e := json.Unmarshal(role.State, &state); e != nil {
		return nil, e
	}
	states, e := s.Store.Quests(ctx, role.AccountID, role.ID)
	if e != nil {
		return nil, e
	}
	status := map[uint32]string{}
	for _, q := range states {
		status[uint32(q.ID)] = q.Status
	}
	guideCompleted, err := s.AdventureGuideCompleted(ctx, role)
	if err != nil {
		return nil, err
	}
	if guideCompleted {
		for id := AdventureGuideIntro; id <= AdventureGuideFinal; id++ {
			status[uint32(id)] = "completed"
		}
	}
	job := s.Professions.Professions[role.Profession].Job
	x := s.Index()
	var ids []uint32
	var answers map[uint16]QuestAnswerRequirement
	answersLoaded := false
	for _, id := range x.Ordered {
		if id == 0 || id >= 40000 || status[id] == "completed" {
			continue
		}
		if status[id] == "accepted" {
			ids = append(ids, id)
			continue
		}
		en := x.Entries[id]
		// A quest whose objective or reward this build cannot settle must not
		// be offered: accepting one strands the character on a quest that can
		// be handed in forever without ever completing.
		if !en.Implemented || !en.RewardUsable || !en.GrowUsable || !en.TargetUsable {
			continue
		}
		if uint32(state.Level) < en.MinimumLevel || uint32(state.Level) > en.MaximumLevel {
			continue
		}
		allowed := jobAllowed(en.Jobs, job) && targetCharacterAllowed(en.TargetCharacters, job, state.Advancement, state.Awakening)
		if !prerequisitesMet(en.PrerequisiteGroups, status) {
			allowed = false
		}
		for _, g := range en.GrowTypes {
			if g >= 0 && g != int32(state.Advancement) {
				allowed = false
			}
		}
		if !allowed {
			continue
		}
		collisions := en.Collisions
		if s.Local != nil {
			if en.MainQuest != 0 {
				continue
			}
			// Definition lazy-parses the quest's own .qst; running it for all
			// ~2800 ids instead of only the index-filter survivors put seconds
			// on every character entry.
			d, err := s.Catalog.Definition(id)
			if err != nil {
				return nil, err
			}
			if !s.adventureEquipmentSupported(d) || s.roleEligibility(d)(role) != nil {
				continue
			}
			req, err := s.answerRequirements(d)
			if err != nil {
				continue
			}
			if len(req) > 0 {
				if !answersLoaded {
					var ae error
					answers, ae = s.Local.CompletedQuestAnswers(ctx, role.AccountID, role.ID)
					if ae != nil {
						return nil, ae
					}
					answersLoaded = true
				}
				match := true
				for _, r := range req {
					a, ok := answers[r.Quest]
					if !ok || a.Answer != r.Answer {
						match = false
					}
				}
				if !match {
					continue
				}
			}
			raw, err := collisionQuests(d)
			if err != nil {
				continue
			}
			collisions = nil
			for _, q := range raw {
				collisions = append(collisions, uint32(q))
			}
		}
		if !collisionsBlocked(collisions, status) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// collisionsBlocked reports whether a mutually exclusive branch peer is
// already taken: [collision quest] quests (Silent City faction, job change,
// ...) must disappear from the available list once the character accepted or
// completed one of them, so the remaining branches cannot be re-chosen.
func collisionsBlocked(collisions []uint32, status map[uint32]string) bool {
	for _, c := range collisions {
		if s, ok := status[c]; ok && (s == "accepted" || s == "completed") {
			return true
		}
	}
	return false
}
