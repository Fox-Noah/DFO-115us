package character

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"testing"
)

func nativeTalentFixture(job byte) (*Service, byte) {
	adv := byte(1)
	if job == 9 || job == 10 {
		adv = 0
	}
	ints := func(values ...int32) []pvf.Token {
		out := make([]pvf.Token, len(values))
		for i, v := range values {
			out[i] = pvf.Token{Type: 0, Value: v}
		}
		return out
	}
	defs := map[uint16]LearningDefinition{}
	for id := uint16(1); id <= 5; id++ {
		defs[id] = LearningDefinition{Job: job, ID: id, Fields: map[string][]pvf.Token{
			"[type]": {{Type: 3, Text: "[active]"}}, "[required level]": ints(1),
			"[maximum level]": ints(10), "[required level range]": ints(10),
			"[growtype maximum level]": ints(10, 10), "[purchase cost]": ints(1),
		}}
	}
	defs[2].Fields["[purchase cost]"] = ints(2, 1)
	defs[4].Fields["[purchase cost]"] = ints(3)
	defs[4].Fields["[type]"] = []pvf.Token{{Type: 3, Text: "[passive]"}}
	defs[4].Fields["[growtype maximum level]"] = ints(0, 0)
	defs[5].Fields["[growtype maximum level]"] = ints(0, 0)
	aw := make([]int32, 6)
	aw[4+adv] = 1
	for _, id := range []uint16{4, 5} {
		defs[id].Fields["[awakening maximum level]"] = ints(aw...)
	}
	return &Service{
		Rules: Rules{InitialLevel: 1, MaxCharacters: 24},
		Catalog: catalog.Characters{Professions: map[byte]catalog.Profession{job: {
			InitialSkills: []int32{1, 1, 1}, InitialAttributes: map[string]float32{"[hp max]": 100},
			AdvancementSkills: map[byte][]int32{adv: {2, 1, 1}},
			AwakeningSkills:   map[byte]map[byte][]int32{adv: {3: {4, 1}}},
		}}},
		Learning: &LearningCatalog{index: map[byte]map[uint16]LearningDefinition{job: defs},
			Talent: &TalentPolicy{Version: 2, Initial: 1, Managed: map[byte]map[uint16]bool{job: {1: true, 2: true, 3: true, 4: true, 5: true}}}},
	}, adv
}

type nativeCreationStore struct {
	Store
	roles []Character
}

func (s *nativeCreationStore) Characters(_ context.Context, account int64) ([]Character, error) {
	var out []Character
	for _, role := range s.roles {
		if role.AccountID == account {
			out = append(out, role)
		}
	}
	return out, nil
}

func (s *nativeCreationStore) CreateCharacter(_ context.Context, role Character, _ int) (Character, error) {
	role.ID = int64(len(s.roles) + 1)
	s.roles = append(s.roles, role)
	return role, nil
}

func TestNewTalentAccountsKeepNativeSkillsOnBothResetPaths(t *testing.T) {
	for job := byte(0); job < 17; job++ {
		s, adv := nativeTalentFixture(job)
		s.Store = &nativeCreationStore{}
		for account := int64(101); account <= 102; account++ {
			name := fmt.Sprintf("native_%d_%d", job, account)
			request := binary.LittleEndian.AppendUint32([]byte{job}, uint32(len(name)))
			request = append(request, name...)
			request = append(request, 0, 0, 0, 0, 0, 0, 255, 0, adv, 0, 0, 0)
			role, err := s.Create(t.Context(), account, request)
			if err != nil {
				t.Fatalf("job%d creation: %v", job, err)
			}
			var st State
			_ = json.Unmarshal(role.State, &st)
			if st.TalentSkillVersion != 2 || st.SkillPoints != [2]uint16{1, 1} {
				t.Fatal("new account starts with wrong talent state")
			}
			for tree := 0; tree < 2; tree++ {
				for _, auto := range []bool{false, true} {
					st.LearnedSkills[tree] = map[uint16]byte{3: 1}
					st.SkillPoints[tree] = 0
					if auto {
						err = s.resetAutoState(role, &st, byte(tree), 1, false)
					} else {
						err = s.applySkillReset(t.Context(), role, &st, tree, ResetOrdinarySkills)
					}
					known, knownErr := s.knownSkills(role, st, tree)
					if err != nil || knownErr != nil || st.SkillPoints[tree] != 1 || known[1] != 1 || known[2] != 1 || known[3] != 0 || known[4] != 0 || known[5] != 0 {
						t.Fatalf("job%d reset tree%d auto%v lost free skills: %v/%v %+v", job, tree, auto, err, knownErr, known)
					}
				}
			}
			role.State, _ = json.Marshal(st)
			_, _, err = s.applySkillPurchase(role, protocol.SkillPurchase{Entries: []protocol.SkillPurchaseEntry{{ID: 2, Delta: 1, Refund: 1}}}, false)
			if err == nil {
				t.Fatal("native floor was refundable")
			}
		}
	}
}
