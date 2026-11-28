package inventory

import (
	"fmt"
	"strings"
)

const CreatureRenameCard uint32 = 25

func EquippedCreatureDisplayName(b Bag) string {
	for _, item := range b.Worn {
		if item.Slot == 26 && item.Template != 0 {
			return CreatureDisplayName(item)
		}
	}
	return ""
}

func (b *Bag) RenameEquippedCreature(cardSlot uint16, name string) error {
	if strings.TrimSpace(name) != name || name == "" {
		return fmt.Errorf("invalid creature name")
	}
	for i, item := range b.Worn {
		if item.Slot != 26 || item.Template == 0 || IsCreatureEgg(item.Template) {
			continue
		}
		for j, card := range b.PetItems {
			if card.Slot != cardSlot || card.Template != CreatureRenameCard || card.Amount == 0 {
				continue
			}
			if name == "没有名字" {
				name = ""
			}
			b.Worn[i].CreatureNickname = name
			b.PetItems[j].Amount--
			if b.PetItems[j].Amount == 0 {
				b.PetItems = append(b.PetItems[:j], b.PetItems[j+1:]...)
			}
			return nil
		}
		return fmt.Errorf("missing owned creature rename card")
	}
	return fmt.Errorf("no equipped creature to rename")
}
