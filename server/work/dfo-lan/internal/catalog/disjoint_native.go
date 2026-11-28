package catalog

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
	"math"
)

const DisjointRulesPath = "etc/disjoint.etc"

type DisjointAdditionalConst struct{ Divisor1, Divisor2, Chance1 float64 }
type DisjointExpandConst struct{ Divisor, GreatChance, NormalChance float64 }
type DisjointRuleGroup struct {
	MinLevel, MaxLevel      int32
	CubeBase                float64
	CubeRarityMultipliers   []float64
	AdditionalResult        [][]uint32
	AdditionalConst         []DisjointAdditionalConst
	ExpandResult            [][]uint32
	ExpandConst             []DisjointExpandConst
	BanTradableExpandResult [][]uint32
	SubExpandResult         [][]uint32
	SubExpandConst          []DisjointExpandConst
}
type DisjointEventReward struct{ Template, Count uint32 }
type DisjointRules struct {
	Source        pvf.ArchiveSnapshot
	Script        ScriptRecord
	CubeTemplates []uint32
	Groups        []DisjointRuleGroup
	ExcludeExpand map[uint32]bool
	Events        map[uint32]DisjointEventReward
}

// ImportDisjointRules retains current repeated candidates: repetition is source
// weighting, not a duplicate to remove. An empty declared group stays empty.
func ImportDisjointRules(a pvf.Reader) (*DisjointRules, error) {
	s, err := ResolveScript(a, DisjointRulesPath)
	if err != nil {
		return nil, err
	}
	r, err := ParseDisjointRules(s.Cells)
	if err != nil {
		return nil, err
	}
	r.Source, r.Script = a.Snapshot(), s
	r.Script.Cells = nil
	return r, nil
}

func disjointNumber(t pvf.Token) (float64, error) {
	var n float64
	switch t.Type {
	case 0:
		n = float64(t.Value)
	case 2:
		n = float64(math.Float32frombits(uint32(t.Value)))
	default:
		return 0, fmt.Errorf("disjoint: nonnumeric cell")
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0, fmt.Errorf("disjoint: invalid numeric cell")
	}
	return n, nil
}
func disjointIDs(cells []pvf.Token) ([]uint32, error) {
	out := make([]uint32, 0, len(cells))
	for _, t := range cells {
		if t.Type != 0 || t.Value < 0 {
			return nil, fmt.Errorf("disjoint: invalid integer")
		}
		out = append(out, uint32(t.Value))
	}
	return out, nil
}
func disjointBuckets(cells []pvf.Token) ([][]uint32, error) {
	values, err := disjointIDs(cells)
	if err != nil {
		return nil, err
	}
	var out [][]uint32
	for i := 0; i < len(values); {
		count := uint64(values[i])
		i++
		if count > uint64(len(values)-i) {
			return nil, fmt.Errorf("disjoint: incomplete result bucket")
		}
		row := append([]uint32(nil), values[i:i+int(count)]...)
		for _, id := range row {
			if id == 0 {
				return nil, fmt.Errorf("disjoint: zero result template")
			}
		}
		out = append(out, row)
		i += int(count)
	}
	return out, nil
}
func disjointConstants(cells []pvf.Token, buckets [][]uint32) ([][3]float64, error) {
	out := make([][3]float64, len(buckets))
	pos := 0
	for i, row := range buckets {
		width := 3
		if len(row) == 0 {
			width = 1
		}
		if pos+width > len(cells) {
			return nil, fmt.Errorf("disjoint: incomplete result constants")
		}
		for j := 0; j < width; j++ {
			n, err := disjointNumber(cells[pos+j])
			if err != nil {
				return nil, err
			}
			out[i][j] = n
		}
		if width == 1 && out[i][0] != 0 {
			return nil, fmt.Errorf("disjoint: nonzero empty-bucket constant")
		}
		pos += width
	}
	if pos != len(cells) {
		return nil, fmt.Errorf("disjoint: excess result constants")
	}
	return out, nil
}

func parseDisjointGroup(fields map[string][]pvf.Token) (DisjointRuleGroup, error) {
	var g DisjointRuleGroup
	rangeCells := fields["[group]"]
	if len(rangeCells) != 2 || rangeCells[0].Type != 0 || rangeCells[1].Type != 0 || rangeCells[0].Value < 0 || rangeCells[1].Value <= rangeCells[0].Value {
		return g, fmt.Errorf("disjoint: invalid level range")
	}
	g.MinLevel, g.MaxLevel = rangeCells[0].Value, rangeCells[1].Value
	cube := fields["[cube creation const]"]
	if len(cube) > 0 {
		n, err := disjointNumber(cube[0])
		if err != nil || n <= 0 {
			return g, fmt.Errorf("disjoint: invalid cube base")
		}
		g.CubeBase = n
		for _, t := range cube[1:] {
			v, e := disjointNumber(t)
			if e != nil {
				return g, e
			}
			g.CubeRarityMultipliers = append(g.CubeRarityMultipliers, v)
		}
	}
	var err error
	if g.AdditionalResult, err = disjointBuckets(fields["[additional result]"]); err != nil {
		return g, err
	}
	rows, err := disjointConstants(fields["[additional result const]"], g.AdditionalResult)
	if err != nil {
		return g, err
	}
	for i, r := range rows {
		if r[2] > 100 || (len(g.AdditionalResult[i]) > 0 && (r[0] <= 0 || r[1] <= 0)) {
			return g, fmt.Errorf("disjoint: invalid additional formula")
		}
		g.AdditionalConst = append(g.AdditionalConst, DisjointAdditionalConst{r[0], r[1], r[2]})
	}
	parseExpand := func(resultTag, constTag string) ([][]uint32, []DisjointExpandConst, error) {
		b, e := disjointBuckets(fields[resultTag])
		if e != nil {
			return nil, nil, e
		}
		r, e := disjointConstants(fields[constTag], b)
		if e != nil {
			return nil, nil, e
		}
		var out []DisjointExpandConst
		for i, v := range r {
			if v[1] > 100 || v[2] > 100 || (len(b[i]) > 0 && v[0] <= 0) {
				return nil, nil, fmt.Errorf("disjoint: invalid expand formula")
			}
			out = append(out, DisjointExpandConst{v[0], v[1], v[2]})
		}
		return b, out, nil
	}
	if g.ExpandResult, g.ExpandConst, err = parseExpand("[additional result expand]", "[additional result expand const]"); err != nil {
		return g, err
	}
	if g.SubExpandResult, g.SubExpandConst, err = parseExpand("[additional result sub expand]", "[additional result sub expand const]"); err != nil {
		return g, err
	}
	if g.BanTradableExpandResult, err = disjointBuckets(fields["[additional result expand by ban tradable option]"]); err != nil {
		return g, err
	}
	if len(g.BanTradableExpandResult) > 0 && len(g.BanTradableExpandResult) != len(g.ExpandResult) {
		return g, fmt.Errorf("disjoint: ban-tradable bucket mismatch")
	}
	return g, nil
}

