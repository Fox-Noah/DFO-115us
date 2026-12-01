package catalog

import (
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
)

// MonsterCollectionModel tags configs/monstercollection.generated.json, the
// monster-collection tables exported from
// contents/2022/110levelextensionsystem/monstercollection/*.cos by
// cmd/monstercollectionimport.
const MonsterCollectionModel = "source-monster-collection-v1"

// MonsterCollectionGrade is one upgrade step: upgrading a collection standing
// at this grade's index consumes Count of Piece. The source [grades] table
// carries a (level, piece, count) row per step plus a (5,0,0) terminator;
// only real steps are kept, so Grades[i] is the cost of going i -> i+1.
type MonsterCollectionGrade struct {
	Piece uint32 `json:"piece"`
	Count uint32 `json:"count"`
}

// MonsterCollectionEntry is one [collection] block of monster.cos.
type MonsterCollectionEntry struct {
	No     uint32                   `json:"no"`
	Group  uint32                   `json:"group"`
	Grades []MonsterCollectionGrade `json:"grades"`
	// Drop is [drop item data unique no]; 0 means the block carries none.
	Drop uint32 `json:"drop,omitempty"`
	// Tag is the [monster tag] string cell, kept verbatim.
	Tag string `json:"tag,omitempty"`
}

// MonsterCollectionPiece is one [piece] block of pieces.cos. LinkedItems are
// the [linked stackable item index] ids - the stackable templates that
// represent this piece on the item side.
type MonsterCollectionPiece struct {
	No          uint32   `json:"no"`
	Collection  uint32   `json:"collection"`
	Grade       uint32   `json:"grade"`
	Slot        uint32   `json:"slot"`
	LinkedItems []uint32 `json:"linked_items"`
	// RewardItems is [refine] [reward item index], the exchange outputs for
	// surplus pieces; Cost is [refine] [cost].
	RewardItems []uint32 `json:"reward_items,omitempty"`
	Cost        uint32   `json:"cost,omitempty"`
}

// MonsterCollectionGroup is one [group info] [group] block of group.cos.
type MonsterCollectionGroup struct {
	No          uint32   `json:"no"`
	Collections []uint32 `json:"collections"`
	Reward      uint32   `json:"reward"`
}

// MonsterCollectionRewardTier is one rewards.cos [values] row: when the
// group's summed collection levels reach At, the player may claim Item x Count.
type MonsterCollectionRewardTier struct {
	At    uint32 `json:"at"`
	Item  uint32 `json:"item"`
	Count uint32 `json:"count"`
}

// MonsterCollectionDropRow is one drops.cos [values] row. Item is the piece
// item template that may drop in Dungeon at Grade; Stackable is its linked
// stackable id.
type MonsterCollectionDropRow struct {
	Dungeon   uint32 `json:"dungeon"`
	Grade     uint32 `json:"grade"`
	Item      uint32 `json:"item"`
	Stackable uint32 `json:"stackable"`
}

// MonsterCollection is the full catalog: five source tables indexed for the
// collection window and upgrade flow.
type MonsterCollection struct {
	Model          string              `json:"model"`
	Source         pvf.ArchiveSnapshot `json:"source"`
	DefinitionPath string              `json:"definition_path"`
	DefinitionSHA  string              `json:"definition_sha256"`

	Collections []MonsterCollectionEntry `json:"collections"`
	Pieces      []MonsterCollectionPiece `json:"pieces"`
	Groups      []MonsterCollectionGroup `json:"groups"`
	// Rewards maps group no -> ordered tiers (rewards.cos [reward] rows are
	// keyed by the same group no as group.cos [group info]).
	Rewards map[uint32][]MonsterCollectionRewardTier `json:"rewards"`
	// Drops maps [drop item] no -> rows; referenced by Collection.Drop.
	Drops map[uint32][]MonsterCollectionDropRow `json:"drops,omitempty"`

	collectionByNo map[uint32]*MonsterCollectionEntry
	piecesByColl   map[uint32][]MonsterCollectionPiece
	pieceByLinked  map[uint32]uint32 // item template -> piece no
}

