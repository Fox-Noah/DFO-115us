package catalog

import (
	"dfolan/internal/catalog/pvf"
	"reflect"
	"testing"
)

func disjointTestTag(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
func disjointTestInts(v ...int32) []pvf.Token {
	var out []pvf.Token
	for _, n := range v {
		out = append(out, pvf.Token{Type: 0, Value: n})
	}
	return out
}

func disjointTestCells() []pvf.Token {
	var out []pvf.Token
	add := func(s string, v ...int32) {
		out = append(out, disjointTestTag(s))
		out = append(out, disjointTestInts(v...)...)
	}
	add("[cube index]")
	out = append(out, pvf.Token{Type: 6, Text: "[no element]"})
	out = append(out, disjointTestInts(9001, 9001)...)
	add("[/cube index]")
	add("[disjoint lv group]")
	add("[group]", 10, 20)
	add("[cube creation const]", 10, 1, 2)
	add("[additional result]", 0, 3, 9100, 9200, 9200)
	add("[additional result const]", 0, 2, 4, 25)
	add("[additional result expand]", 0, 1, 9300)
	add("[additional result expand const]", 0, 5, 0, 100)
	add("[additional result sub expand]", 0, 1, 9400)
	add("[additional result sub expand const]", 0, 5, 0, 100)
	add("[/group]")
	add("[/disjoint lv group]")
	add("[exclude additional result expand]", 77)
	add("[/exclude additional result expand]")
	add("[event result]", 77, 9500, 3)
	add("[/event result]")
	return out
}

func TestDisjointNativeCurrentTokensPreserveWeightsAndFormula(t *testing.T) {
	r, err := ParseDisjointRules(disjointTestCells())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.CubeTemplates, []uint32{9001, 9001}) || len(r.Groups) != 1 {
		t.Fatal(r)
	}
	g := r.Groups[0]
	if g.MinLevel != 10 || g.MaxLevel != 20 || g.CubeBase != 10 || !reflect.DeepEqual(g.AdditionalResult[1], []uint32{9100, 9200, 9200}) || g.AdditionalConst[1].Chance1 != 25 || g.ExpandConst[1].NormalChance != 100 || g.SubExpandResult[1][0] != 9400 || !r.ExcludeExpand[77] || r.Events[77].Count != 3 {
		t.Fatal(g, r.Events)
	}
}

func TestDisjointNativeEmptyAndInvalidCurrentDeclarations(t *testing.T) {
	for _, cells := range [][]pvf.Token{
		{disjointTestTag("[disjoint lv group]"), disjointTestTag("[/disjoint lv group]")},
		{disjointTestTag("[disjoint lv group]"), disjointTestTag("[group]"), {Type: 0, Value: 50}, {Type: 0, Value: 60}, disjointTestTag("[/group]"), disjointTestTag("[/disjoint lv group]")},
	} {
		r, e := ParseDisjointRules(cells)
		if e != nil || len(r.Events) != 0 {
			t.Fatal(r, e)
		}
	}
	bad := disjointTestCells()
	for i := range bad {
		if bad[i].Type == 3 && bad[i].Text == "[additional result]" {
			bad[i+2].Value = 999
			break
		}
	}
	if _, e := ParseDisjointRules(bad); e == nil {
		t.Fatal("truncated result bucket accepted")
	}
	if _, e := ParseDisjointRules([]pvf.Token{disjointTestTag("[disjoint lv group]")}); e == nil {
		t.Fatal("unclosed source accepted")
	}
}

func TestDisjointNativeReferencesUseCurrentIndex(t *testing.T) {
	r, e := ParseDisjointRules(disjointTestCells())
	if e != nil {
		t.Fatal(e)
	}
	index := ItemIndex{Items: map[uint32]ItemIndexEntry{}}
	for _, id := range []uint32{9001, 9100, 9200, 9300, 9400, 9500} {
		index.Items[id] = ItemIndexEntry{ID: id, Kind: "stackable"}
	}
	if e = ValidateDisjointReferences(r, index); e != nil {
		t.Fatal(e)
	}
	delete(index.Items, 9500)
	if e = ValidateDisjointReferences(r, index); e == nil {
		t.Fatal("missing actual event payment accepted")
	}
}
