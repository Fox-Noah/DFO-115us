package inventory

import (
	"dfolan/internal/catalog/pvf"
	"testing"
)

func TestHellEpicCandidateDoesNotBroadenOrdinaryPool(t *testing.T) {
	row := EquipmentDefinition{ID: 100, Fields: map[string][]pvf.Token{"[grade]": {{Type: 0, Value: 60}}, "[rarity]": {{Type: 0, Value: 4}}, "[creation rate]": {{Type: 0, Value: 20}}, "[durability]": {{Type: 0, Value: 35}}, "[equipment type]": {{Type: 6, Text: "[weapon]"}}, "[attach type]": {{Type: 6, Text: "[free]"}}}}
	got, ok := hellPartyDropCandidate(row)
	if !ok || got.Rarity != 4 || got.Weight != 20 || got.Durability != 35 {
		t.Fatal("source epic was filtered", got)
	}
	if _, ok := ordinaryDropCandidate(row); ok {
		t.Fatal("Hell acceptance broadened ordinary pool")
	}
	for _, grade := range []int32{201, 2147483647} {
		row.Fields["[grade]"][0].Value = grade
		if got, ok := hellPartyDropCandidate(row); !ok || got.Grade != grade || got.Weight != 20 {
			t.Fatal("current positive Hell grade rejected/rewritten", got)
		}
		if _, ok := ordinaryDropCandidate(row); ok {
			t.Fatal("positive source grade broadened ordinary rarity eligibility")
		}
	}
	for _, grade := range []int32{0, -1} {
		row.Fields["[grade]"][0].Value = grade
		if _, ok := hellPartyDropCandidate(row); ok {
			t.Fatal("nonpositive Hell grade accepted")
		}
	}
	row.Fields["[grade]"][0].Value = 201
	delete(row.Fields, "[creation rate]")
	if _, ok := hellPartyDropCandidate(row); ok {
		t.Fatal("missing native creation rate invented a weight")
	}
}
