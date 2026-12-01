package main

import (
	"dfolan/internal/gamedata"
	"dfolan/internal/inventory"
)

// newEquipmentNativeRefresh reopens the normal native source explicitly, then
// refreshes the domain on the catalog all current services already share.
// Existing non-equipment domains keep their own pinned archive views.
func newEquipmentNativeRefresh(options gamedata.Options, equipment *inventory.EquipmentCatalog, policy inventory.LocalDropPolicy) func() (inventory.EquipmentRefreshResult, error) {
	return func() (inventory.EquipmentRefreshResult, error) {
		source, err := gamedata.OpenScripts(options.ScriptDir, options.DerivedCacheDir)
		if err != nil {
			return inventory.EquipmentRefreshResult{}, err
		}
		defer source.Close()
		index, err := source.ItemIndex("")
		if err != nil {
			return inventory.EquipmentRefreshResult{}, err
		}
		fresh, err := source.Equipment(index)
		if err != nil {
			return inventory.EquipmentRefreshResult{}, err
		}
		result, err := inventory.RefreshNativeEquipment(equipment, fresh, policy)
		if err != nil {
			_ = fresh.Close()
		}
		return result, err
	}
}
