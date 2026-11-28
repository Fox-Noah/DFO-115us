package inventory

import (
	"crypto/rand"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
)

//go:embed monster_companions.generated.json
var monsterCompanionJSON []byte

const companionExperienceWireFlag uint32 = 0x40000000

type companionForm struct {
	Item       uint32
	Species    uint16
	Stage      int
	SourceRank uint8 `json:"source_rank"`
	SkillGrade uint8 `json:"skill_grade"`
	Name       string
}

type companionEdge struct {
	To        uint32
	Tag       string
	MinPoints uint32 `json:"min_points"`
	Weight    uint32
}

type companionRules struct {
	Capsule struct {
		ID         uint32
		Experience uint32
	}
	Egg, Hatchling   uint32
	HatchlingName    string `json:"hatchling_name"`
	Forms            []companionForm
	Edges            map[uint32][]companionEdge
	EnemyThemes      map[uint32]string   `json:"enemy_themes"`
	DungeonThemes    map[uint32][]string `json:"dungeon_themes"`
	LevelGates       []byte              `json:"level_gates"`
	GuaranteedLevels []byte              `json:"guaranteed_levels"`
	StageBasis       string              `json:"stage_basis"`
	MaxRoutes        int                 `json:"max_routes"`
	Experience       struct {
		Room  [5]uint32 `json:"room_by_difficulty"`
		Clear uint32    `json:"dungeon_clear"`
		First uint32    `json:"first_level_cost"`
		Last  uint32    `json:"last_level_cost"`
		Max   int       `json:"max_level"`
	}
	Roll struct {
		Base         uint32 `json:"base_chance"`
		ChanceStep   uint32 `json:"points_per_chance"`
		MaxBonus     uint32 `json:"max_point_chance"`
		Pity         uint32 `json:"pity_per_failure"`
		Max          uint32 `json:"max_chance"`
		WeightStep   uint32 `json:"points_per_weight_bonus"`
		MaxWeightAdd uint32 `json:"max_weight_bonus"`
	}
}

var companionCatalog, companionForms, companionThresholds = loadCompanions()

func loadCompanions() (companionRules, map[uint32]companionForm, []uint32) {
	var rules companionRules
	if err := json.Unmarshal(monsterCompanionJSON, &rules); err != nil {
		panic(err)
	}
	if rules.Egg == 0 || rules.Hatchling == 0 || len(rules.LevelGates) != 4 || len(rules.GuaranteedLevels) != 4 || rules.Experience.Max != 100 ||
		rules.StageBasis != "actual_companion_combat_v1" || rules.MaxRoutes < 1 ||
		rules.Roll.ChanceStep == 0 || rules.Roll.WeightStep == 0 || rules.Roll.Max != 100 ||
		rules.Experience.First != 10 || rules.Experience.Last != 1000 || rules.Capsule.ID == 0 || rules.Capsule.Experience == 0 {
		panic("invalid monster companion rules")
	}
	for stage, level := range rules.GuaranteedLevels {
		if rules.LevelGates[stage] == 0 || level < rules.LevelGates[stage] || int(level) > rules.Experience.Max ||
			(stage > 0 && level <= rules.GuaranteedLevels[stage-1]) {
			panic("invalid monster companion guaranteed levels")
		}
	}
	forms := map[uint32]companionForm{rules.Hatchling: {Item: rules.Hatchling}}
	species := make(map[uint16]bool, len(rules.Forms))
	for _, form := range rules.Forms {
		if _, found := forms[form.Item]; found || form.Item == 0 || form.Item > 65535 ||
			form.Species == 0 || species[form.Species] || form.Stage < 1 || form.Stage > 4 ||
			form.SourceRank > 3 || form.SkillGrade > 2 {
			panic("invalid monster companion form")
		}
		forms[form.Item] = form
		species[form.Species] = true
	}
	for item := range rules.Edges {
		if _, found := forms[item]; !found {
			panic(fmt.Sprintf("unknown monster companion evolution source %d", item))
		}
	}
	for item, form := range forms {
		edges := rules.Edges[item]
		if form.Stage == 4 {
			if len(edges) != 0 {
				panic(fmt.Sprintf("final monster companion %d has evolution routes", item))
			}
			continue
		}
		if form.Stage != 0 && len(edges) > rules.MaxRoutes {
			panic(fmt.Sprintf("too many monster companion routes for %d", item))
		}
		var accessible bool
		seen := make(map[uint32]bool, len(edges))
		for _, edge := range edges {
			target := forms[edge.To]
			if seen[edge.To] || target.Stage != form.Stage+1 || edge.Weight == 0 || edge.Tag == "" {
				panic(fmt.Sprintf("invalid monster companion evolution edge %d -> %d", item, edge.To))
			}
			seen[edge.To] = true
			accessible = accessible || edge.MinPoints == 0
		}
		if !accessible {
			panic("monster companion has no unconditional advancement")
		}
	}
	thresholds := make([]uint32, rules.Experience.Max-1)
	var cumulative uint32
	span := uint32(len(thresholds) - 1)
	for i := range thresholds {
		step := uint32(i)
		cumulative += rules.Experience.First + (rules.Experience.Last-rules.Experience.First)*step*step/(span*span)
		thresholds[i] = cumulative
	}
	return rules, forms, thresholds
}

