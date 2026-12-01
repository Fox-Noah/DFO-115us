package inventory

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
	"strings"
)

const equipmentExperienceKey = "[exp advantage]"

// Only the root scalar is a permanent worn bonus. A field inside an if/then
// or ability block must not become unconditional through the flat projection.
func equipmentRootExperience(cells []pvf.Token) []pvf.Token {
	closable := map[string]bool{}
	for _, cell := range cells {
		if cell.Type == 3 && strings.HasPrefix(cell.Text, "[/") {
			closable["["+cell.Text[2:]] = true
		}
	}
	var stack []string
	var result []pvf.Token
	key := ""
	for _, cell := range cells {
		if cell.Type != 3 {
			if key == equipmentExperienceKey && len(stack) == 0 {
				result = append(result, cell)
			}
			continue
		}
		key = cell.Text
		if strings.HasPrefix(key, "[/") {
			if len(stack) > 0 && stack[len(stack)-1] == "["+key[2:] {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if key == equipmentExperienceKey && len(stack) == 0 {
			result = nil
		}
		if closable[key] {
			stack = append(stack, key)
		}
	}
	return result
}

// ExperienceAdvantagePercent reads current equipment content, including an
// imported base when the shell does not declare its own permanent scalar.
func (c *EquipmentCatalog) ExperienceAdvantagePercent(id uint32) (uint64, error) {
	if c.mu != nil {
		c.mu.RLock()
		defer c.mu.RUnlock()
	}
	return c.experienceAdvantagePercent(id, 0)
}

func (c *EquipmentCatalog) experienceAdvantagePercent(id uint32, depth int) (uint64, error) {
	d, err := c.definition(id)
	if err != nil {
		return 0, err
	}
	if depth >= 8 {
		return 0, fmt.Errorf("equipment experience import chain too deep at %d", id)
	}
	if values := d.Fields[equipmentExperienceKey]; len(values) > 0 {
		if len(values) != 1 || values[0].Type != 0 || values[0].Value < 0 {
			return 0, fmt.Errorf("equipment %d has invalid permanent experience advantage", id)
		}
		return uint64(values[0].Value), nil
	}
	target := importTarget(d.Fields["[import script]"])
	if ability := d.Fields["[import ability script]"]; len(ability) != 0 {
		if len(ability) != 1 || ability[0].Type != 0 || ability[0].Value <= 0 {
			return 0, fmt.Errorf("equipment %d has invalid ability import", id)
		}
		target = uint32(ability[0].Value)
	}
	if target == 0 || target == id {
		return 0, nil
	}
	return c.experienceAdvantagePercent(target, depth+1)
}
