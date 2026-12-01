package quest

import "dfolan/internal/catalog"

// This policy restores the ordinary source quest route. It is not a claim
// about the unobserved official action206 acknowledgement or landing point.
const SingleUseAirship = "source-airship-item-use-remaining-v1"

func AirshipItemObjective(d catalog.QuestDefinition) bool {
	c := d.ObjectiveCells
	sub := cells(d.Script.Cells, "[sub type]")
	if d.ID != 12122 || d.Kind != "[use item]" || len(d.Pending) != 0 || len(c) != 3 || len(sub) != 1 || sub[0].Type != 0 || sub[0].Value != 1 {
		return false
	}
	for i, v := range []int32{1, 10312154, 1} {
		if c[i].Type != 0 || c[i].Value != v {
			return false
		}
	}
	return true
}
