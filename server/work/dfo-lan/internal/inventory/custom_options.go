package inventory

import (
	"crypto/rand"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/game/protocol"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
	"path"
	"sort"
	"strings"
)

// Modern custom options use six u16 cells at raw record +127, independently
// of the three byte-ID magic-seal options at +60. See native 14576DDB2/14576FC30.
const CustomOptionOffset = 127
const customOptionsVersion = 2

type CustomOptionChoice struct {
	ID     uint16
	Weight uint32
}
type CustomOptionCatalog struct {
	Groups          map[int32][]CustomOptionChoice
	Policies        map[uint16]CustomOptionPolicy
	CategoryWeights map[string]uint32
	Growth          *CustomOptionGrowth
	BuffSwap        *BuffSwapCatalog
	EquipmentSlots  map[uint32]int
}
type CustomOptionPolicy struct {
	Job, Family string
	Growtypes   uint32
	Category    string
}
type CustomOptionOwner struct {
	Job         string
	Advancement byte
}

func CustomOwnerFromState(raw json.RawMessage) CustomOptionOwner {
	var v struct {
		Source      string `json:"source_path"`
		Advancement byte   `json:"advancement"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return CustomOptionOwner{}
	}

	return CustomOptionOwner{strings.TrimSuffix(strings.ToLower(path.Base(strings.ReplaceAll(v.Source, "\\", "/"))), ".chr"), v.Advancement}
}
func (c *CustomOptionCatalog) available(id uint16, owner CustomOptionOwner, families map[string]bool) bool {
	p := c.Policies[id]
	if p.Family != "" && families[p.Family] {
		return false
	}
	if p.Job == "" || p.Job == "all" {
		return true
	}
	return p.Job == owner.Job && p.Growtypes&(1<<owner.Advancement) != 0
}

func ImportCustomOptions(a pvf.Reader) (*CustomOptionCatalog, error) {
	s, err := catalog.ResolveScript(a, "etc/newrandomoption/randomoptiondropgroup.etc")
	if err != nil {
		return nil, err
	}
	c, err := ParseCustomOptions(s.Cells)
	if err != nil {
		return nil, err
	}
	if _, ok := a.FindFile("etc/newrandomoption/localcustomoptions.cos"); ok {
		policy, err := catalog.ResolveScript(a, "etc/newrandomoption/localcustomoptions.cos")
		if err != nil {
			return nil, err
		}
		if err := c.importPolicy(policy.Cells); err != nil {
			return nil, err
		}
	}
	if _, ok := a.FindFile("etc/newrandomoption/buffswap.cos"); ok {
		policy, err := catalog.ResolveScript(a, "etc/newrandomoption/buffswap.cos")
		if err != nil {
			return nil, err
		}
		if err := c.importBuffSwap(policy.Cells); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (c *CustomOptionCatalog) importPolicy(cells []pvf.Token) error {
	sections := optionSections(cells)
	c.EquipmentSlots = map[uint32]int{}
	for _, row := range sections["equipment option count"] {
		if len(row) != 2 || row[0].Type != 0 || row[0].Value <= 0 || row[1].Type != 0 || row[1].Value != 6 || c.EquipmentSlots[uint32(row[0].Value)] != 0 {
			return fmt.Errorf("invalid equipment custom option count")
		}
		c.EquipmentSlots[uint32(row[0].Value)] = int(row[1].Value)
	}
	c.CategoryWeights = map[string]uint32{}
	for _, row := range sections["option category weight"] {
		if len(row) != 2 || row[0].Type != 6 || row[0].Text == "" || row[1].Type != 0 || row[1].Value <= 0 || c.CategoryWeights[row[0].Text] != 0 {
			return fmt.Errorf("invalid custom option category weight")
		}
		c.CategoryWeights[row[0].Text] = uint32(row[1].Value)
	}
	for _, row := range sections["option policy"] {
		if (len(row) != 4 && len(row) != 5) || row[0].Type != 0 || row[0].Value <= 0 || row[0].Value > 65535 || row[1].Type != 6 || row[2].Type != 0 || row[3].Type != 6 {
			return fmt.Errorf("invalid custom option policy")
		}
		p := CustomOptionPolicy{Job: row[1].Text, Family: row[3].Text, Growtypes: uint32(row[2].Value)}
		if len(row) == 5 {
			if row[4].Type != 6 || c.CategoryWeights[row[4].Text] == 0 {
				return fmt.Errorf("unknown custom option category")
			}
			p.Category = row[4].Text
		}
		c.Policies[uint16(row[0].Value)] = p
	}
	return c.importGrowth(sections)
}

type customOptionBucket struct {
	Category string
	Weight   uint32
	Choices  []CustomOptionChoice
}

// Design budgets apply after owner/family filtering, so adding hundreds of
// class skill variants cannot crowd out the general and mechanic categories.
func (c *CustomOptionCatalog) buckets(pool []CustomOptionChoice, owner CustomOptionOwner, used map[uint16]bool, families map[string]bool) []customOptionBucket {
	groups := map[string][]CustomOptionChoice{}
	for _, choice := range pool {
		if used[choice.ID] || !c.available(choice.ID, owner, families) {
			continue
		}
		category := ""
		if len(c.CategoryWeights) > 0 {
			category = c.Policies[choice.ID].Category
			if category == "" {
				category = "general"
			}
		}
		groups[category] = append(groups[category], choice)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	result := make([]customOptionBucket, 0, len(keys))
	for _, k := range keys {
		weight := uint32(1)
		if len(c.CategoryWeights) > 0 {
			weight = c.CategoryWeights[k]
		}
		if weight > 0 {
			result = append(result, customOptionBucket{k, weight, groups[k]})
		}
	}
	return result
}

func (c *CustomOptionCatalog) rollPool(pool []CustomOptionChoice, owner CustomOptionOwner, used map[uint16]bool, families map[string]bool) ([]CustomOptionChoice, error) {
	buckets := c.buckets(pool, owner, used, families)
	if len(buckets) == 0 {
		return nil, nil
	}
	if len(buckets) == 1 {
		return buckets[0].Choices, nil
	}
	var total uint64
	for _, b := range buckets {
		total += uint64(b.Weight)
	}
	roll, err := rand.Int(rand.Reader, new(big.Int).SetUint64(total))
	if err != nil {
		return nil, err
	}
	v := roll.Uint64()
	for _, b := range buckets {
		if v < uint64(b.Weight) {
			return b.Choices, nil
		}
		v -= uint64(b.Weight)
	}
	return nil, fmt.Errorf("custom option category selection failed")
}

func ParseCustomOptions(cells []pvf.Token) (*CustomOptionCatalog, error) {
	c := &CustomOptionCatalog{Groups: map[int32][]CustomOptionChoice{}, Policies: map[uint16]CustomOptionPolicy{}}
	for _, row := range optionSections(cells)["random option type group"] {
		if len(row) < 3 || len(row)%2 != 1 || row[0].Type != 0 || row[0].Value <= 0 {
			return nil, fmt.Errorf("invalid custom option group")
		}
		id := row[0].Value
		if len(c.Groups[id]) > 0 {
			return nil, fmt.Errorf("duplicate custom option group %d", id)
		}
		seen := map[uint16]bool{}
		for n := 1; n < len(row); n += 2 {
			if row[n].Type != 0 || row[n+1].Type != 0 || row[n].Value <= 0 || row[n].Value > 65535 || row[n+1].Value <= 0 {
				return nil, fmt.Errorf("invalid custom option choice in group %d", id)
			}
			option := uint16(row[n].Value)
			if seen[option] {
				return nil, fmt.Errorf("duplicate custom option %d in group %d", option, id)
			}
			seen[option] = true
			c.Groups[id] = append(c.Groups[id], CustomOptionChoice{option, uint32(row[n+1].Value)})
		}
	}
	if len(c.Groups) == 0 {
		return nil, fmt.Errorf("empty custom option groups")
	}
	return c, nil
}

func CustomOptionCount(rarity int32) int {
	switch rarity {
	case 2:
		return 1
	case 3:
		return 2
	case 6:
		return 3
	case 4:
		return 4
	}
	return 0
}

// Installed once by bootstrap, like the existing durability and period sources.
// Initialization only occurs in creation/migration/save transactions; projections
// never roll. A failed transaction publishes and persists no new result.
var customEquipmentSource func(BagEquipment, CustomOptionOwner) (BagEquipment, error)

func SetCustomEquipmentSource(fn func(BagEquipment, CustomOptionOwner) (BagEquipment, error)) {
	customEquipmentSource = fn
}
func PrepareCustomEquipment(item BagEquipment, owners ...CustomOptionOwner) (BagEquipment, error) {
	if customEquipmentSource == nil {
		return item, nil
	}
	var owner CustomOptionOwner
	if len(owners) > 0 {
		owner = owners[0]
	}
	return customEquipmentSource(item, owner)
}

// Operator awards use the same native rules even outside the gateway, where
// bootstrap's equipment factory has not been installed.
func (c *EquipmentCatalog) prepareCustomEquipment(item BagEquipment, owner CustomOptionOwner) (BagEquipment, error) {
	if customEquipmentSource != nil {
		return PrepareCustomEquipment(item, owner)
	}
	if c == nil || c.Full == nil {
		return item, nil
	}
	d, err := c.definitionResolved(item.Template, 0)
	if err != nil {
		return item, nil
	}
	item = removeDisabledMagicSeal(d, item)
	rules := d.Fields["[create random option]"]
	if len(rules) < 3 || rules[1].Type != 0 {
		return item, nil
	}
	full := c.Full
	full.mu.Lock()
	if full.customOptions == nil && full.archive != nil {
		options, err := ImportCustomOptions(full.archive)
		if err != nil {
			full.mu.Unlock()
			return item, err
		}
		full.customOptions = options
	}
	options := full.customOptions
	full.mu.Unlock()
	if rules[1].Value < 1001 || rules[1].Value > 1012 {
		if options == nil || options.BuffSwap == nil {
			return item, nil
		}
		if _, dedicated := options.BuffSwap.Equipment[item.Template]; !dedicated {
			return item, nil
		}
	}
	return c.WithCustomOptions(options, item, owner)
}

func (c *EquipmentCatalog) WithCustomOptions(options *CustomOptionCatalog, item BagEquipment, owners ...CustomOptionOwner) (BagEquipment, error) {
	return c.withCustomOptions(options, item, false, owners...)
}

// preserveExisting is used only when rerolling: an already saved locked
// family remains valid even if it is retired from the current draw pool or
// belongs to another owner. Newly drawn choices still use owner filtering.
func (c *EquipmentCatalog) withCustomOptions(options *CustomOptionCatalog, item BagEquipment, preserveExisting bool, owners ...CustomOptionOwner) (BagEquipment, error) {
	var owner CustomOptionOwner
	if len(owners) > 0 {
		owner = owners[0]
	}
	d, err := c.definitionResolved(item.Template, 0)
	if err != nil {
		return item, nil
	}
	item = removeDisabledMagicSeal(d, item)
	if options != nil && options.BuffSwap != nil {
		if policy, ok := options.BuffSwap.Equipment[item.Template]; ok {
			return options.withBuffSwap(item, policy)
		}
	}
	if options == nil {
		return item, nil
	}
	expanding := false
	if item.CustomOptionsVersion == customOptionsVersion && item.CustomOptionsTemplate == item.Template {
		if expected := options.EquipmentSlots[item.Template]; expected == 6 {
			row := EquipmentRow(item)
			for slot := 0; slot < expected; slot++ {
				expanding = expanding || binary.LittleEndian.Uint16(row[CustomOptionOffset+slot*2:]) == 0
			}
		}
	}
	if item.CustomOptionsVersion == customOptionsVersion && item.CustomOptionsTemplate == item.Template && !expanding {
		if options.Growth != nil {
			return options.Growth.prepare(item, options.Policies)
		}
		return item, nil
	}
	rarity := d.Fields["[rarity]"]
	if len(rarity) != 1 {
		return item, nil
	}
	count := CustomOptionCount(rarity[0].Value)
	if rarity[0].Value == 4 && options.EquipmentSlots[item.Template] == 6 {
		count = 6
	}
	// Appending the two slots must preserve saved families, including retired
	// choices and class-specific choices currently stored in an account vault.
	preserveExisting = preserveExisting || expanding
	if count == 0 {
		if item.CustomOptionsVersion != 0 && item.CustomOptionsTemplate != item.Template {
			row := EquipmentRow(item)
			clear(row[CustomOptionOffset : CustomOptionOffset+12])
			clear(row[CustomOptionExperienceOffset : CustomOptionExperienceOffset+8])
			item.Record = append([]byte(nil), row[:]...)
			item.CustomOptionsVersion = 0
			item.CustomOptionsTemplate = 0
			item.CustomOptionExperience = nil
		}
		return item, nil
	}
	kind := d.Fields["[equipment type]"]
	if len(kind) == 0 || !customOptionKind(kind[0].Text) {
		return item, nil
	}
	rules := d.Fields["[create random option]"]
	if len(rules) == 0 {
		return item, nil
	} // a non-wearable/special definition has no added layer
	if len(rules) != count*3 {
		return item, fmt.Errorf("equipment %d has %d custom cells, want %d", item.Template, len(rules), count*3)
	}
	if err = item.ValidateRecord(); err != nil {
		return item, err
	}
	record := EquipmentRow(item)
	used := map[uint16]bool{}
	families := map[string]bool{}
	var ids [6]uint16
	pools := make([][]CustomOptionChoice, count)
	for n := 0; n < count; n++ {
		t := rules[n*3 : n*3+3]
		if t[0].Type != 0 || t[1].Type != 0 || t[2].Type != 0 || t[0].Value != int32(n+1) || t[1].Value <= 0 || t[2].Value != -1 {
			return item, fmt.Errorf("equipment %d custom slot %d is not an additional random slot", item.Template, n+1)
		}
		pool := options.Groups[t[1].Value]
		pools[n] = pool
		old := binary.LittleEndian.Uint16(record[CustomOptionOffset+n*2:])
		// Retiring a family from new drops does not erase a saved growth ID.
		family := options.Policies[old].Family
		canRetain := options.available(old, owner, families)
		if preserveExisting {
			canRetain = family == "" || !families[family]
		}
		if options.Growth != nil && item.CustomOptionsVersion != 0 && old != 0 &&
			options.Growth.LevelByID[old] != 0 && !used[old] && canRetain {
			ids[n] = old
			used[old] = true
			families[options.Policies[old].Family] = true
			continue
		}
		for _, choice := range pool {
			same := choice.ID == old
			if options.Growth != nil && old != 0 {
				a, known := options.Policies[old]
				same = known && a.Family == options.Policies[choice.ID].Family
			}
			if same && !used[old] && (options.Policies[old].Family == "" || !families[options.Policies[old].Family]) {
				ids[n] = old
				used[old] = true
				families[options.Policies[old].Family] = true
			}
		}
	}
	for n, pool := range pools {
		if ids[n] != 0 {
			continue
		}
		pool, err = options.rollPool(pool, owner, used, families)
		if err != nil {
			return item, err
		}
		var total uint64
		for _, choice := range pool {
			if !used[choice.ID] && options.available(choice.ID, owner, families) {
				total += uint64(choice.Weight)
			}
		}
		{
			if total == 0 {
				return item, fmt.Errorf("equipment %d custom slot %d has no unused choice", item.Template, n+1)
			}
			roll, e := rand.Int(rand.Reader, new(big.Int).SetUint64(total))
			if e != nil {
				return item, e
			}
			v := roll.Uint64()
			for _, choice := range pool {
				if used[choice.ID] || !options.available(choice.ID, owner, families) {
					continue
				}
				if v < uint64(choice.Weight) {
					ids[n] = choice.ID
					break
				}
				v -= uint64(choice.Weight)
			}
		}
		used[ids[n]] = true
		families[options.Policies[ids[n]].Family] = true
	}
	for n, id := range ids {
		binary.LittleEndian.PutUint16(record[CustomOptionOffset+n*2:], id)
	}
	item.Record = append([]byte(nil), record[:]...)
	item.CustomOptionsVersion = customOptionsVersion
	item.CustomOptionsTemplate = item.Template
	if options.Growth != nil {
		item, err = options.Growth.prepare(item, options.Policies)
		if err != nil {
			return item, err
		}
	}
	return item, nil
}

func customOptionKind(kind string) bool {
	switch kind {
	case "[weapon]", "[coat]", "[pants]", "[shoulder]", "[waist]", "[shoes]", "[wrist]", "[amulet]", "[ring]", "[support]", "[magic stone]", "[earring]":
		return true
	}
	return false
}

// Definition eligibility owns the retired magic-seal layer. Its byte triples
// are independent of trade binding, custom options, experience and enhancement.
func removeDisabledMagicSeal(def EquipmentDefinition, item BagEquipment) BagEquipment {
	kind := def.Fields["[equipment type]"]
	if len(kind) == 0 || !customOptionKind(kind[0].Text) || len(item.Record) != protocol.CurrentItemRecordSize {
		return item
	}
	flag := def.Fields["[random option]"]
	if len(flag) == 1 && flag[0].Value == 1 {
		return item
	}
	for _, value := range item.Record[RandomOptionCountOffset:RandomOptionBlockEnd] {
		if value != 0 {
			item.Record = append([]byte(nil), item.Record...)
			clear(item.Record[RandomOptionCountOffset:RandomOptionBlockEnd])
			break
		}
	}
	return item
}

// Raw records, rather than mutable definitions or client claims, travel with
// this instance through mail, vault, wear, drop and NOTI13/14/party projections.
var _ [protocol.CurrentItemRecordSize - CustomOptionOffset - 12]byte
