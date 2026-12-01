package adventurecollection

import (
	"fmt"
)

const Model = "adventure-equipment-collection-v1"

// Catalog is a projection of the equip-item section in adventurecollection.cos.
// Card collections and collection rewards have separate consumers.
type Catalog struct {
	Model          string            `json:"model"`
	SourcePath     string            `json:"source_path"`
	OpenQuest      uint16            `json:"open_quest"`
	OpenQuestState uint32            `json:"open_quest_state"`
	DeleteMaterial bool              `json:"delete_material"`
	Items          []uint32          `json:"items"`
	ForcedConvert  map[uint32]uint32 `json:"forced_convert"`
	allowed        map[uint32]bool
}

func (c *Catalog) Validate() error {
	if c == nil || c.Model != Model || c.SourcePath == "" || c.OpenQuestState > 2 || c.OpenQuestState < 2 && c.OpenQuest == 0 || len(c.Items) == 0 {
		return fmt.Errorf("invalid adventure equipment collection catalog")
	}
	c.allowed = map[uint32]bool{}
	for _, id := range c.Items {
		if id == 0 || c.allowed[id] {
			return fmt.Errorf("invalid collection item %d", id)
		}
		c.allowed[id] = true
	}
	for from, to := range c.ForcedConvert {
		if from == 0 || !c.allowed[to] {
			return fmt.Errorf("invalid collection conversion %d -> %d", from, to)
		}
	}
	return nil
}

func (c *Catalog) RegisteredID(template uint32) (uint32, bool) {
	if c == nil {
		return 0, false
	}
	if to, ok := c.ForcedConvert[template]; ok {
		template = to
	}
	return template, c.allowed[template]
}
