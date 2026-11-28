package quest

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
)

type creatureRequirement struct {
	Kind, Level int32
}

// Missing tags impose no creature condition. Source values constrain a
// creature instance, rather than the player's level or an item ID.
func creatureRequirements(d catalog.QuestDefinition) (creatureRequirement, error) {
	r := creatureRequirement{Kind: -1, Level: -1}
	for _, field := range []struct {
		name  string
		value *int32
	}{{"[creature kind]", &r.Kind}, {"[creature level]", &r.Level}} {
		n := 0
		for _, c := range d.Script.Cells {
			if c.Type == 3 && c.Text == field.name {
				n++
			}
		}
		if n == 0 {
			continue
		}
		v := cells(d.Script.Cells, field.name)
		if n != 1 || len(v) != 1 || v[0].Type != 0 || v[0].Value < -1 {
			return r, fmt.Errorf("unsupported quest %s condition", field.name)
		}
		*field.value = v[0].Value
	}
	return r, nil
}

func creatureSpecies(fields map[string][]pvf.Token) (int32, error) {
	v := fields["[creature species]"]
	if len(v) != 1 || v[0].Type != 0 || v[0].Value < 0 {
		return 0, fmt.Errorf("quest creature species source unavailable")
	}
	return v[0].Value, nil
}

func (s *Service) creatureEligibility(d catalog.QuestDefinition, state json.RawMessage) error {
	r, err := creatureRequirements(d)
	if err != nil || r.Kind == -1 && r.Level == -1 {
		return err
	}
	// The inventory owns instance keys and the same experience-to-level
	// conversion used by its NOTI102/105 growth snapshots.
	template, level, found, err := inventory.EquippedCreatureStatus(state)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("quest requires an equipped creature")
	}
	if r.Kind != -1 {
		if s.Inventory == nil || s.Inventory.Equipment == nil {
			return fmt.Errorf("quest creature source unavailable")
		}
		definition, err := s.Inventory.Equipment.Definition(template)
		if err != nil {
			return err
		}
		species, err := creatureSpecies(definition.Fields)
		if err != nil {
			return err
		}
		if species != r.Kind {
			return fmt.Errorf("quest creature kind requirement not met")
		}
	}
	if r.Level != -1 && int32(level) < r.Level {
		return fmt.Errorf("quest creature level requirement not met")
	}
	return nil
}
