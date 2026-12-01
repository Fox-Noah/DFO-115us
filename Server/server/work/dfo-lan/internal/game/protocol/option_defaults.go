package protocol

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// Published defaults contain only anonymous system-setting positions and values.
// They are fallback values; the owning account/character's saved options win.
// No database row, owner ID, timestamp, hotkey, skill lock or skin is embedded.
//
//go:embed templates/client-option-defaults.json
var publishedOptionDefaultsJSON []byte

type optionDefaults struct {
	Schema    int               `json:"schema"`
	Account   map[uint16]uint16 `json:"account"`
	Character map[uint16]uint16 `json:"character"`
}

var publishedOptionDefaults = func() optionDefaults {
	var defaults optionDefaults
	if err := json.Unmarshal(publishedOptionDefaultsJSON, &defaults); err != nil {
		panic(fmt.Sprintf("invalid published option defaults: %v", err))
	}
	if defaults.Schema != 1 {
		panic("unsupported published option defaults schema")
	}
	for index, value := range defaults.Account {
		if index >= 286 || value == 65535 {
			panic("invalid published account option default")
		}
	}
	for index, value := range defaults.Character {
		if index >= UnifiedCharacSettingsSlots || value == 65535 {
			panic("invalid published character option default")
		}
	}
	return defaults
}()

func withOptionDefaults(defaults, saved map[uint16]uint16) map[uint16]uint16 {
	merged := make(map[uint16]uint16, len(defaults)+len(saved))
	for index, value := range defaults {
		merged[index] = value
	}
	for index, value := range saved {
		merged[index] = value
	}
	return merged
}