func (c *MonsterCollection) index() {
	c.collectionByNo = make(map[uint32]*MonsterCollectionEntry, len(c.Collections))
	c.piecesByColl = make(map[uint32][]MonsterCollectionPiece)
	c.pieceByLinked = make(map[uint32]uint32)
	for i := range c.Collections {
		c.collectionByNo[c.Collections[i].No] = &c.Collections[i]
	}
	for _, p := range c.Pieces {
		c.piecesByColl[p.Collection] = append(c.piecesByColl[p.Collection], p)
		for _, item := range p.LinkedItems {
			c.pieceByLinked[item] = p.No
		}
	}
}

// index lazily builds the lookup maps so both LoadMonsterCollection output
// and hand-built catalogs (tests) work without a separate constructor.
func (c *MonsterCollection) ensureIndex() {
	if c.collectionByNo == nil {
		c.index()
	}
}

// Collection returns the catalog entry for a collection number.
func (c *MonsterCollection) Collection(no uint32) (MonsterCollectionEntry, bool) {
	if c == nil {
		return MonsterCollectionEntry{}, false
	}
	c.ensureIndex()
	e, ok := c.collectionByNo[no]
	if !ok {
		return MonsterCollectionEntry{}, false
	}
	return *e, true
}

// CollectionPieces returns every piece row of a collection, source order.
func (c *MonsterCollection) CollectionPieces(no uint32) []MonsterCollectionPiece {
	if c == nil {
		return nil
	}
	c.ensureIndex()
	return c.piecesByColl[no]
}

// PieceByLinkedItem resolves a linked stackable item id to its piece number.
func (c *MonsterCollection) PieceByLinkedItem(item uint32) (uint32, bool) {
	if c == nil {
		return 0, false
	}
	c.ensureIndex()
	no, ok := c.pieceByLinked[item]
	return no, ok
}

var (
	mcCollectionBlock = regexp.MustCompile(`(?s)\[\s*collection\s*\](.*?)\[\s*/collection\s*\]`)
	mcNumber          = regexp.MustCompile(`\[\s*no\s*\]\s*(\d+)`)
	mcGroupNumber     = regexp.MustCompile(`\[\s*group no\s*\]\s*(\d+)`)
	mcGrades          = regexp.MustCompile(`(?s)\[\s*grades\s*\](.*?)\[\s*/grades\s*\]`)
	mcDropNo          = regexp.MustCompile(`\[\s*drop item data unique no\s*\]\s*(\d+)`)
	mcMonsterTag      = regexp.MustCompile("\\[\\s*monster tag\\s*\\]\\s*`([^`]*)`")
	mcTriples         = regexp.MustCompile(`(\d+)\s+(\d+)\s+(\d+)`)
	mcPieceBlock      = regexp.MustCompile(`(?s)\[\s*piece\s*\](.*?)\[\s*/piece\s*\]`)
	mcPieceGrades     = regexp.MustCompile(`\[\s*grades\s*\]\s*(\d+)`)
	mcLinkedItems     = regexp.MustCompile(`\[\s*linked stackable item index\s*\]\s*([0-9 ]+)`)
	mcCollectionNo    = regexp.MustCompile(`\[\s*collection no\s*\]\s*(\d+)`)
	mcCollectionList  = regexp.MustCompile(`(?s)\[\s*collection no\s*\](.*?)\[\s*/collection no\s*\]`)
	mcSlotIndex       = regexp.MustCompile(`\[\s*inven slot index\s*\]\s*(\d+)`)
	mcRefine          = regexp.MustCompile(`(?s)\[\s*refine\s*\](.*?)\[\s*/refine\s*\]`)
	mcRewardItems     = regexp.MustCompile(`\[\s*reward item index\s*\]\s*([0-9 ]+)`)
	mcCost            = regexp.MustCompile(`\[\s*cost\s*\]\s*(\d+)`)
	mcGroupInfo       = regexp.MustCompile(`(?s)\[\s*group info\s*\](.*?)\[\s*/group info\s*\]`)
	mcGroupBlock      = regexp.MustCompile(`(?s)\[\s*group\s*\](.*?)\[\s*/group\s*\]`)
	mcRewardNo        = regexp.MustCompile(`\[\s*reward no\s*\]\s*(\d+)`)
	mcRewardBlock     = regexp.MustCompile(`(?s)\[\s*reward\s*\](.*?)\[\s*/reward\s*\]`)
	mcValues          = regexp.MustCompile(`(?s)\[\s*values\s*\](.*?)\[\s*/values\s*\]`)
	mcQuadruples      = regexp.MustCompile(`(\d+)\s+(\d+)\s+(\d+)\s+(\d+)`)
	mcDropBlock       = regexp.MustCompile(`(?s)\[\s*drop item\s*\](.*?)\[\s*/drop item\s*\]`)
)

