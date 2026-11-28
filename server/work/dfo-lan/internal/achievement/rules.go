package achievement

// Rule maps one domain event kind onto one achievement counter.
//
// Goal is the completion threshold. Zero means the threshold is unknown and the
// counter is uncapped, which is what the capture shows for every observed
// counter. Setting a goal only stops growth beyond it; it never grants a reward,
// because no reward or completion notice of this subsystem is proven yet.
type Rule struct {
	ID   uint32
	Goal uint32
}

// RuleSet is the event-to-counter mapping owned by this package.
type RuleSet map[Kind][]Rule

// DefaultRules is the mapping proven by session gf115-20260921-longflow:
//   - item_sold -> 5502001: one CMD22 selling 16 slots produced values 1..16,
//     two slots 17,18, and four later single-slot sells 19..22.
//   - quest_completed -> 1101035: every observed increment (values 2..15) was
//     preceded within 40ms by CMD34, or by CMD46 followed by CMD33.
//
// item_dissolved, item_picked_up and dungeon_cleared stay unmapped because the
// single CMD26 and the 39 CMD43 of this session produced no NOTI2168 at all.
//
// Session gf115_20261006-175258 adds:
//   - item_extracted -> 1103008: each CMD408 expert extraction was followed by
//     a NOTI2168 incrementing 1103008.
//   - item_enchanted -> 1100957: the CMD593 enchant run was followed by a
//     NOTI2168 incrementing 1100957. Both counters live outside the
//     achievement-book id space (they match the adventurer-system counter
//     numbering) and are uncapped in the capture.
func DefaultRules() RuleSet {
	return RuleSet{
		KindItemSold:       {{ID: 5502001}},
		KindQuestCompleted: {{ID: 1101035}},
		KindItemExtracted:  {{ID: 1103008}},
		KindItemEnchanted:  {{ID: 1100957}},
	}
}

// Knows reports whether an id participates in the configured mapping.
func (r RuleSet) Knows(id uint32) bool {
	for _, list := range r {
		for _, rule := range list {
			if rule.ID == id {
				return true
			}
		}
	}
	return false
}

// clone returns a defensive copy so a caller cannot mutate the service mapping
// after it is installed.
func (r RuleSet) clone() RuleSet {
	out := make(RuleSet, len(r))
	for k, list := range r {
		out[k] = append([]Rule(nil), list...)
	}
	return out
}