type MonsterCompanionProgress struct {
	Experience uint32            `json:"experience,omitempty"`
	Points     map[string]uint32 `json:"points,omitempty"`
	Failures   uint32            `json:"failures,omitempty"`
}

type MonsterCompanionAward struct {
	Experience uint32 `json:"experience,omitempty"`
	EvolvedTo  uint32 `json:"evolved_to,omitempty"`
}

func companionLevel(exp uint32) byte {
	level := byte(1)
	for _, threshold := range companionThresholds {
		if exp < threshold {
			break
		}
		level++
	}
	return level
}

func creatureExperienceView(b Bag, template, key uint32) (uint32, byte) {
	if IsMonsterCompanion(template) {
		exp := b.MonsterCompanions[key].Experience
		return companionExperienceWireFlag | exp, companionLevel(exp)
	}
	exp := b.CreatureExperience[key]
	return exp, creatureLevel(exp)
}

func IsMonsterCompanion(template uint32) bool {
	_, ok := companionForms[template]
	return ok
}

// MonsterCompanionSpecies returns the native CRE identity for an evolved item.
func MonsterCompanionSpecies(template uint32) uint16 {
	return companionForms[template].Species
}

func IsMonsterCompanionEgg(template uint32) bool {
	return template == companionCatalog.Egg
}

func HatchMonsterCompanion(b *Bag, item *BagEquipment) error {
	if item.Template != companionCatalog.Hatchling {
		return nil
	}
	// New companion keys stay stable across storage and worn slots. Start in a
	// range disjoint from legacy slot-derived keys and keep the allocator monotonic.
	key := max(uint32(1000000), b.NextMonsterCompanionKey)
	if key == ^uint32(0) {
		return fmt.Errorf("monster companion instance keys exhausted")
	}
	b.NextMonsterCompanionKey = key + 1
	if b.MonsterCompanions == nil {
		b.MonsterCompanions = map[uint32]MonsterCompanionProgress{}
	}
	b.MonsterCompanions[key] = MonsterCompanionProgress{}
	row := EquipmentRow(*item)
	binary.LittleEndian.PutUint32(row[6:10], key)
	binary.LittleEndian.PutUint32(row[24:28], key)
	item.Record = append([]byte(nil), row[:]...)
	return nil
}

func companionRandom(limit uint32) (uint32, error) {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(limit)))
	if err != nil {
		return 0, err
	}
	return uint32(v.Uint64()), nil
}

func evolveCompanion(template uint32, stage int, level byte, p *MonsterCompanionProgress) (uint32, error) {
	rules := companionCatalog
	if stage >= len(rules.LevelGates) || level < rules.LevelGates[stage] {
		return 0, nil
	}
	var total uint32
	for _, edge := range rules.Edges[template] {
		points := p.Points[edge.Tag]
		if points >= edge.MinPoints {
			total += edge.Weight * (1 + min(rules.Roll.MaxWeightAdd, (points-edge.MinPoints)/rules.Roll.WeightStep))
		}
	}
	if total == 0 {
		return 0, nil
	}
	// Compare the new level against the next stage's deadline so old pets
	// already past it also advance on their next level-up.
	if level < rules.GuaranteedLevels[stage] {
		chance := min(rules.Roll.Max, rules.Roll.Base+min(rules.Roll.MaxBonus, p.Points["adventure"]/rules.Roll.ChanceStep)+p.Failures*rules.Roll.Pity)
		draw, err := companionRandom(100)
		if err != nil {
			return 0, err
		}
		if draw >= chance {
			p.Failures++
			return 0, nil
		}
	}
	draw, err := companionRandom(total)
	if err != nil {
		return 0, err
	}
	for _, edge := range rules.Edges[template] {
		points := p.Points[edge.Tag]
		if points < edge.MinPoints {
			continue
		}
		weight := edge.Weight * (1 + min(rules.Roll.MaxWeightAdd, (points-edge.MinPoints)/rules.Roll.WeightStep))
		if draw < weight {
			p.Failures = 0
			return edge.To, nil
		}
		draw -= weight
	}
	return 0, fmt.Errorf("monster companion evolution weights exhausted")
}