func mcUint(re *regexp.Regexp, text, field string) (uint32, error) {
	m := re.FindStringSubmatch(text)
	if m == nil {
		return 0, fmt.Errorf("missing %s", field)
	}
	v, err := strconv.ParseUint(m[1], 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q", field, m[1])
	}
	return uint32(v), nil
}

func mcUintList(text string) []uint32 {
	var out []uint32
	for _, m := range regexp.MustCompile(`\d+`).FindAllString(text, -1) {
		if v, err := strconv.ParseUint(m, 10, 32); err == nil {
			out = append(out, uint32(v))
		}
	}
	return out
}

// ImportMonsterCollections parses the decompiled monster.cos text.
func ImportMonsterCollections(text string) ([]MonsterCollectionEntry, error) {
	blocks := mcCollectionBlock.FindAllStringSubmatch(text, -1)
	if len(blocks) == 0 {
		return nil, fmt.Errorf("no [collection] blocks")
	}
	out := make([]MonsterCollectionEntry, 0, len(blocks))
	seen := map[uint32]bool{}
	for _, block := range blocks {
		body := block[1]
		e := MonsterCollectionEntry{}
		var err error
		if e.No, err = mcUint(mcNumber, body, "collection [no]"); err != nil {
			return nil, err
		}
		if seen[e.No] {
			return nil, fmt.Errorf("duplicate collection %d", e.No)
		}
		seen[e.No] = true
		if e.Group, err = mcUint(mcGroupNumber, body, "collection [group no]"); err != nil {
			return nil, fmt.Errorf("collection %d: %w", e.No, err)
		}
		g := mcGrades.FindStringSubmatch(body)
		if g == nil {
			return nil, fmt.Errorf("collection %d: missing [grades]", e.No)
		}
		rows := mcTriples.FindAllStringSubmatch(g[1], -1)
		if len(rows) == 0 {
			return nil, fmt.Errorf("collection %d: empty [grades]", e.No)
		}
		for i, row := range rows {
			level, _ := strconv.ParseUint(row[1], 10, 32)
			piece, _ := strconv.ParseUint(row[2], 10, 32)
			count, _ := strconv.ParseUint(row[3], 10, 32)
			if uint32(level) != uint32(i) {
				return nil, fmt.Errorf("collection %d: [grades] row %d has level %d", e.No, i, level)
			}
			if piece == 0 {
				if i != len(rows)-1 {
					return nil, fmt.Errorf("collection %d: zero piece before last [grades] row", e.No)
				}
				continue
			}
			e.Grades = append(e.Grades, MonsterCollectionGrade{Piece: uint32(piece), Count: uint32(count)})
		}
		if len(e.Grades) == 0 {
			return nil, fmt.Errorf("collection %d: no upgrade steps", e.No)
		}
		if m := mcDropNo.FindStringSubmatch(body); m != nil {
			v, _ := strconv.ParseUint(m[1], 10, 32)
			e.Drop = uint32(v)
		}
		if m := mcMonsterTag.FindStringSubmatch(body); m != nil {
			e.Tag = m[1]
		}
		out = append(out, e)
	}
	return out, nil
}

