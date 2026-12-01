package expertjob

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// EnchanterSourcePath is the native expert-job definition inside the live
// inner PVF. It plus the six enchant-scroll stackables and every card
// stackable the [rarity recipe] tables name are the single content source
// for CMD593 - there is no JSON runtime fallback.
const EnchanterSourcePath = "character/expertjob/enchanter.exj"

var (
	exjRarityBlock      = regexp.MustCompile(`(?s)\[\s*rarity\s*\]\s*(\d+)(.*?)\[\s*/rarity\s*\]`)
	exjPartTag          = regexp.MustCompile(`^\[[a-z _]+\]$`)
	exjNumOrFloatTokens = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
)

// exjSectionText returns the body of the first [name] ... [/name] section.
func exjSectionText(text, name string) (string, bool) {
	re := regexp.MustCompile(fmt.Sprintf(`(?s)\[\s*%s\s*\](.*?)\[\s*/%s\s*\]`, regexp.QuoteMeta(name), regexp.QuoteMeta(name)))
	m := re.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// exjInts collects every numeric literal inside a body, in order. The .exj
// tables mix ints and floats (chance columns); only the integer part is
// relevant for the fields this loader reads.
func exjInts(body string) []int64 {
	toks := exjNumOrFloatTokens.FindAllString(body, -1)
	out := make([]int64, 0, len(toks))
	for _, t := range toks {
		if i := strings.IndexByte(t, '.'); i >= 0 {
			t = t[:i]
		}
		n, err := strconv.ParseInt(t, 10, 64)
		if err == nil {
			out = append(out, n)
		}
	}
	return out
}

// exjFirstInt returns the first value of a [name] section or an error.
func exjFirstInt(text, name string) (uint32, error) {
	body, ok := exjSectionText(text, name)
	if !ok {
		return 0, fmt.Errorf("enchanter.exj missing [%s]", name)
	}
	ints := exjInts(body)
	if len(ints) == 0 || ints[0] < 0 {
		return 0, fmt.Errorf("enchanter.exj [%s] empty", name)
	}
	return uint32(ints[0]), nil
}

// exjInlineInts reads an unclosed [name] section: the .exj format leaves
// single-value tags like [endurance reduce], [endurance initial value] and
// [limit store charge] without a matching close tag - their body runs to
// the next tag.
func exjInlineInts(text, name string) ([]int64, bool) {
	re := regexp.MustCompile(fmt.Sprintf(`(?s)\[\s*%s\s*\](.*?)(?:\[\s*[a-z/]|\z)`, regexp.QuoteMeta(name)))
	m := re.FindStringSubmatch(text)
	if m == nil {
		return nil, false
	}
	return exjInts(m[1]), true
}

func exjInlineFirst(text, name string) (uint32, error) {
	ints, ok := exjInlineInts(text, name)
	if !ok || len(ints) == 0 || ints[0] < 0 {
		return 0, fmt.Errorf("enchanter.exj [%s] empty", name)
	}
	return uint32(ints[0]), nil
}

// recipeCells reads one enchant-scroll stackable through the item index and
// returns its cell stream.
func recipeCells(a pvf.Reader, index catalog.ItemIndex, id uint32) ([]pvf.Token, error) {
	item, ok := index.Items[id]
	if !ok {
		return nil, fmt.Errorf("recipe %d missing from item index", id)
	}
	return a.Tokens(item.Path)
}

// tokenInts collects the type-0 integer cells of a token slice.
func tokenInts(cells []pvf.Token) []int64 {
	out := make([]int64, 0, len(cells))
	for _, c := range cells {
		if c.Type == 0 {
			out = append(out, int64(c.Value))
		}
	}
	return out
}

// sectionCells is duplicated from catalog's unexported helper: type-3
// section markers toggle collection until the matching close tag.
func exjSectionCells(cells []pvf.Token, name string) []pvf.Token {
	var out []pvf.Token
	active := false
	for _, c := range cells {
		if c.Type == 3 {
			active = c.Text == name
			continue
		}
		if active {
			out = append(out, c)
		}
	}
	return out
}

// parseRecipe builds one Recipe from a scroll's cell stream.
func parseRecipe(id uint32, cells []pvf.Token) (Recipe, error) {
	var rec Recipe
	rec.Inputs = map[uint32]uint32{}
	rec.Outputs = map[uint32]uint32{}
	ints := tokenInts(exjSectionCells(cells, "[input item]"))
	if len(ints)%2 != 0 {
		return rec, fmt.Errorf("recipe %d [input item] odd cell count", id)
	}
	for i := 0; i+1 < len(ints); i += 2 {
		rec.Inputs[uint32(ints[i])] = uint32(ints[i+1])
	}
	if len(rec.Inputs) == 0 {
		return rec, fmt.Errorf("recipe %d has no inputs", id)
	}
	ints = tokenInts(exjSectionCells(cells, "[output item]"))
	for i := 0; i+1 < len(ints); i += 2 {
		rec.Outputs[uint32(ints[i])] = uint32(ints[i+1])
	}
	ints = tokenInts(exjSectionCells(cells, "[need skill]"))
	if len(ints) != 2 {
		return rec, fmt.Errorf("recipe %d [need skill] malformed", id)
	}
	rec.NeedSkill = [2]uint32{uint32(ints[0]), uint32(ints[1])}
	ints = tokenInts(exjSectionCells(cells, "[bead item]"))
	if len(ints) != 2 {
		return rec, fmt.Errorf("recipe %d [bead item] malformed", id)
	}
	rec.BeadItem = [2]uint32{uint32(ints[0]), uint32(ints[1])}
	if v, e := exjFirstCellInt(cells, "[sub type]"); e == nil {
		rec.SubType = v
	} else {
		return rec, fmt.Errorf("recipe %d [sub type] missing", id)
	}
	if v, e := exjFirstCellInt(cells, "[int data]"); e == nil {
		rec.IntData = v
	}
	// [expertjob only] carries the job name cell then the required level.
	ints = tokenInts(exjSectionCells(cells, "[expertjob only]"))
	if len(ints) > 0 {
		rec.ExpertJobLevel = uint32(ints[len(ints)-1])
	}
	return rec, nil
}

func exjFirstCellInt(cells []pvf.Token, name string) (uint32, error) {
	ints := tokenInts(exjSectionCells(cells, name))
	if len(ints) == 0 {
		return 0, fmt.Errorf("empty")
	}
	return uint32(ints[0]), nil
}

// parseCard reads one monster-card stackable: [rarity] plus the part tags
// inside [string data] (the leading .img path cell is skipped by the tag
// shape).
func parseCard(id uint32, cells []pvf.Token) (Card, error) {
	var c Card
	rarity, e := exjFirstCellInt(cells, "[rarity]")
	if e != nil {
		return c, fmt.Errorf("card %d [rarity] missing", id)
	}
	c.Rarity = rarity
	for _, tok := range exjSectionCells(cells, "[string data]") {
		if tok.Type == 6 && exjPartTag.MatchString(tok.Text) {
			c.Parts = append(c.Parts, tok.Text)
		}
	}
	return c, nil
}

// NativeCatalog reads the enchanter catalog straight from the archive:
// enchanter.exj for job constants, progression, rarity sections and the
// card→bead tables; each scroll stackable for the recipe rows; each card
// stackable for rarity and part tags. Missing files or malformed tables are
// explicit errors.
func NativeCatalog(a pvf.Reader, index catalog.ItemIndex) (*Catalog, error) {
	f, ok := a.FindFile(EnchanterSourcePath)
	if !ok {
		return nil, fmt.Errorf("missing native expert-job table %s", EnchanterSourcePath)
	}
	text, err := a.FileText(f.Index)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", EnchanterSourcePath, err)
	}
	c := &Catalog{
		SourceChecksum: a.Snapshot().Checksum,
		MonsterCardExp: map[int][]uint32{},
		Recipes:        map[uint32]Recipe{},
		Rarities:       map[uint32]Rarity{},
		Cards:          map[uint32]Card{},
	}
	if c.Skill, err = exjFirstInt(text, "skill"); err != nil {
		return nil, err
	}
	if c.EnduranceInitial, err = exjInlineFirst(text, "endurance initial value"); err != nil {
		return nil, err
	}
	{
		ints, ok := exjInlineInts(text, "endurance reduce")
		if !ok || len(ints) < 2 {
			return nil, fmt.Errorf("enchanter.exj [endurance reduce] malformed")
		}
		c.EnduranceReduce = [2]uint32{uint32(ints[0]), uint32(ints[1])}
	}
	if c.LimitStoreCharge, err = exjInlineFirst(text, "limit store charge"); err != nil {
		return nil, err
	}
	// [expertness exp] pairs (threshold, unused) — keep every threshold.
	{
		body, ok := exjSectionText(text, "expertness exp")
		ints := exjInts(body)
		if !ok || len(ints) < 2 || len(ints)%2 != 0 {
			return nil, fmt.Errorf("enchanter.exj [expertness exp] malformed")
		}
		for i := 0; i+1 < len(ints); i += 2 {
			c.ExpertnessExp = append(c.ExpertnessExp, uint32(ints[i]))
		}
		for i := 1; i < len(c.ExpertnessExp); i++ {
			if c.ExpertnessExp[i] <= c.ExpertnessExp[i-1] {
				return nil, fmt.Errorf("expertness thresholds not increasing")
			}
		}
	}
	// [monstercard exp] rows: level + 10 gain columns.
	{
		body, ok := exjSectionText(text, "monstercard exp")
		if !ok {
			return nil, fmt.Errorf("enchanter.exj missing [monstercard exp]")
		}
		ints := exjInts(body)
		const cols = 11
		if len(ints) == 0 || len(ints)%cols != 0 {
			return nil, fmt.Errorf("enchanter.exj [monstercard exp] malformed: %d cells", len(ints))
		}
		for i := 0; i+cols <= len(ints); i += cols {
			lvl := int(ints[i])
			row := make([]uint32, 0, cols-1)
			for _, v := range ints[i+1 : i+cols] {
				row = append(row, uint32(v))
			}
			c.MonsterCardExp[lvl] = row
		}
	}
	// [rarity recipe] blocks: [rarity] N [recipe] id [expert job level] L
	// [base result] (card, bead) pairs.
	recipeIDs := map[uint32]bool{}
	for _, m := range exjRarityBlock.FindAllStringSubmatch(text, -1) {
		rar, e := strconv.ParseUint(m[1], 10, 32)
		if e != nil {
			return nil, fmt.Errorf("enchanter.exj [rarity] id %q", m[1])
		}
		block := m[2]
		recipe, e := exjInlineFirst(block, "recipe")
		if e != nil {
			return nil, fmt.Errorf("enchanter.exj rarity %d: %w", rar, e)
		}
		lvl, e := exjInlineFirst(block, "expert job level")
		if e != nil {
			return nil, fmt.Errorf("enchanter.exj rarity %d: %w", rar, e)
		}
		base, ok := exjSectionText(block, "base result")
		ints := exjInts(base)
		if !ok || len(ints) == 0 || len(ints)%2 != 0 {
			return nil, fmt.Errorf("enchanter.exj rarity %d [base result] malformed", rar)
		}
		cards := map[uint32]uint32{}
		for i := 0; i+1 < len(ints); i += 2 {
			cards[uint32(ints[i])] = uint32(ints[i+1])
		}
		recipeIDs[recipe] = true
		c.Rarities[uint32(rar)] = Rarity{Recipe: recipe, ExpertJobLevel: lvl, Cards: cards}
	}
	if len(c.Rarities) == 0 {
		return nil, fmt.Errorf("enchanter.exj [rarity recipe] absent")
	}
	// [auto learn recipe] adds any scroll not bound to a rarity section.
	if body, ok := exjSectionText(text, "auto learn recipe"); ok {
		ints := exjInts(body)
		for i := 0; i+1 < len(ints); i += 2 {
			recipeIDs[uint32(ints[i+1])] = true
		}
	}
	for id := range recipeIDs {
		cells, e := recipeCells(a, index, id)
		if e != nil {
			return nil, e
		}
		rec, e := parseRecipe(id, cells)
		if e != nil {
			return nil, e
		}
		c.Recipes[id] = rec
	}
	// Cards: every id the rarity whitelists name, rarity and part tags from
	// its own stackable, bead from the base-result pair.
	for _, sec := range c.Rarities {
		if _, ok := c.Recipes[sec.Recipe]; !ok {
			return nil, fmt.Errorf("rarity recipe %d absent from recipes", sec.Recipe)
		}
		if len(sec.Cards) == 0 {
			return nil, fmt.Errorf("rarity whitelist empty")
		}
		for cardID, bead := range sec.Cards {
			if _, done := c.Cards[cardID]; done {
				continue
			}
			item, ok := index.Items[cardID]
			if !ok {
				return nil, fmt.Errorf("card %d missing from item index", cardID)
			}
			cells, e := a.Tokens(item.Path)
			if e != nil {
				return nil, fmt.Errorf("card %d: %w", cardID, e)
			}
			card, e := parseCard(cardID, cells)
			if e != nil {
				return nil, e
			}
			card.Bead = bead
			c.Cards[cardID] = card
		}
	}
	return c, nil
}
