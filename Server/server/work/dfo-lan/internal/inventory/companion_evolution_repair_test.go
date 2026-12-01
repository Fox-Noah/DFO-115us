package inventory

import (
	"encoding/binary"
	"encoding/json"
	"testing"
)

func TestReviewedCompanionGrowthPreservesOldInstance(t *testing.T) {
	for _, template := range []uint32{65091, 65143} {
		if companionForms[template].Stage != 2 {
			t.Fatalf("mature anchor %d is stage %d", template, companionForms[template].Stage)
		}
	}
	maximum := companionThresholds[len(companionThresholds)-1]
	for _, tc := range []struct {
		name  string
		xp    uint32
		stage int
	}{
		{"level30_mature", companionThresholds[28] + 1, 2},
		{"level64_without_level_up", 9346, 3},
		{"level100_evolution_only", maximum, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const key uint32 = 1000027
			pet := BagEquipment{Slot: 26, Template: 65143, CreatureNickname: "旧昵称"}
			row := EquipmentRow(pet)
			binary.LittleEndian.PutUint32(row[6:10], key)
			binary.LittleEndian.PutUint32(row[24:28], key)
			pet.Record = append([]byte(nil), row[:]...)
			raw, err := SaveBag(json.RawMessage(`{"outside":73}`), Bag{
				Version: "ordinary-bag-v1", Worn: []BagEquipment{pet},
				MonsterCompanions: map[uint32]MonsterCompanionProgress{key: {Experience: tc.xp}},
			})
			if err != nil {
				t.Fatal(err)
			}
			next, award, handled, err := AwardMonsterCompanion(raw, 0, 1, false, false, nil)
			if err != nil || !handled {
				t.Fatalf("award: %+v handled=%v err=%v", award, handled, err)
			}
			bag, err := ReadBag(next)
			if err != nil {
				t.Fatal(err)
			}
			item := equippedMonsterCompanion(&bag)
			if item == nil || companionForms[item.Template].Stage != tc.stage || creatureKey(*item, 0) != key ||
				binary.LittleEndian.Uint32(item.Record[24:28]) != key || item.CreatureNickname != pet.CreatureNickname {
				t.Fatalf("lost stage or identity: %+v", item)
			}
			progress := bag.MonsterCompanions[key]
			if progress.Experience != tc.xp+award.Experience || companionLevel(progress.Experience) != companionLevel(tc.xp) {
				t.Fatalf("unexpected XP/level: before=%d after=%+v award=%+v", tc.xp, progress, award)
			}
			if (award.EvolvedTo != 0) != (tc.stage > 2) || (tc.xp == maximum && award.Experience != 0) {
				t.Fatalf("unexpected evolution receipt: %+v", award)
			}
			if tc.xp == maximum {
				repeat, repeated, _, err := AwardMonsterCompanion(next, 0, 1, false, false, nil)
				if err != nil || repeated != (MonsterCompanionAward{}) || string(repeat) != string(next) {
					t.Fatalf("final pet changed again: %+v %v", repeated, err)
				}
			}
		})
	}
}

func TestMaxLevelMatureCapsuleDoesNotChangeForm(t *testing.T) {
	bag := Bag{Worn: []BagEquipment{{Slot: 26, Template: 65143}}, MonsterCompanions: map[uint32]MonsterCompanionProgress{
		1: {Experience: companionThresholds[len(companionThresholds)-1]},
	}}
	award, err := applyCompanionCapsule(&bag)
	if err == nil || award != (MonsterCompanionAward{}) || bag.Worn[0].Template != 65143 {
		t.Fatalf("full-level capsule mutated a mature pet: %+v %v", award, err)
	}
}
