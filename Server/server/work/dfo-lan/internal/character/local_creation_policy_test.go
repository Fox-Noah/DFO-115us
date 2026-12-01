package character

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"testing"
)

func TestFormalLocalCreationPolicyProjectsThreeCurrentPieces(t *testing.T) {
	s := &Service{Catalog: catalog.Characters{Source: pvf.ArchiveSnapshot{Checksum: creationSum}}, Equipment: creationCatalog(t, sixSlotRows()...), WearRules: creationWearRules()}
	if err := s.LoadLocalCreationPolicy("../../configs/normal-creation-policy.json"); err != nil {
		t.Fatal(err)
	}
	worn := s.creationWorn(creationProfession(sixSlotCreateEquipment()), 1, 1)
	if len(worn) != 3 {
		t.Fatal("formal local starter scope changed", worn)
	}
	for _, row := range worn {
		if row.Slot != 12 && row.Slot != 14 && row.Slot != 16 {
			t.Fatal("starter policy included another slot", row)
		}
		if row.Template == 0 || row.Durability == 0 {
			t.Fatal("starter did not use current equipment definition", row)
		}
	}
}
