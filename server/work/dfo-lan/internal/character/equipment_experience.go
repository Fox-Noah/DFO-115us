package character

import (
	"dfolan/internal/inventory"
	"fmt"
	"math"
)

// The event's locked character state owns the worn list. Bagged equipment,
// registered buff swaps and client-supplied equipment never award experience.
func (s *ProgressionService) equipmentMonsterExperience(current Character, gain uint64) (uint64, uint64, error) {
	if s.CompletionAwarder == nil || s.CompletionAwarder.Equipment == nil {
		return gain, 0, nil
	}
	bag, err := inventory.ReadBag(current.State)
	if err != nil {
		return 0, 0, err
	}
	var percent uint64
	for _, item := range bag.Worn {
		bonus, err := s.CompletionAwarder.Equipment.ExperienceAdvantagePercent(item.Template)
		if err != nil {
			return 0, 0, err
		}
		if percent > math.MaxUint64-bonus {
			return 0, 0, fmt.Errorf("worn equipment experience percentage overflow")
		}
		percent += bonus
	}
	if percent == 0 || gain == 0 {
		return gain, percent, nil
	}
	if gain > math.MaxUint64/percent {
		return 0, 0, fmt.Errorf("equipment monster experience multiplication overflow")
	}
	bonus := gain * percent / 100
	if gain > math.MaxUint64-bonus {
		return 0, 0, fmt.Errorf("equipment monster experience addition overflow")
	}
	return gain + bonus, percent, nil
}
