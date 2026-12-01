package inventory

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
)

var offlineCustomCatalog *CustomOptionCatalog
var offlineCustomEquipment *EquipmentCatalog

func InitOfflineCustomOptions(gear *EquipmentCatalog) error {
	if gear == nil || gear.Full == nil || gear.Full.archive == nil {
		return fmt.Errorf("native equipment source unavailable")
	}
	options, err := ImportCustomOptions(gear.Full.archive)
	if err != nil {
		return err
	}
	SetCustomGrowthSource(options)
	offlineCustomCatalog, offlineCustomEquipment = options, gear
	SetCustomEquipmentSource(prepareOfflineCustomEquipment)
	return nil
}

func prepareOfflineCustomEquipment(item BagEquipment, owner CustomOptionOwner) (BagEquipment, error) {
	options, gear := offlineCustomCatalog, offlineCustomEquipment
	if options == nil || options.Growth == nil || gear == nil {
		return item, fmt.Errorf("offline custom option source unavailable")
	}
	if err := item.ValidateRecord(); err != nil {
		return item, err
	}
	definition, err := gear.definitionResolved(item.Template, 0)
	if err != nil || len(definition.Fields["[create random option]"]) == 0 {
		return item, nil
	}
	count := len(definition.Fields["[create random option]"]) / 3
	if count > 6 {
		return item, fmt.Errorf("equipment %d has unsupported custom slots", item.Template)
	}
	row := EquipmentRow(item)
	item.Record = append([]byte(nil), row[:]...)
	item.CustomOptionExperience = append([]uint16(nil), item.CustomOptionExperience...)
	oldFamilies := make([]string, count)
	seen := map[string]bool{}
	fill := false
	for slot := 0; slot < count; slot++ {
		id := binary.LittleEndian.Uint16(item.Record[CustomOptionOffset+slot*2:])
		if replacement := repairedCustomGrowthIDs[id]; replacement != 0 &&
			(item.CustomOptionsTemplate == item.Template || slot < len(item.CustomOptionExperience)) {
			id = replacement
			binary.LittleEndian.PutUint16(item.Record[CustomOptionOffset+slot*2:], id)
		}
		if id == 65535 {
			// Only an identity really stored in the instance is the old G-2.
			// A zero instance which merely displayed the native -1 fallback is new.
			ids := options.Growth.ByFamily["flow_atgunner_80"]
			if len(ids) != 25 {
				return item, fmt.Errorf("G-2 growth family unavailable")
			}
			id = ids[24]
			binary.LittleEndian.PutUint16(item.Record[CustomOptionOffset+slot*2:], id)
			for len(item.CustomOptionExperience) <= slot {
				item.CustomOptionExperience = append(item.CustomOptionExperience, 0)
			}
			item.CustomOptionExperience[slot] = max(item.CustomOptionExperience[slot], options.Growth.Thresholds[24])
		}
		if replacement := options.Growth.LegacyAliases[id]; replacement != 0 {
			id = replacement
		}
		family := options.Policies[id].Family
		oldFamilies[slot] = family
		fill = fill || id == 0 || family != "" && seen[family]
		if family != "" {
			seen[family] = true
		}
	}
	if fill || item.CustomOptionsVersion != customOptionsVersion {
		// Bypass only the complete-instance fast path, retaining existing
		// valid families regardless of today's draw pool or current class.
		item.CustomOptionsVersion = 1
		item.CustomOptionsTemplate = item.Template
	}
	next, err := gear.withCustomOptions(options, item, true, owner)
	if err != nil {
		return item, err
	}
	if fill {
		row = EquipmentRow(next)
		for slot, oldFamily := range oldFamilies {
			id := binary.LittleEndian.Uint16(row[CustomOptionOffset+slot*2:])
			if oldFamily == "" || options.Policies[id].Family != oldFamily {
				if slot < len(next.CustomOptionExperience) {
					next.CustomOptionExperience[slot] = 0
				}
				if ids := options.Growth.ByFamily[options.Policies[id].Family]; len(ids) > 0 {
					binary.LittleEndian.PutUint16(row[CustomOptionOffset+slot*2:], ids[0])
				}
			}
		}
		next.Record = append([]byte(nil), row[:]...)
		next, err = options.Growth.prepare(next, options.Policies)
	}
	return next, err
}

