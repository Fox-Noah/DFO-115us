package inventory

import "dfolan/internal/catalog/pvf"

// EquipmentLinearGrade is the current source's linear growth interval. Only
// the local ordinary drop policy projects it into an EquipmentDrop.
type EquipmentLinearGrade struct {
	MinLevel, MaxLevel int32
	MinGrade, MaxGrade int32
}

func (g EquipmentLinearGrade) AtLevel(level int32) (float64, bool) {
	if g.MinLevel <= 0 || g.MaxLevel <= g.MinLevel || level < g.MinLevel || level > g.MaxLevel || g.MinGrade <= 0 || g.MaxGrade <= 0 {
		return 0, false
	}
	return float64(g.MinGrade) + float64(g.MaxGrade-g.MinGrade)*float64(level-g.MinLevel)/float64(g.MaxLevel-g.MinLevel), true
}

func equipmentLinearGrade(cells []pvf.Token) *EquipmentLinearGrade {
	var result *EquipmentLinearGrade
	for i := 0; i < len(cells); i++ {
		if cells[i].Type != 3 || cells[i].Text != "[level linear ability]" {
			continue
		}
		start := i
		for i++; i < len(cells) && !(cells[i].Type == 3 && cells[i].Text == "[/level linear ability]"); i++ {
		}
		if i >= len(cells) || start+2 >= i || cells[start+1].Type != 0 || cells[start+2].Type != 0 {
			return nil
		}
		for j := start + 3; j < i; j++ {
			if cells[j].Type != 3 || cells[j].Text != "[grade]" {
				continue
			}
			if result != nil || j+2 >= i || cells[j+1].Type != 0 || cells[j+2].Type != 0 || j+3 < i && cells[j+3].Type != 3 {
				return nil
			}
			g := EquipmentLinearGrade{cells[start+1].Value, cells[start+2].Value, cells[j+1].Value, cells[j+2].Value}
			if _, ok := g.AtLevel(g.MinLevel); !ok {
				return nil
			}
			result = &g
		}
	}
	return result
}
