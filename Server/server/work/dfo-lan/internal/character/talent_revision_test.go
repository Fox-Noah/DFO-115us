package character

import (
	"dfolan/internal/catalog/pvf"
	"encoding/binary"
	"encoding/json"

	"reflect"
	"testing"
)

type talentPolicyReader struct {
	pvf.Reader
	cells []pvf.Token
}

func (r talentPolicyReader) FindFile(string) (pvf.File, bool)   { return pvf.File{}, true }
func (r talentPolicyReader) Tokens(string) ([]pvf.Token, error) { return r.cells, nil }

func TestTalentPolicyV3ReadsLevelPointsAndPreviousCosts(t *testing.T) {
	var tokens []pvf.Token
	add := func(tag string, values ...int32) {
		tokens = append(tokens, pvf.Token{Type: 3, Text: tag})
		for _, value := range values {
			tokens = append(tokens, pvf.Token{Type: 0, Value: value})
		}
	}
	add("[version]", 3)
	add("[initial skill points]", 1)
	add("[skill points per level]", 3)
	add("[managed skills]", 0, 2, 0, 3)
	add("[skill revisions]", 0, 2, 1, 2, 2, 1, 0, 3, 0, 1, 2)
	p, err := readTalentPolicy(talentPolicyReader{cells: tokens})
	if err != nil || p.PerLevel != 3 || p.budget(19) != 55 || p.Revisions[0][2].Cap != 1 ||
		!reflect.DeepEqual(p.Revisions[0][2].OldCosts, []int32{2, 1}) || p.Revisions[0][3].Cap != 0 {
		t.Fatalf("wrong v3 source policy: %+v / %v", p, err)
	}
	if _, err := readTalentPolicy(talentPolicyReader{cells: tokens[:len(tokens)-1]}); err == nil {
		t.Fatal("incomplete revision was accepted")
	}
}

func revisionFixture(job byte) (*Service, byte) {
	s, adv := nativeTalentFixture(job)
	s.Learning.Talent.Version = 3
	s.Learning.Talent.PerLevel = 3
	s.Learning.Talent.Revisions = map[byte]map[uint16]TalentSkillRevision{job: {
		2: {Cap: 1, OldCosts: []int32{2, 1}},
		3: {OldCosts: []int32{2}},
	}}
	for _, id := range []uint16{2, 3} {
		d := s.Learning.index[job][id]
		d.Fields["[purchase cost]"] = []pvf.Token{{Type: 0, Value: 1}}
		s.Learning.index[job][id] = d
	}
	return s, adv
}

func TestTalentV3CreationUsesThreePointsPerCompletedLevel(t *testing.T) {
	s, adv := revisionFixture(0)
	s.Rules.InitialLevel = 19
	s.Store = &nativeCreationStore{}
	name := "v3_highlevel"
	request := binary.LittleEndian.AppendUint32([]byte{0}, uint32(len(name)))
	request = append(request, name...)
	request = append(request, 0, 0, 0, 0, 0, 0, 255, 0, adv, 0, 0, 0)
	role, err := s.Create(t.Context(), 101, request)
	if err != nil {
		t.Fatal(err)
	}
	var out State
	_ = json.Unmarshal(role.State, &out)
	if out.SkillPoints != [2]uint16{55, 55} || out.TalentSkillVersion != 3 {
		t.Fatalf("wrong new character budget: %+v", out)
	}
}