func PrepareOfflineCustomState(raw json.RawMessage) (json.RawMessage, bool, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, false, err
	}
	if len(root["inventory"]) == 0 {
		return raw, false, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(root["inventory"], &fields); err != nil {
		return nil, false, err
	}
	owner := CustomOwnerFromState(raw)
	changed := false
	for _, key := range []string{"equipment", "worn"} {
		if len(fields[key]) == 0 {
			continue
		}
		next, count, err := prepareOfflineCustomRows(fields[key], owner)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", key, err)
		}
		if count > 0 {
			fields[key], changed = next, true
		}
	}
	if len(fields["special_equipment"]) > 0 {
		var spaces map[string]json.RawMessage
		if err := json.Unmarshal(fields["special_equipment"], &spaces); err != nil {
			return nil, false, err
		}
		modified := false
		for space, rows := range spaces {
			next, count, err := prepareOfflineCustomRows(rows, owner)
			if err != nil {
				return nil, false, fmt.Errorf("space %s: %w", space, err)
			}
			if count > 0 {
				spaces[space], modified, changed = next, true, true
			}
		}
		if modified {
			fields["special_equipment"], _ = json.Marshal(spaces)
		}
	}
	if !changed {
		return raw, false, nil
	}
	root["inventory"], _ = json.Marshal(fields)
	next, err := json.Marshal(root)
	return next, true, err
}

func prepareOfflineCustomRows(raw json.RawMessage, owner CustomOptionOwner) (json.RawMessage, int, error) {
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, 0, err
	}
	count := 0
	for i, value := range rows {
		var old BagEquipment
		if err := json.Unmarshal(value, &old); err != nil {
			return nil, 0, err
		}
		next, err := prepareOfflineCustomEquipment(old, owner)
		if err != nil {
			return nil, 0, err
		}
		if !reflect.DeepEqual(old, next) {
			rows[i], err = json.Marshal(next)
			if err != nil {
				return nil, 0, err
			}
			count++
		}
	}
	if count == 0 {
		return raw, 0, nil
	}
	next, err := json.Marshal(rows)
	return next, count, err
}

func PrepareOfflineVault(raw json.RawMessage, owners ...CustomOptionOwner) (json.RawMessage, int, error) {
	var owner CustomOptionOwner
	if len(owners) > 0 {
		owner = owners[0]
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, 0, err
	}
	count := 0
	for i, rawRow := range rows {
		var row VaultItem
		if err := json.Unmarshal(rawRow, &row); err != nil {
			return nil, 0, err
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(rawRow, &fields); err != nil {
			return nil, 0, err
		}
		if row.IsEquip {
			old := BagEquipment{Slot: row.Slot, Template: row.Template, Durability: row.Durability}
			if row.Equipment != nil {
				old = *row.Equipment
			}
			next, err := prepareOfflineCustomEquipment(old, owner)
			if err != nil {
				return nil, 0, err
			}
			if reflect.DeepEqual(old, next) {
				continue
			}
			fields["equipment"], err = json.Marshal(next)
			if err != nil {
				return nil, 0, err
			}
		} else {
			canonical := CanonicalMaterialTemplate(row.Template)
			if canonical == row.Template {
				continue
			}
			// VaultItem's template field is exported without a JSON rename.
			for key := range fields {
				if repairTemplateKey(key) {
					fields[key], _ = json.Marshal(canonical)
				}
			}
		}
		var err error
		rows[i], err = json.Marshal(fields)
		if err != nil {
			return nil, 0, err
		}
		count++
	}
	if count == 0 {
		return raw, 0, nil
	}
	next, err := json.Marshal(rows)
	return next, count, err
}

func PrepareOfflineCustomMail(raw json.RawMessage, owner CustomOptionOwner) (json.RawMessage, int, error) {
	var assets []json.RawMessage
	if err := json.Unmarshal(raw, &assets); err != nil {
		return nil, 0, err
	}
	count := 0
	for i, value := range assets {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(value, &fields); err != nil {
			return nil, 0, err
		}
		var claimed bool
		if err := json.Unmarshal(fields["claimed"], &claimed); len(fields["claimed"]) > 0 && err != nil {
			return nil, 0, err
		}
		if claimed || len(fields["item"]) == 0 {
			continue
		}
		var item map[string]json.RawMessage
		if err := json.Unmarshal(fields["item"], &item); err != nil {
			return nil, 0, err
		}
		if len(item["equipment"]) == 0 || string(item["equipment"]) == "null" {
			continue
		}
		var old BagEquipment
		if err := json.Unmarshal(item["equipment"], &old); err != nil {
			return nil, 0, err
		}
		next, err := prepareOfflineCustomEquipment(old, owner)
		if err != nil {
			return nil, 0, err
		}
		if reflect.DeepEqual(old, next) {
			continue
		}
		item["equipment"], _ = json.Marshal(next)
		fields["item"], _ = json.Marshal(item)
		assets[i], _ = json.Marshal(fields)
		count++
	}
	if count == 0 {
		return raw, 0, nil
	}
	next, err := json.Marshal(assets)
	return next, count, err
}

func repairTemplateKey(key string) bool { return key == "Template" || key == "template" }
