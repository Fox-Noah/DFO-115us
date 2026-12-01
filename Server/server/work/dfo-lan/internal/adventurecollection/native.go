package adventurecollection

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
	"regexp"
	"sort"
	"strconv"
)

const SourcePath = "contents/2023/adventurecollection/etc/adventurecollection.cos"

func collectionSection(text, name string) (string, bool) {
	re := regexp.MustCompile(`(?s)\[\s*` + regexp.QuoteMeta(name) + `\s*\](.*?)\[\s*/` + regexp.QuoteMeta(name) + `\s*\]`)
	m := re.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func collectionNumbers(text string) ([]uint32, error) {
	var result []uint32
	for _, value := range regexp.MustCompile(`-?\d+`).FindAllString(text, -1) {
		n, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid collection number %s", value)
		}
		result = append(result, uint32(n))
	}
	return result, nil
}

// ImportCatalog projects the live equipment collection registration rules.
// Reward claims and monster-card collections have separate consumers.
func ImportCatalog(a pvf.Reader) (*Catalog, error) {
	f, ok := a.FindFile(SourcePath)
	if !ok {
		return nil, fmt.Errorf("missing adventure collection source %s", SourcePath)
	}
	text, err := a.FileText(f.Index)
	if err != nil {
		return nil, err
	}
	return ParseCatalog(text)
}

func ParseCatalog(text string) (*Catalog, error) {
	equipment, ok := collectionSection(text, "equip item collection")
	if !ok {
		return nil, fmt.Errorf("missing [equip item collection]")
	}
	c := &Catalog{Model: Model, SourcePath: SourcePath, ForcedConvert: map[uint32]uint32{}}
	deleted := regexp.MustCompile(`\[delete material item\]\s*(\d+)`).FindStringSubmatch(text)
	opened := regexp.MustCompile(`\[open quest\]\s*(\d+)\s+(\d+)`).FindStringSubmatch(equipment)
	if deleted == nil || opened == nil {
		return nil, fmt.Errorf("collection registration policy missing")
	}
	deleteValues, err := collectionNumbers(deleted[1])
	if err != nil || len(deleteValues) != 1 || deleteValues[0] > 1 {
		return nil, fmt.Errorf("invalid [delete material item]")
	}
	openValues, err := collectionNumbers(opened[1] + " " + opened[2])
	if err != nil || len(openValues) != 2 || openValues[0] > 65534 {
		return nil, fmt.Errorf("invalid [open quest]")
	}
	c.DeleteMaterial, c.OpenQuest, c.OpenQuestState = deleteValues[0] == 1, uint16(openValues[0]), openValues[1]
	if body, exists := collectionSection(equipment, "forced convert table"); exists {
		values, err := collectionNumbers(body)
		if err != nil || len(values)%2 != 0 {
			return nil, fmt.Errorf("invalid [forced convert table]")
		}
		for i := 0; i < len(values); i += 2 {
			if _, duplicate := c.ForcedConvert[values[i]]; duplicate {
				return nil, fmt.Errorf("duplicate forced conversion %d", values[i])
			}
			c.ForcedConvert[values[i]] = values[i+1]
		}
	}
	items := map[uint32]bool{}
	groups := regexp.MustCompile(`(?s)\[group\](.*?)\[/group\]`).FindAllStringSubmatch(equipment, -1)
	for _, group := range groups {
		body, exists := collectionSection(group[1], "need item index")
		if !exists {
			return nil, fmt.Errorf("collection group missing [need item index]")
		}
		values, err := collectionNumbers(body)
		if err != nil || len(values) == 0 {
			return nil, fmt.Errorf("invalid collection group items")
		}
		// Every listed equipment ID remains registerable. The compression
		// tag describes the client's display grouping, not an entitlement
		// to consume only the first listed template.
		for _, id := range values {
			items[id] = true
		}
	}
	for id := range items {
		c.Items = append(c.Items, id)
	}
	sort.Slice(c.Items, func(i, j int) bool { return c.Items[i] < c.Items[j] })
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}
