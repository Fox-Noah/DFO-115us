package loot

import "dfolan/internal/inventory"

func ordinaryEquipmentCandidates(pool []inventory.EquipmentDrop, rarity int32, level byte, grade, linearGrade []float64, rules Rules) []inventory.EquipmentDrop {
	if !rules.LocalOrdinaryLinearGrade {
		return equipmentCandidates(pool, rarity, level, grade)
	}
	var out []inventory.EquipmentDrop
	for _, d := range pool {
		if d.Rarity != rarity {
			continue
		}
		effectiveGrade, targetLevel := float64(d.Grade), int32(level)
		window := grade
		if d.LocalLinearGrade != nil {
			if rules.LocalOrdinaryLevelCap == 0 || len(linearGrade) != 3 {
				continue
			}
			if targetLevel > int32(rules.LocalOrdinaryLevelCap) {
				targetLevel = int32(rules.LocalOrdinaryLevelCap)
			}
			var ok bool
			effectiveGrade, ok = d.LocalLinearGrade.AtLevel(targetLevel)
			if !ok {
				continue
			}
			window = linearGrade
		}
		if effectiveGrade >= float64(targetLevel)-window[1] && effectiveGrade < float64(targetLevel)+window[2] {
			out = append(out, d)
		}
	}
	return out
}

func ordinaryEquipmentCandidatesNearest(pool []inventory.EquipmentDrop, rarity int32, level byte, grade, linearGrade []float64, rules Rules) []inventory.EquipmentDrop {
	for r := rarity + 1; r <= 8; r++ {
		if found := ordinaryEquipmentCandidates(pool, r, level, grade, linearGrade, rules); len(found) > 0 {
			return found
		}
	}
	for r := rarity - 1; r >= 0; r-- {
		if found := ordinaryEquipmentCandidates(pool, r, level, grade, linearGrade, rules); len(found) > 0 {
			return found
		}
	}
	return nil
}
