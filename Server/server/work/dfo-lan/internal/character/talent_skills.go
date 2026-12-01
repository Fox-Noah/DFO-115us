package character

import (
	"dfolan/internal/catalog/pvf"

	"fmt"
)

// TalentPolicy is authored alongside SKL and sptable in the current script source.
type TalentPolicy struct {
	Version   uint8                                   `json:"version"`
	Initial   uint16                                  `json:"initial"`
	PerLevel  uint16                                  `json:"per_level"`
	Managed   map[byte]map[uint16]bool                `json:"managed"`
	Revisions map[byte]map[uint16]TalentSkillRevision `json:"revisions,omitempty"`
}

type TalentSkillRevision struct {
	Cap      byte
	OldCosts []int32
}

func (p *TalentPolicy) levelPoints() uint16 {
	if p.PerLevel != 0 {
		return p.PerLevel
	}
	return 1
}

func (p *TalentPolicy) budget(level byte) uint16 {
	return p.Initial + (uint16(level)-1)*p.levelPoints()
}

func readTalentPolicy(a pvf.Reader) (*TalentPolicy, error) {
	const path = "etc/talentskillpolicy.etc"
	if _, ok := a.FindFile(path); !ok {
		return nil, nil
	}
	cells, err := a.Tokens(path)
	if err != nil {
		return nil, err
	}
	p := &TalentPolicy{Managed: map[byte]map[uint16]bool{}, Revisions: map[byte]map[uint16]TalentSkillRevision{}}
	tag := ""
	var pairs, revisions []int32
	for _, t := range cells {
		if t.Type == 3 {
			tag = t.Text
			continue
		}
		if t.Type != 0 {
			return nil, fmt.Errorf("noninteger talent policy")
		}
		switch tag {
		case "[version]":
			if t.Value < 2 || t.Value > 255 {
				return nil, fmt.Errorf("invalid talent skill policy version")
			}
			p.Version = uint8(t.Value)
		case "[initial skill points]":
			if t.Value < 1 || t.Value > 65535 {
				return nil, fmt.Errorf("invalid initial skill points")
			}
			p.Initial = uint16(t.Value)
		case "[skill points per level]":
			p.PerLevel = uint16(t.Value)
		case "[managed skills]":
			pairs = append(pairs, t.Value)
		case "[skill revisions]":
			revisions = append(revisions, t.Value)
		}
	}
	if p.Version < 2 || p.Initial == 0 || len(pairs)%2 != 0 ||
		(p.Version == 3 && p.PerLevel != 3) || (p.Version >= 4 && p.PerLevel != 2) {
		return nil, fmt.Errorf("invalid talent skill policy")
	}
	for i := 0; i < len(pairs); i += 2 {
		job, id := byte(pairs[i]), uint16(pairs[i+1])
		if p.Managed[job] == nil {
			p.Managed[job] = map[uint16]bool{}
		}
		p.Managed[job][id] = true
	}
	for i := 0; i < len(revisions); {
		if len(revisions)-i < 4 {
			return nil, fmt.Errorf("incomplete talent skill revision")
		}
		job, id, cap, count := revisions[i], revisions[i+1], revisions[i+2], revisions[i+3]
		i += 4
		if job < 0 || job > 16 || id <= 0 || id > 65535 || cap < 0 || cap > 255 || count < 1 || int(count) > len(revisions)-i {
			return nil, fmt.Errorf("invalid talent skill revision")
		}
		if p.Revisions[byte(job)] == nil {
			p.Revisions[byte(job)] = map[uint16]TalentSkillRevision{}
		}
		costs := append([]int32(nil), revisions[i:i+int(count)]...)
		for _, cost := range costs {
			if cost < 0 {
				return nil, fmt.Errorf("invalid previous talent skill cost")
			}
		}
		if _, duplicate := p.Revisions[byte(job)][uint16(id)]; duplicate || !p.Managed[byte(job)][uint16(id)] {
			return nil, fmt.Errorf("duplicate or unmanaged talent skill revision")
		}
		p.Revisions[byte(job)][uint16(id)] = TalentSkillRevision{Cap: byte(cap), OldCosts: costs}
		i += int(count)
	}
	return p, nil
}

func (s *Service) talentPolicy() *TalentPolicy {
	if s == nil || s.Learning == nil {
		return nil
	}
	return s.Learning.Talent
}