// AwardMonsterCompanion runs inside the character's owned room/clear event.
// It returns handled=false for an ordinary pet so its legacy clear still runs.
func AwardMonsterCompanion(state json.RawMessage, dungeon uint32, difficulty byte, clear, disabled bool, enemies []uint32) (json.RawMessage, MonsterCompanionAward, bool, error) {
	var result MonsterCompanionAward
	b, err := ReadBag(state)
	if err != nil {
		return nil, result, false, err
	}
	item := equippedMonsterCompanion(&b)
	if item == nil {
		return state, result, false, nil
	}
	if disabled {
		return state, result, true, nil
	}
	if difficulty < 1 || difficulty > 5 {
		return nil, result, true, fmt.Errorf("invalid monster companion difficulty")
	}
	rules := companionCatalog
	gain, points := rules.Experience.Room[difficulty-1], uint32(difficulty)
	if clear {
		gain, points = rules.Experience.Clear, 5
	}
	tags := map[string]bool{"adventure": true}
	for _, theme := range rules.DungeonThemes[dungeon] {
		tags[theme] = true
	}
	for _, template := range enemies {
		if theme := rules.EnemyThemes[template]; theme != "" {
			tags[theme] = true
		}
	}
	result, err = addCompanionExperience(&b, item, gain, points, tags)
	if err != nil || (result.Experience == 0 && result.EvolvedTo == 0) {
		return state, result, true, err
	}
	saved, err := SaveBag(state, b)
	return saved, result, true, err
}

func equippedMonsterCompanion(b *Bag) *BagEquipment {
	for i := range b.Worn {
		item := &b.Worn[i]
		if item.Slot == 26 && IsMonsterCompanion(item.Template) {
			return item
		}
	}
	return nil
}

func addCompanionExperience(b *Bag, item *BagEquipment, gain, points uint32, tags map[string]bool) (MonsterCompanionAward, error) {
	var result MonsterCompanionAward
	key := creatureKey(*item, 1)
	p := b.MonsterCompanions[key]
	before := p.Experience
	maximum := companionThresholds[len(companionThresholds)-1]
	if before < maximum {
		result.Experience = min(gain, maximum-before)
	}
	p.Experience += result.Experience
	if result.Experience != 0 && len(tags) > 0 && p.Points == nil {
		p.Points = map[string]uint32{}
	}
	if result.Experience != 0 {
		for tag := range tags {
			p.Points[tag] += points
		}
	}
	lastLevel := companionLevel(p.Experience)
	stage := companionForms[item.Template].Stage
	for level := companionLevel(before) + 1; level <= lastLevel; level++ {
		to, err := evolveCompanion(item.Template, stage, level, &p)
		if err != nil {
			return MonsterCompanionAward{}, err
		}
		if to != 0 {
			result.EvolvedTo = to
			item.Template = to
			stage = companionForms[to].Stage
		}
	}
	// A reviewed form may move to a lower stage while keeping its instance XP.
	// Reconcile overdue guaranteed stages on the next owned growth event even
	// if that event does not cross a level or the pet is already level 100.
	for stage < len(companionCatalog.GuaranteedLevels) && lastLevel >= companionCatalog.GuaranteedLevels[stage] {
		to, err := evolveCompanion(item.Template, stage, lastLevel, &p)
		if err != nil {
			return MonsterCompanionAward{}, err
		}
		if to == 0 {
			break
		}
		result.EvolvedTo = to
		item.Template = to
		stage = companionForms[to].Stage
	}
	if result.EvolvedTo != 0 {
		row := EquipmentRow(*item)
		item.Record = append([]byte(nil), row[:]...)
	}
	if b.MonsterCompanions == nil {
		b.MonsterCompanions = map[uint32]MonsterCompanionProgress{}
	}
	b.MonsterCompanions[key] = p
	return result, nil
}

func applyCompanionCapsule(b *Bag) (MonsterCompanionAward, error) {
	item := equippedMonsterCompanion(b)
	if item == nil {
		return MonsterCompanionAward{}, fmt.Errorf("no equipped monster companion")
	}
	key := creatureKey(*item, 1)
	if b.MonsterCompanions[key].Experience >= companionThresholds[len(companionThresholds)-1] {
		return MonsterCompanionAward{}, fmt.Errorf("equipped monster companion is at maximum level")
	}
	result, err := addCompanionExperience(b, item, companionCatalog.Capsule.Experience, 0, nil)
	if err == nil && result.Experience == 0 {
		err = fmt.Errorf("equipped monster companion is at maximum level")
	}
	return result, err
}