// ImportMonsterCollectionPieces parses the decompiled pieces.cos text.
func ImportMonsterCollectionPieces(text string) ([]MonsterCollectionPiece, error) {
	blocks := mcPieceBlock.FindAllStringSubmatch(text, -1)
	if len(blocks) == 0 {
		return nil, fmt.Errorf("no [piece] blocks")
	}
	out := make([]MonsterCollectionPiece, 0, len(blocks))
	seen := map[uint32]MonsterCollectionPiece{}
	for _, block := range blocks {
		body := block[1]
		p := MonsterCollectionPiece{}
		var err error
		if p.No, err = mcUint(mcNumber, body, "piece [no]"); err != nil {
			return nil, err
		}
		if p.Grade, err = mcUint(mcPieceGrades, body, "piece [grades]"); err != nil {
			return nil, fmt.Errorf("piece %d: %w", p.No, err)
		}
		m := mcLinkedItems.FindStringSubmatch(body)
		if m == nil {
			return nil, fmt.Errorf("piece %d: missing [linked stackable item index]", p.No)
		}
		p.LinkedItems = mcUintList(m[1])
		if len(p.LinkedItems) == 0 {
			return nil, fmt.Errorf("piece %d: empty linked item list", p.No)
		}
		if p.Collection, err = mcUint(mcCollectionNo, body, "piece [collection no]"); err != nil {
			return nil, fmt.Errorf("piece %d: %w", p.No, err)
		}
		if p.Slot, err = mcUint(mcSlotIndex, body, "piece [inven slot index]"); err != nil {
			return nil, fmt.Errorf("piece %d: %w", p.No, err)
		}
		if r := mcRefine.FindStringSubmatch(body); r != nil {
			if m := mcRewardItems.FindStringSubmatch(r[1]); m != nil {
				p.RewardItems = mcUintList(m[1])
			}
			if v, err := mcUint(mcCost, r[1], "piece [cost]"); err == nil {
				p.Cost = v
			}
		}
		// The live pieces.cos ships five identical duplicate blocks
		// (2076-2080). A repeat is tolerated only while it is byte-identical
		// in meaning; a conflicting redefinition still fails the import.
		if prev, dup := seen[p.No]; dup {
			if prev.Collection != p.Collection || prev.Grade != p.Grade || prev.Slot != p.Slot ||
				!equalUint32s(prev.LinkedItems, p.LinkedItems) || !equalUint32s(prev.RewardItems, p.RewardItems) || prev.Cost != p.Cost {
				return nil, fmt.Errorf("conflicting duplicate piece %d", p.No)
			}
			continue
		}
		seen[p.No] = p
		out = append(out, p)
	}
	return out, nil
}