func ParseDisjointRules(cells []pvf.Token) (*DisjointRules, error) {
	r := &DisjointRules{ExcludeExpand: map[uint32]bool{}, Events: map[uint32]DisjointEventReward{}}
	inside := false
	declared := false
	var group map[string][]pvf.Token
	tag := ""
	cubeKind := ""
	for _, t := range cells {
		if t.Type == 3 {
			switch t.Text {
			case "[disjoint lv group]":
				if inside {
					return nil, fmt.Errorf("disjoint: nested level groups")
				}
				inside = true
				declared = true
			case "[/disjoint lv group]":
				if !inside || group != nil {
					return nil, fmt.Errorf("disjoint: unclosed group")
				}
				inside = false
			case "[group]":
				if inside {
					if group != nil {
						return nil, fmt.Errorf("disjoint: nested group")
					}
					group = map[string][]pvf.Token{}
				}
			case "[/group]":
				if inside {
					if group == nil {
						return nil, fmt.Errorf("disjoint: unmatched group")
					}
					g, e := parseDisjointGroup(group)
					if e != nil {
						return nil, e
					}
					for _, old := range r.Groups {
						if g.MinLevel < old.MaxLevel && old.MinLevel < g.MaxLevel {
							return nil, fmt.Errorf("disjoint: overlapping level groups")
						}
					}
					r.Groups = append(r.Groups, g)
					group = nil
				}
			}
			tag = t.Text
			if tag == "[cube index]" {
				cubeKind = ""
			} else if tag == "[no element]" {
				cubeKind = tag
			} else if tag == "[/cube index]" {
				cubeKind = ""
			}
			continue
		}
		if group != nil {
			group[tag] = append(group[tag], t)
			continue
		}
		if tag == "[cube index]" && t.Type == 6 {
			cubeKind = t.Text
			continue
		}
		if cubeKind == "[no element]" {
			id, e := disjointIDs([]pvf.Token{t})
			if e != nil || id[0] == 0 {
				return nil, fmt.Errorf("disjoint: invalid cube template")
			}
			r.CubeTemplates = append(r.CubeTemplates, id[0])
		}
		if tag == "[exclude additional result expand]" {
			id, e := disjointIDs([]pvf.Token{t})
			if e != nil {
				return nil, e
			}
			r.ExcludeExpand[id[0]] = true
		}
	}
	if inside || group != nil || !declared {
		return nil, fmt.Errorf("disjoint: missing/unclosed level groups")
	}
	// Event triples are independent of level groups and carry exact counts.
	for i := 0; i < len(cells); i++ {
		if cells[i].Type != 3 || cells[i].Text != "[event result]" {
			continue
		}
		start := i + 1
		i = start
		for i < len(cells) && cells[i].Type != 3 {
			i++
		}
		v, e := disjointIDs(cells[start:i])
		if e != nil || len(v)%3 != 0 {
			return nil, fmt.Errorf("disjoint: invalid event triples")
		}
		for j := 0; j < len(v); j += 3 {
			if v[j] == 0 || v[j+1] == 0 || v[j+2] == 0 {
				return nil, fmt.Errorf("disjoint: invalid event reward")
			}
			if _, ok := r.Events[v[j]]; ok {
				return nil, fmt.Errorf("disjoint: duplicate event input")
			}
			r.Events[v[j]] = DisjointEventReward{v[j+1], v[j+2]}
		}
	}
	return r, nil
}

// ValidateDisjointReferences checks only current, actually declared outputs.
func ValidateDisjointReferences(r *DisjointRules, index ItemIndex) error {
	if r == nil {
		return fmt.Errorf("disjoint: item source mismatch")
	}
	check := func(id uint32) error {
		v, ok := index.Items[id]
		if !ok || v.Kind != "stackable" {
			return fmt.Errorf("disjoint: output %d not in current stackable index", id)
		}
		return nil
	}
	for _, id := range r.CubeTemplates {
		if e := check(id); e != nil {
			return e
		}
	}
	for _, g := range r.Groups {
		for _, table := range [][][]uint32{g.AdditionalResult, g.ExpandResult, g.BanTradableExpandResult, g.SubExpandResult} {
			for _, row := range table {
				for _, id := range row {
					if e := check(id); e != nil {
						return e
					}
				}
			}
		}
	}
	for _, v := range r.Events {
		if e := check(v.Template); e != nil {
			return e
		}
	}
	return nil
}
