package gamedata

import (
	"dfolan/internal/inventory"
	"dfolan/internal/legion"
	"fmt"
)

func (c *Catalogs) ApocalypseFlipGearPool(gear *inventory.EquipmentCatalog, resolve legion.ApocalypseFlipEquipmentResolver, policy legion.ApocalypseFlipGearPolicy, localPolicy inventory.LocalDropPolicy, level byte) (legion.ApocalypseFlipGearPool, error) {
	if err := policy.Validate(); err != nil {
		return legion.ApocalypseFlipGearPool{}, err
	}
	build := func() (legion.ApocalypseFlipGearPool, error) {
		return legion.BuildApocalypseFlipGearPool(*c.Items, resolve, policy, level)
	}
	if gear.Full == nil || gear.Full != c.Equipment || c.derivedCacheDir == "" || c.derivedCacheDir == "-" || c.startupItemIndexIdentity == "" {
		return build()
	}
	input := struct {
		Index       string
		Level       byte
		Policy      legion.ApocalypseFlipGearPolicy
		LocalPolicy inventory.LocalDropPolicy
	}{c.startupItemIndexIdentity, level, policy, localPolicy}
	return cachedProjectionFor(&Source{cacheDir: c.derivedCacheDir}, c.SourceChecksum, "apocalypse-flip", input, build,
		func(pool legion.ApocalypseFlipGearPool) (legion.ApocalypseFlipGearPool, error) {
			if pool.Source.Checksum != c.SourceChecksum || pool.Level != int(level) || len(pool.Tiers) != len(policy.Tiers) {
				return pool, fmt.Errorf("Apocalypse flip cache source or policy mismatch")
			}
			for i, tier := range pool.Tiers {
				if tier.Rarity != policy.Tiers[i].Rarity || tier.Weight != policy.Tiers[i].Weight {
					return pool, fmt.Errorf("Apocalypse flip cache tier mismatch")
				}
			}
			return pool, nil
		})
}
