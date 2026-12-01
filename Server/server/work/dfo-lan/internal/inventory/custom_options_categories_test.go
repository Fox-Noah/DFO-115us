package inventory

import (
	"dfolan/internal/catalog/pvf"
	"testing"
)

func TestCustomCategoryBudgetsSurviveLargeSkillPool(t *testing.T) {
	c := &CustomOptionCatalog{Policies: map[uint16]CustomOptionPolicy{}, CategoryWeights: map[string]uint32{"general": 70, "rare": 10, "skill": 20}}
	pool := []CustomOptionChoice{{1, 1}, {2, 1}}
	c.Policies[1] = CustomOptionPolicy{Job: "all", Category: "general", Family: "guard"}
	c.Policies[2] = CustomOptionPolicy{Job: "all", Category: "rare", Family: "white"}
	for id := uint16(3); id < 3003; id++ {
		pool = append(pool, CustomOptionChoice{id, 120})
		c.Policies[id] = CustomOptionPolicy{Job: "knight", Growtypes: 16, Category: "skill", Family: "skill"}
	}
	owner := CustomOptionOwner{Job: "knight", Advancement: 4}
	buckets := c.buckets(pool, owner, nil, nil)
	if len(buckets) != 3 {
		t.Fatal(buckets)
	}
	for _, b := range buckets {
		if b.Weight != c.CategoryWeights[b.Category] {
			t.Fatal("candidate count changed category budget", b)
		}
	}
	seen := map[string]bool{}
	for n := 0; n < 256; n++ {
		p, err := c.rollPool(pool, owner, nil, nil)
		if err != nil || len(p) == 0 {
			t.Fatal(err)
		}
		cat := c.Policies[p[0].ID].Category
		seen[cat] = true
		for _, choice := range p {
			if c.Policies[choice.ID].Category != cat {
				t.Fatal("mixed category")
			}
		}
	}
	if len(seen) != 3 {
		t.Fatal("category unreachable", seen)
	}
	// The wrong job or an already-used family removes that category before
	// selection. It must not create empty rolls or bypass ownership filters.
	for _, tc := range []struct {
		owner    CustomOptionOwner
		families map[string]bool
	}{
		{CustomOptionOwner{Job: "gunner", Advancement: 4}, nil},
		{owner, map[string]bool{"skill": true}},
	} {
		bs := c.buckets(pool, tc.owner, nil, tc.families)
		if len(bs) != 2 {
			t.Fatal("skill filtering", len(bs))
		}
		for _, b := range bs {
			if b.Category == "skill" {
				t.Fatal("filtered skill remained")
			}
		}
	}
	if len(c.buckets(pool, owner, map[uint16]bool{1: true, 2: true}, map[string]bool{"skill": true})) != 0 {
		t.Fatal("exhausted choices remained")
	}
}

func TestCustomCategoryPolicyAndLegacyCompatibility(t *testing.T) {
	s := func(v string) pvf.Token { return pvf.Token{Type: 6, Text: v} }
	i := func(v int32) pvf.Token { return pvf.Token{Type: 0, Value: v} }
	tag := func(v string) pvf.Token { return pvf.Token{Type: 3, Text: "[" + v + "]"} }
	cells := []pvf.Token{tag("option category weight"), s("general"), i(40), tag("/option category weight"), tag("option policy"), i(1), s("all"), i(255), s("legacy"), tag("/option policy"), tag("option policy"), i(2), s("all"), i(255), s("new"), s("general"), tag("/option policy")}
	c := &CustomOptionCatalog{Policies: map[uint16]CustomOptionPolicy{}}
	if err := c.importPolicy(cells); err != nil {
		t.Fatal(err)
	}
	if c.Policies[1].Family != "legacy" || c.Policies[2].Category != "general" {
		t.Fatal(c.Policies)
	}
	cells[len(cells)-2] = s("unknown")
	if c.importPolicy(cells) == nil {
		t.Fatal("unknown category accepted")
	}
	c = &CustomOptionCatalog{Policies: map[uint16]CustomOptionPolicy{}}
	bs := c.buckets([]CustomOptionChoice{{1, 120}, {2, 8}}, CustomOptionOwner{}, nil, nil)
	if len(bs) != 1 || len(bs[0].Choices) != 2 || bs[0].Choices[1].Weight != 8 {
		t.Fatal("legacy flat weights changed", bs)
	}
}
