package catalog

import (
	"dfolan/internal/catalog/pvf"
	"fmt"
	"regexp"
	"sort"
	"strconv"
)

// Achievement book native sources inside the live inner PVF. They are the
// single content source for the CMD1983 book replies and the NOTI2168
// A-section point aggregates; there is no JSON fallback.
const (
	AchievementDefsSource       = "etc/achievements/achievements.cos"
	AchievementCategoriesSource = "etc/achievements/categories.cos"
	AchievementLevelsSource     = "etc/achievements/levelgroups.cos"
)

// AchievementCategory is one [category] block of categories.cos: a book the
// client can query through CMD1983 (books 100/200/300/400/500 plus the total
// pseudo-category 1). Basic is its [basic] level-group reference.
type AchievementCategory struct {
	No    uint32 `json:"no"`
	Basic uint32 `json:"basic,omitempty"`
}

// AchievementDef is one [achievement list] row of achievements.cos:
// `id category flag group tier flag2 <detail> ...` where group is the
// levelgroups.cos [no] carrying the goal, point value and reward.
type AchievementDef struct {
	ID       uint32 `json:"id"`
	Category uint32 `json:"category"`
	Group    uint32 `json:"group"`
}

// AchievementLevel is the single real [value] row of a levelgroups.cos
// [level] block (every group in the live table carries exactly one grade plus
// a -1 terminator). Goal is the progress the wire row needs for flag=2;
// Points feed the per-book and total achievement score; the reward triple is
// the item granted on completion.
type AchievementLevel struct {
	Goal        uint32 `json:"goal"`
	Points      uint32 `json:"points"`
	RewardType  uint32 `json:"reward_type,omitempty"`
	RewardItem  uint32 `json:"reward_item,omitempty"`
	RewardCount uint32 `json:"reward_count,omitempty"`
}

// AchievementBook is the catalog behind CMD1983 and the NOTI2168 A-section:
// categories, their achievements, and each achievement's goal/point/reward.
type AchievementBook struct {
	Source pvf.ArchiveSnapshot `json:"source"`

	Categories   []AchievementCategory       `json:"categories"`
	Achievements []AchievementDef            `json:"achievements"`
	Levels       map[uint32]AchievementLevel `json:"levels"`

	catSet   map[uint32]bool
	achByID  map[uint32]*AchievementDef
	achByCat map[uint32][]uint32
}

func (c *AchievementBook) index() {
	c.catSet = make(map[uint32]bool, len(c.Categories))
	for _, cat := range c.Categories {
		c.catSet[cat.No] = true
	}
	c.achByID = make(map[uint32]*AchievementDef, len(c.Achievements))
	c.achByCat = make(map[uint32][]uint32)
	for i := range c.Achievements {
		a := &c.Achievements[i]
		c.achByID[a.ID] = a
		c.achByCat[a.Category] = append(c.achByCat[a.Category], a.ID)
	}
}

// ensureIndex lazily builds lookup maps so loaded and hand-built catalogs
// both work without a constructor call.
func (c *AchievementBook) ensureIndex() {
	if c.catSet == nil {
		c.index()
	}
}

// HasCategory reports whether no is a queryable book.
func (c *AchievementBook) HasCategory(no uint32) bool {
	if c == nil {
		return false
	}
	c.ensureIndex()
	return c.catSet[no]
}

// Category returns the book an achievement belongs to.
func (c *AchievementBook) Category(id uint32) (uint32, bool) {
	if c == nil {
		return 0, false
	}
	c.ensureIndex()
	a, ok := c.achByID[id]
	if !ok {
		return 0, false
	}
	return a.Category, true
}

// AchievementsIn returns the catalogued achievement ids of a book, in source
// (ascending id) order.
func (c *AchievementBook) AchievementsIn(cat uint32) []uint32 {
	if c == nil {
		return nil
	}
	c.ensureIndex()
	return c.achByCat[cat]
}

// Level returns the goal/points/reward of an achievement id; ok=false when
// the achievement or its level group is not in this PVF revision.
func (c *AchievementBook) Level(id uint32) (AchievementLevel, bool) {
	if c == nil {
		return AchievementLevel{}, false
	}
	c.ensureIndex()
	a, ok := c.achByID[id]
	if !ok {
		return AchievementLevel{}, false
	}
	lv, ok := c.Levels[a.Group]
	return lv, ok
}

