package character

import (
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/json"

	"testing"
)

func TestTalentLearningIntervalsPrerequisitesAndRefund(t *testing.T) {
	s, role, st := localEntryFixture(t)
	ints := func(v ...int32) []pvf.Token {
		r := make([]pvf.Token, len(v))
		for i, n := range v {
			r[i] = pvf.Token{Type: 0, Value: n}
		}
		return r
	}
	d := s.Learning.index[0][1]
	d.Fields["[required level range]"] = ints(10)
	d.Fields["[maximum level]"] = ints(20)
	d.Fields["[growtype maximum level]"] = ints(10)
	d.Fields["[purchase cost]"] = ints(1)
	s.Learning.index[0][1] = d
	st.Level = 10
	st.InitialSkills = nil
	st.SkillPoints = [2]uint16{10, 10}
	role.State, _ = json.Marshal(st)
	req := protocol.SkillPurchase{Tree: 0, Entries: []protocol.SkillPurchaseEntry{{ID: 1, Delta: 2}}}
	if _, _, err := s.applySkillPurchase(role, req, false); err == nil {
		t.Fatal("second rank before level11")
	}
	st.Level = 11
	role.State, _ = json.Marshal(st)
	next, _, err := s.applySkillPurchase(role, req, false)
	if err != nil {
		t.Fatal(err)
	}
	var out State
	_ = json.Unmarshal(next, &out)
	if out.SkillPoints[0] != 8 || out.LearnedSkills[0][1] != 2 {
		t.Fatal("new SP charge")
	}
	role.State = next
	req.Entries[0].Refund = 1
	next, _, err = s.applySkillPurchase(role, req, false)
	if err != nil {
		t.Fatal(err)
	}
	out = State{}
	_ = json.Unmarshal(next, &out)
	if out.SkillPoints[0] != 10 || len(out.LearnedSkills[0]) != 0 {
		t.Fatal("new SP refund")
	}
}