func equalUint32s(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ImportMonsterCollectionGroups parses the [group info] section of the
// decompiled group.cos text. The file's other [group] blocks (sub group list,
// group list) describe UI tabs only and are not collection groups.
func ImportMonsterCollectionGroups(text string) ([]MonsterCollectionGroup, error) {
	scope := mcGroupInfo.FindStringSubmatch(text)
	if scope == nil {
		return nil, fmt.Errorf("no [group info] section")
	}
	blocks := mcGroupBlock.FindAllStringSubmatch(scope[1], -1)
	if len(blocks) == 0 {
		return nil, fmt.Errorf("no [group info] [group] blocks")
	}
	out := make([]MonsterCollectionGroup, 0, len(blocks))
	seen := map[uint32]bool{}
	for _, block := range blocks {
		body := block[1]
		g := MonsterCollectionGroup{}
		var err error
		if g.No, err = mcUint(mcNumber, body, "group [no]"); err != nil {
			return nil, err
		}
		if seen[g.No] {
			return nil, fmt.Errorf("duplicate group %d", g.No)
		}
		seen[g.No] = true
		m := mcCollectionList.FindStringSubmatch(body)
		if m == nil {
			return nil, fmt.Errorf("group %d: missing [collection no]", g.No)
		}
		g.Collections = mcUintList(m[1])
		if len(g.Collections) == 0 {
			return nil, fmt.Errorf("group %d: empty collection list", g.No)
		}
		if g.Reward, err = mcUint(mcRewardNo, body, "group [reward no]"); err != nil {
			return nil, fmt.Errorf("group %d: %w", g.No, err)
		}
		out = append(out, g)
	}
	return out, nil
}

// ImportMonsterCollectionRewards parses the decompiled rewards.cos text into
// group no -> ordered tiers.
func ImportMonsterCollectionRewards(text string) (map[uint32][]MonsterCollectionRewardTier, error) {
	blocks := mcRewardBlock.FindAllStringSubmatch(text, -1)
	if len(blocks) == 0 {
		return nil, fmt.Errorf("no [reward] blocks")
	}
	out := make(map[uint32][]MonsterCollectionRewardTier, len(blocks))
	for _, block := range blocks {
		body := block[1]
		g, err := mcUint(mcGroupNumber, body, "reward [group no]")
		if err != nil {
			return nil, err
		}
		v := mcValues.FindStringSubmatch(body)
		if v == nil {
			return nil, fmt.Errorf("reward group %d: missing [values]", g)
		}
		var tiers []MonsterCollectionRewardTier
		for _, row := range mcTriples.FindAllStringSubmatch(v[1], -1) {
			at, _ := strconv.ParseUint(row[1], 10, 32)
			item, _ := strconv.ParseUint(row[2], 10, 32)
			count, _ := strconv.ParseUint(row[3], 10, 32)
			tiers = append(tiers, MonsterCollectionRewardTier{At: uint32(at), Item: uint32(item), Count: uint32(count)})
		}
		if len(tiers) == 0 {
			return nil, fmt.Errorf("reward group %d: empty [values]", g)
		}
		out[g] = tiers
	}
	return out, nil
}

// ImportMonsterCollectionDrops parses the decompiled drops.cos text into
// [drop item] no -> rows.
func ImportMonsterCollectionDrops(text string) (map[uint32][]MonsterCollectionDropRow, error) {
	blocks := mcDropBlock.FindAllStringSubmatch(text, -1)
	if len(blocks) == 0 {
		return nil, fmt.Errorf("no [drop item] blocks")
	}
	out := make(map[uint32][]MonsterCollectionDropRow, len(blocks))
	for _, block := range blocks {
		body := block[1]
		no, err := mcUint(mcNumber, body, "drop item [no]")
		if err != nil {
			return nil, err
		}
		// 84 of the 476 source blocks carry only [no] - a registered drop id
		// with no drops defined. They import as empty row lists.
		var rows []MonsterCollectionDropRow
		if v := mcValues.FindStringSubmatch(body); v != nil {
			for _, row := range mcQuadruples.FindAllStringSubmatch(v[1], -1) {
				dungeon, _ := strconv.ParseUint(row[1], 10, 32)
				grade, _ := strconv.ParseUint(row[2], 10, 32)
				item, _ := strconv.ParseUint(row[3], 10, 32)
				stackable, _ := strconv.ParseUint(row[4], 10, 32)
				rows = append(rows, MonsterCollectionDropRow{
					Dungeon: uint32(dungeon), Grade: uint32(grade),
					Item: uint32(item), Stackable: uint32(stackable),
				})
			}
		}
		out[no] = rows
	}
	return out, nil
}

// LoadMonsterCollection reads and validates the generated catalog, then builds
// its lookup indexes.
func LoadMonsterCollection(path string) (*MonsterCollection, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c MonsterCollection
	if err = json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.Model != MonsterCollectionModel {
		return nil, fmt.Errorf("monster collection model %q, want %q", c.Model, MonsterCollectionModel)
	}
	if c.DefinitionPath == "" {
		return nil, fmt.Errorf("monster collection definition path required")
	}
	if len(c.Collections) == 0 || len(c.Pieces) == 0 {
		return nil, fmt.Errorf("empty monster collection catalog")
	}
	return validateMonsterCollection(&c)
}

// validateMonsterCollection builds the lookup indexes and verifies every
// cross-table reference. Shared by the historical JSON baseline loader and
// the native PVF reader - the checks are content invariants, not format
// properties.
func validateMonsterCollection(c *MonsterCollection) (*MonsterCollection, error) {
	c.index()
	pieceByNo := make(map[uint32]MonsterCollectionPiece, len(c.Pieces))
	for _, p := range c.Pieces {
		if _, dup := pieceByNo[p.No]; dup {
			return nil, fmt.Errorf("duplicate piece %d", p.No)
		}
		pieceByNo[p.No] = p
	}
	for _, e := range c.Collections {
		if len(e.Grades) == 0 {
			return nil, fmt.Errorf("collection %d: no upgrade steps", e.No)
		}
		for i, g := range e.Grades {
			p, ok := pieceByNo[g.Piece]
			if !ok {
				return nil, fmt.Errorf("collection %d grade %d references missing piece %d", e.No, i, g.Piece)
			}
			if p.Collection != e.No {
				return nil, fmt.Errorf("collection %d grade %d piece %d belongs to collection %d", e.No, i, g.Piece, p.Collection)
			}
		}
	}
	for _, g := range c.Groups {
		for _, no := range g.Collections {
			if _, ok := c.Collection(no); !ok {
				return nil, fmt.Errorf("group %d references missing collection %d", g.No, no)
			}
		}
		if g.Reward != 0 {
			if _, ok := c.Rewards[g.Reward]; !ok {
				return nil, fmt.Errorf("group %d references missing reward %d", g.No, g.Reward)
			}
		}
	}
	return c, nil
}