// Goal is the progress needed to complete the achievement; 0 when unknown.
func (c *AchievementBook) Goal(id uint32) uint32 {
	lv, ok := c.Level(id)
	if !ok {
		return 0
	}
	return lv.Goal
}

// Points is the achievement score the id contributes to its book once done.
func (c *AchievementBook) Points(id uint32) uint32 {
	lv, ok := c.Level(id)
	if !ok {
		return 0
	}
	return lv.Points
}

// Books returns the queryable book ids in ascending order (the CMD1983 books
// 100..500; the total pseudo-category 1 is not a client book and is skipped).
func (c *AchievementBook) Books() []uint32 {
	if c == nil {
		return nil
	}
	c.ensureIndex()
	out := make([]uint32, 0, len(c.Categories))
	for _, cat := range c.Categories {
		if cat.No == 1 {
			continue
		}
		out = append(out, cat.No)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// BookPoints sums the PVF point values of the book's achievements present in
// completed. Achievements this PVF revision does not define contribute 0.
func (c *AchievementBook) BookPoints(book uint32, completed map[uint32]bool) uint32 {
	if c == nil {
		return 0
	}
	var sum uint32
	for _, id := range c.AchievementsIn(book) {
		if completed[id] {
			sum += c.Points(id)
		}
	}
	return sum
}

// TotalPoints is the all-book score shown in the CMD1983 header and the
// NOTI2168 A-section (1,1,total) rows: the sum of every book's BookPoints.
func (c *AchievementBook) TotalPoints(completed map[uint32]bool) uint32 {
	var sum uint32
	for _, book := range c.Books() {
		sum += c.BookPoints(book, completed)
	}
	return sum
}

var (
	achListSection = regexp.MustCompile(`(?s)\[\s*achievement list\s*\](.*?)\[\s*/achievement list\s*\]`)
	achDefRow      = regexp.MustCompile(`(?m)^\s*(\d+)\s+(\d+)\s+-?\d+\s+(\d+)\s+-?\d+\s+-?\d+\s+<20::`)
	achCatBlock    = regexp.MustCompile(`(?s)\[\s*category\s*\](.*?)\[\s*/category\s*\]`)
	achCatNo       = regexp.MustCompile(`\[\s*no\s*\]\s*(\d+)`)
	achCatBasic    = regexp.MustCompile(`\[\s*basic\s*\]\s*(\d+)`)
	achLevelBlock  = regexp.MustCompile(`(?s)\[\s*level\s*\](.*?)\[\s*/level\s*\]`)
	achLevelNo     = regexp.MustCompile(`\[\s*no\s*\]\s*(\d+)`)
	achLevelValue  = regexp.MustCompile(`(?s)\[\s*value\s*\](.*?)\[\s*/value\s*\]`)
	achValueRow    = regexp.MustCompile(`(?m)^\s*(-?\d+)\s+(-?\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s+(\d+)`)
)

// ImportAchievementDefs parses the [achievement list] section of
// achievements.cos into id/category/level-group rows.
func ImportAchievementDefs(text string) ([]AchievementDef, error) {
	scope := achListSection.FindStringSubmatch(text)
	if scope == nil {
		return nil, fmt.Errorf("no [achievement list] section")
	}
	rows := achDefRow.FindAllStringSubmatch(scope[1], -1)
	if len(rows) == 0 {
		return nil, fmt.Errorf("no achievement rows")
	}
	out := make([]AchievementDef, 0, len(rows))
	seen := map[uint32]bool{}
	for _, row := range rows {
		id, _ := strconv.ParseUint(row[1], 10, 32)
		cat, _ := strconv.ParseUint(row[2], 10, 32)
		group, _ := strconv.ParseUint(row[3], 10, 32)
		if seen[uint32(id)] {
			return nil, fmt.Errorf("duplicate achievement %d", id)
		}
		seen[uint32(id)] = true
		out = append(out, AchievementDef{ID: uint32(id), Category: uint32(cat), Group: uint32(group)})
	}
	return out, nil
}

// ImportAchievementCategories parses categories.cos [category] blocks.
func ImportAchievementCategories(text string) ([]AchievementCategory, error) {
	blocks := achCatBlock.FindAllStringSubmatch(text, -1)
	if len(blocks) == 0 {
		return nil, fmt.Errorf("no [category] blocks")
	}
	out := make([]AchievementCategory, 0, len(blocks))
	seen := map[uint32]bool{}
	for _, block := range blocks {
		var c AchievementCategory
		m := achCatNo.FindStringSubmatch(block[1])
		if m == nil {
			return nil, fmt.Errorf("category block missing [no]")
		}
		v, _ := strconv.ParseUint(m[1], 10, 32)
		c.No = uint32(v)
		if seen[c.No] {
			return nil, fmt.Errorf("duplicate category %d", c.No)
		}
		seen[c.No] = true
		if m = achCatBasic.FindStringSubmatch(block[1]); m != nil {
			v, _ = strconv.ParseUint(m[1], 10, 32)
			c.Basic = uint32(v)
		}
		out = append(out, c)
	}
	return out, nil
}

// ImportAchievementLevels parses levelgroups.cos into level-group no -> its
// single real grade row. The live table ends every group with a (-1,0,...)
// terminator which is dropped here.
func ImportAchievementLevels(text string) (map[uint32]AchievementLevel, error) {
	blocks := achLevelBlock.FindAllStringSubmatch(text, -1)
	if len(blocks) == 0 {
		return nil, fmt.Errorf("no [level] blocks")
	}
	out := make(map[uint32]AchievementLevel, len(blocks))
	for _, block := range blocks {
		body := block[1]
		m := achLevelNo.FindStringSubmatch(body)
		if m == nil {
			return nil, fmt.Errorf("level block missing [no]")
		}
		no64, _ := strconv.ParseUint(m[1], 10, 32)
		no := uint32(no64)
		v := achLevelValue.FindStringSubmatch(body)
		if v == nil {
			return nil, fmt.Errorf("level group %d: missing [value]", no)
		}
		var lv *AchievementLevel
		for _, row := range achValueRow.FindAllStringSubmatch(v[1], -1) {
			grade, _ := strconv.ParseInt(row[1], 10, 32)
			goal, _ := strconv.ParseInt(row[2], 10, 32)
			if grade <= 0 || goal <= 0 {
				continue
			}
			points, _ := strconv.ParseUint(row[3], 10, 32)
			rtype, _ := strconv.ParseUint(row[4], 10, 32)
			ritem, _ := strconv.ParseUint(row[5], 10, 32)
			rcount, _ := strconv.ParseUint(row[6], 10, 32)
			lv = &AchievementLevel{
				Goal:        uint32(goal),
				Points:      uint32(points),
				RewardType:  uint32(rtype),
				RewardItem:  uint32(ritem),
				RewardCount: uint32(rcount),
			}
		}
		if lv == nil {
			continue
		}
		out[no] = *lv
	}
	return out, nil
}

// NativeAchievementBook reads the three etc/achievements/*.cos tables out of
// the live archive and validates the cross references (achievement ids unique,
// every def's category catalogued). A missing or malformed table is an
// explicit error - no JSON fallback exists for this catalog.
func NativeAchievementBook(a pvf.Reader) (*AchievementBook, error) {
	read := func(path string) (string, error) {
		f, ok := a.FindFile(path)
		if !ok {
			return "", fmt.Errorf("missing native achievement table %s", path)
		}
		text, err := a.FileText(f.Index)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", path, err)
		}
		return text, nil
	}
	achText, err := read(AchievementDefsSource)
	if err != nil {
		return nil, err
	}
	defs, err := ImportAchievementDefs(achText)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", AchievementDefsSource, err)
	}
	catText, err := read(AchievementCategoriesSource)
	if err != nil {
		return nil, err
	}
	cats, err := ImportAchievementCategories(catText)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", AchievementCategoriesSource, err)
	}
	lvText, err := read(AchievementLevelsSource)
	if err != nil {
		return nil, err
	}
	levels, err := ImportAchievementLevels(lvText)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", AchievementLevelsSource, err)
	}
	catSet := make(map[uint32]bool, len(cats))
	for _, cat := range cats {
		catSet[cat.No] = true
	}
	for _, a := range defs {
		if !catSet[a.Category] {
			return nil, fmt.Errorf("achievement %d references unknown category %d", a.ID, a.Category)
		}
	}
	c := &AchievementBook{
		Source:       a.Snapshot(),
		Categories:   cats,
		Achievements: defs,
		Levels:       levels,
	}
	c.index()
	return c, nil
}
