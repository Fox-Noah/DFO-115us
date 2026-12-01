package inventory

import "fmt"

// EquipmentRewardProjection is the current award consumer's equipment view
// after source inheritance, wear level/correction and LLA grade evaluation.
// It contains no reward policy or tier probabilities.
type EquipmentRewardProjection struct {
	Grade         float64
	Rarity        int32
	EquipmentType string
	AttachType    string
	HasDurability bool
}

// RewardPoolProjection reads one native generation under the catalog lock.
// A missing source entry or ineligible equipment is absent from a reward pool;
// a source read failure remains an error for the caller to report.
func (c *EquipmentCatalog) RewardPoolProjection(id uint32, level byte) (EquipmentRewardProjection, bool, error) {
	var out EquipmentRewardProjection
	if c == nil {
		return out, false, fmt.Errorf("current equipment catalog unavailable")
	}
	if c.mu != nil {
		c.mu.RLock()
		defer c.mu.RUnlock()
	}
	d, err := c.definitionResolvedLocked(id, 0)
	if err != nil {
		if c.Full != nil && !c.Full.HasDefinition(id) {
			return out, false, nil
		}
		return out, false, err
	}
	rarity, kind, attach := d.Fields["[rarity]"], d.Fields["[equipment type]"], d.Fields["[attach type]"]
	grade := d.Fields["[grade]"]
	if len(rarity) != 1 || rarity[0].Type != 0 || len(kind) == 0 || kind[0].Type != 6 || len(attach) != 1 || attach[0].Type != 6 || len(grade) != 1 || grade[0].Type != 0 || grade[0].Value <= 0 {
		return out, false, nil
	}
	if ValidateEquipmentMinimumLevel(d, int(level)) != nil {
		return out, false, nil
	}
	if _, err := rewardDefinition(d); err != nil {
		return out, false, nil
	}
	out = EquipmentRewardProjection{
		Grade: float64(grade[0].Value), Rarity: rarity[0].Value,
		EquipmentType: kind[0].Text, AttachType: attach[0].Text,
		HasDurability: len(d.Fields["[durability]"]) != 0,
	}
	if linear, exists := d.LinearGrade(); exists {
		var valid bool
		out.Grade, valid = linear.AtLevel(int32(level))
		if !valid {
			return out, false, nil
		}
	}
	return out, true, nil
}

// ResolvedDefinition reuses the equipment award consumer's import-chain view.
// It leaves the underlying immutable native definitions unchanged.
func (c *EquipmentCatalog) ResolvedDefinition(id uint32) (EquipmentDefinition, error) {
	return c.definitionResolved(id, 0)
}

// LinearGrade exposes a copy of the already-parsed source interval. Callers
// cannot mutate the native catalog's shared metadata.
func (d EquipmentDefinition) LinearGrade() (EquipmentLinearGrade, bool) {
	if d.linearGrade == nil {
		return EquipmentLinearGrade{}, false
	}
	return *d.linearGrade, true
}
