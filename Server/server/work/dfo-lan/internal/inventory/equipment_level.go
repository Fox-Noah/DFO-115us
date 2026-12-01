package inventory

import "fmt"

// ValidateEquipmentMinimumLevel uses the opened current definition. The same
// level requirement is used by moves, primer transforms and oath persistence.
func ValidateEquipmentMinimumLevel(d EquipmentDefinition, level int) error {
	values := d.Fields["[minimum level]"]
	if len(values) != 1 || values[0].Type != 0 || values[0].Value < 0 || level < 1 || level > 255 {
		return fmt.Errorf("equipment minimum level unavailable")
	}
	required := int64(values[0].Value)
	if correction := d.Fields[correctionEquippedLevelKey]; len(correction) > 0 {
		if len(correction) != 1 || correction[0].Type != 0 {
			return fmt.Errorf("equipment level correction unavailable")
		}
		required += int64(correction[0].Value)
	}
	if int64(level) < max(0, required) {
		return fmt.Errorf("equipment requires level %d", max(0, required))
	}
	return nil
}

// OathEquipmentEligibility is suitable for the database's lock-held validator.
// It checks a current source definition rather than treating slot 47 as proof.
func OathEquipmentEligibility(c EquipmentDefinitioner) func(uint32, int) error {
	return func(id uint32, level int) error {
		if c == nil {
			return fmt.Errorf("current oath equipment unavailable")
		}
		d, err := c.Definition(id)
		if err != nil {
			return err
		}
		kind := d.Fields["[equipment type]"]
		if len(kind) == 0 || kind[0].Type != 6 || kind[0].Text != "[oath]" {
			return fmt.Errorf("equipped item is not an oath core")
		}
		return ValidateEquipmentMinimumLevel(d, level)
	}
}
