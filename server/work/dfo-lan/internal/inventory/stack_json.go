package inventory

import (
	"encoding/json"
	"strings"
)

type stackJSON BagItem
type vaultJSON VaultItem

var stackJSONNames = []string{"slot", "Template", "Amount", "expire_time"}
var vaultJSONNames = []string{"slot", "template", "amount", "expire_time", "durability", "is_equip", "equipment"}

func knownStackJSONName(key string, names []string) bool {
	for _, name := range names {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}

// Preserve fields outside this server's item view during ordinary read/write.
func extraItemJSON(raw []byte, names []string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	for key := range fields {
		if knownStackJSONName(key, names) {
			delete(fields, key)
		}
	}
	return fields, nil
}

func mergeItemJSON(known any, extra map[string]json.RawMessage, names []string) ([]byte, error) {
	raw, err := json.Marshal(known)
	if err != nil || len(extra) == 0 {
		return raw, err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	for key, value := range extra {
		if !knownStackJSONName(key, names) {
			fields[key] = value
		}
	}
	return json.Marshal(fields)
}

func (row *BagItem) UnmarshalJSON(raw []byte) error {
	var known stackJSON
	if err := json.Unmarshal(raw, &known); err != nil {
		return err
	}
	extra, err := extraItemJSON(raw, stackJSONNames)
	if err != nil {
		return err
	}
	*row = BagItem(known)
	row.ExtraFields = extra
	return nil
}

func (row BagItem) MarshalJSON() ([]byte, error) {
	return mergeItemJSON(stackJSON(row), row.ExtraFields, stackJSONNames)
}

func (row *VaultItem) UnmarshalJSON(raw []byte) error {
	var known vaultJSON
	if err := json.Unmarshal(raw, &known); err != nil {
		return err
	}
	extra, err := extraItemJSON(raw, vaultJSONNames)
	if err != nil {
		return err
	}
	*row = VaultItem(known)
	row.ExtraFields = extra
	return nil
}

func (row VaultItem) MarshalJSON() ([]byte, error) {
	return mergeItemJSON(vaultJSON(row), row.ExtraFields, vaultJSONNames)
}
