package catalog

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
	"regexp"
	"strconv"
)

// ChronologyGroupsSource is the native path of the story chronology group
// registry inside the live inner PVF. It is the single content source for
// NOTI2309: the login push mirrors this [group] [index] table as the
// account's unlocked chronology set.
const ChronologyGroupsSource = "n_quest/chronology/chronology.cos"

var chronologyGroupIndex = regexp.MustCompile(`(?s)\[\s*group\s*\](.*?)\[\s*/group\s*\]`)
var chronologyIndexValue = regexp.MustCompile(`\[\s*index\s*\]\s*(\d+)`)

// NativeChronologyGroups reads every [group] [index] entry out of the live
// archive. A missing file or a malformed table is an explicit error - there
// is no JSON fallback for this registry.
func NativeChronologyGroups(a pvf.Reader) ([]uint32, error) {
	f, ok := a.FindFile(ChronologyGroupsSource)
	if !ok {
		return nil, fmt.Errorf("missing native chronology table %s", ChronologyGroupsSource)
	}
	text, err := a.FileText(f.Index)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ChronologyGroupsSource, err)
	}
	groups, err := ParseChronologyGroups(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ChronologyGroupsSource, err)
	}
	return groups, nil
}

// ParseChronologyGroups parses the chronology.cos text. Every [group] block
// must carry exactly one [index]; duplicates and unparsable blocks fail the
// parse rather than silently dropping a registry entry.
func ParseChronologyGroups(text string) ([]uint32, error) {
	blocks := chronologyGroupIndex.FindAllStringSubmatch(text, -1)
	if len(blocks) == 0 {
		return nil, fmt.Errorf("no [group] blocks")
	}
	groups := make([]uint32, 0, len(blocks))
	seen := map[uint32]bool{}
	for _, block := range blocks {
		m := chronologyIndexValue.FindStringSubmatch(block[1])
		if m == nil {
			return nil, fmt.Errorf("[group] block without [index]")
		}
		id, err := strconv.ParseUint(m[1], 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid [group] [index] %q", m[1])
		}
		if seen[uint32(id)] {
			return nil, fmt.Errorf("duplicate [group] [index] %d", id)
		}
		seen[uint32(id)] = true
		groups = append(groups, uint32(id))
	}
	return groups, nil
}
