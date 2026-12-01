package inventory

import (
	"dfolan/internal/game/protocol"

	"fmt"
)

// NormalizeCloneAvatars plans a lossless upgrade of the old double-Worn
// representation. It mutates only copies and returns an error before any save
// if capacity/definitions are insufficient. Callers commit it atomically.
func (s *WearService) NormalizeCloneAvatars(b Bag) (Bag, bool, error) {
	if s == nil || s.Catalog == nil {
		return b, false, fmt.Errorf("Clone catalog unavailable")
	}
	before := b
	b.Worn = append([]BagEquipment(nil), b.Worn...)
	rows := append([]BagEquipment(nil), b.Special[1]...)
	changed := false
	removed := map[int]bool{}
	occupied := map[uint16]bool{}
	for _, row := range rows {
		occupied[row.Slot] = true
	}
	for i, clone := range b.Worn {
		if clone.Slot > 11 || clone.Group != 0 {
			continue
		}
		definition, err := s.Catalog.Definition(clone.Template)
		if err != nil {
			return before, false, err
		}
		if !definition.IsCloneAvatar() {
			continue
		}
		for j, look := range b.Worn {
			if j == i || look.Slot != clone.Slot || look.Group != 1 {
				continue
			}
			if clone.CloneSource != nil {
				return before, false, fmt.Errorf("Clone has both native source and legacy worn look")
			}
			if err := s.cloneSourceFits(clone, look); err != nil {
				return before, false, err
			}
			var free uint16
			limit := protocol.AvatarInventorySlots(b.AvatarExpansion)
			for free < limit && occupied[free] {
				free++
			}
			if free == limit {
				return before, false, fmt.Errorf("Clone migration requires a free avatar inventory slot")
			}
			occupied[free] = true
			look.Slot, look.Group = free, 0
			look.CloneSource = nil
			rows = append(rows, look)
			b.Worn[i].CloneSource = &CloneAvatarSource{Slot: free, Template: look.Template}
			removed[j], changed = true, true
		}
	}
	if len(removed) > 0 {
		kept := make([]BagEquipment, 0, len(b.Worn)-len(removed))
		for i, row := range b.Worn {
			if !removed[i] {
				kept = append(kept, row)
			}
		}
		b.Worn = kept
		b.Special = copySpecialEquipment(b.Special)
		b.Special[1] = rows
	}
	for i, clone := range b.Worn {
		if clone.CloneSource == nil {
			continue
		}
		found := false
		for _, look := range rows {
			if look.Slot == clone.CloneSource.Slot && look.Template == clone.CloneSource.Template {
				if err := s.cloneSourceFits(clone, look); err != nil {
					return before, false, err
				}
				found = true
				break
			}
		}
		if !found {
			b.Worn[i].CloneSource = nil
			changed = true
		}
	}
	return b, changed, nil
}
