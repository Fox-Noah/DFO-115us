package inventory

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sync"
)

type EquipmentRefreshResult struct {
	Generation     string `json:"generation"`
	Registered     int    `json:"registered"`
	Changed        int    `json:"changed"`
	Removed        int    `json:"removed"`
	Reused         int    `json:"reused"`
	Parsed         int    `json:"parsed"`
	StringsChanged bool   `json:"strings_changed"`
	OrdinaryPool   int    `json:"ordinary_pool"`
}

type equipmentConsumed struct{ Definition, Strings string }

func equipmentStringsIdentity(d EquipmentDefinition) string {
	strings := map[string][]string{}
	for tag, cells := range d.Fields {
		for _, cell := range cells {
			strings[tag] = append(strings[tag], cell.Text)
		}
	}
	raw, _ := json.Marshal(strings)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// Identity includes decoded string cells and the native body SHA. Equal raw
// bytes alone cannot identify a definition when its string pools changed.
func equipmentDefinitionIdentity(d EquipmentDefinition) string {
	raw, _ := json.Marshal(struct {
		Definition  EquipmentDefinition
		FameFields  any
		FameLevels  any
		LinearGrade any
	}{d, d.fameFields, d.fameLevels, d.linearGrade})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// RefreshNativeEquipment validates a new independent native view, then moves
// it into the existing Full object. Every service keeps its catalog pointer.
// No player record or save epoch is read or written by this operation.
// The fresh view is consumed on success; the caller closes it on failure.
func RefreshNativeEquipment(c *EquipmentCatalog, fresh *FullEquipmentCatalog, policy LocalDropPolicy) (EquipmentRefreshResult, error) {
	var out EquipmentRefreshResult
	if c == nil || c.Full == nil || fresh == nil || c.Full == fresh {
		return out, fmt.Errorf("native equipment refresh unavailable")
	}
	if c.mu == nil {
		c.mu = &sync.RWMutex{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	old := c.Full
	old.mu.Lock()
	defer old.mu.Unlock()
	if old.closed || fresh.closed {
		return out, fmt.Errorf("native equipment source closed")
	}
	// Archive content identity is a change detector, never eligibility. A
	// byte-identical native generation needs no equipment decoding or swap.
	if old.Source.Checksum != "" && old.Source.Checksum == fresh.Source.Checksum {
		out = EquipmentRefreshResult{Generation: old.Source.Checksum, Registered: fresh.RecordCount(), Reused: len(old.consumed), OrdinaryPool: len(c.OrdinaryPool)}
		_ = fresh.Close()
		return out, nil
	}
	// Fresh decoding is allowed to fail before publication. Parsed reports the
	// actual number of consumed definitions decoded, including unchanged ones.
	// The native reader exposes no independent per-script string-ref digest.
	for id, before := range old.consumed {
		if !fresh.HasDefinition(id) {
			out.Removed++
			continue
		}
		d, err := fresh.Definition(id)
		if err != nil {
			return EquipmentRefreshResult{}, fmt.Errorf("refresh equipment %d: %w", id, err)
		}
		if equipmentDefinitionIdentity(d) == before.Definition {
			out.Reused++
			if cached, ok := old.cache.Get(id); ok {
				fresh.cacheDefinition(id, cached)
			}
		} else {
			out.Changed++
		}
		out.StringsChanged = out.StringsChanged || equipmentStringsIdentity(d) != before.Strings
	}
	next := &EquipmentCatalog{Full: fresh}
	pool, err := localDropPool(next, policy)
	if err != nil {
		return EquipmentRefreshResult{}, err
	}
	out.Generation = fresh.Source.Checksum
	out.Registered = fresh.RecordCount()
	out.Parsed = fresh.definitionParses
	out.OrdinaryPool = len(pool)
	previousArchive, previousFile := old.archive, old.file
	old.Source, old.IndexSHA256 = fresh.Source, fresh.IndexSHA256
	old.archive, old.file = fresh.archive, fresh.file
	old.bindings, old.Records, old.Errors = fresh.bindings, fresh.Records, fresh.Errors
	old.cache.Clear()
	old.consumed = fresh.consumed
	for id := range fresh.consumed {
		if d, ok := fresh.cache.Get(id); ok {
			old.cacheDefinition(id, d)
		}
	}
	// Transfer the pinned source without closing its shared backing.
	fresh.archive, fresh.file = nil, nil
	fresh.closed = true
	c.Source = old.Source
	c.OrdinaryPool, c.pool = pool, pool
	if previousArchive != nil {
		_ = previousArchive.Close()
	}
	if previousFile != nil {
		_ = previousFile.Close()
	}
	return out, nil
}
