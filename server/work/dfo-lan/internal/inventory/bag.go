package inventory

import (
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"sort"
	"strings"
)

type BagRules struct {
	Model             string               `json:"model"`
	Source            string               `json:"source"`
	Slots             map[string][2]uint16 `json:"slots"`
	MissingStackLimit uint32               `json:"missing_stack_limit"`
	EquipmentSlots    [2]uint16            `json:"equipment_slots,omitempty"`
	// QuickSlots is the belt the client drags consumables onto, below the
	// equipment range. Live capture 20260912T004320 shows CMD19 asking to put
	// the 6003 stack from slot 65 into slot 3; every earlier build refused it
	// because list 0 modelled nothing but the equipment range, and the client
	// then showed its generic "target inventory is full" notice. Slot 0 is a
	// legal belt slot, so this range is not subject to the nonzero check the
	// type ranges use.
	QuickSlots [2]uint16 `json:"quick_slots,omitempty"`
}

// Quick reports whether a slot is part of the quick-use belt.
func (r BagRules) Quick(slot uint16) bool {
	return r.QuickSlots != [2]uint16{} && slot >= r.QuickSlots[0] && slot <= r.QuickSlots[1]
}

// LoadBagRules reads current slot ranges and stack limits.
// Source identifies the author for records; it never qualifies an operation.
func LoadBagRules(p string, source ...string) (BagRules, error) {
	var r BagRules
	b, e := os.ReadFile(p)
	if e != nil {
		return r, e
	}
	if e = json.Unmarshal(b, &r); e != nil {
		return r, e
	}
	if r.MissingStackLimit == 0 {
		return r, fmt.Errorf("invalid bag stack limit")
	}
	if len(source) > 0 {
		r.Source = source[0]
	}
	seen := map[uint16]bool{}
	if r.QuickSlots != [2]uint16{} {
		v := r.QuickSlots
		if v[0] > v[1] || v[1] > 65534 {
			return r, fmt.Errorf("invalid quick slot range")
		}
		if r.EquipmentSlots != [2]uint16{} && v[1] >= r.EquipmentSlots[0] {
			return r, fmt.Errorf("quick slots overlap the equipment bag")
		}
		for n := uint32(v[0]); n <= uint32(v[1]); n++ {
			seen[uint16(n)] = true
		}
	}
	if r.EquipmentSlots != [2]uint16{} {
		v := r.EquipmentSlots
		if v[0] == 0 || v[0] > v[1] || v[1] > 65534 {
			return r, fmt.Errorf("invalid equipment bag range")
		}
		for n := uint32(v[0]); n <= uint32(v[1]); n++ {
			seen[uint16(n)] = true
		}
	}
	// ⚠️ 2026-10-09：**允许两个类型共用同一段**（只拒绝"部分重叠"）。
	//
	// 依据：`internal/cashshop/pilot.go` 早就把 `[etc]` / `[waste]` / `[throw]` / `[hp]` …
	// 一起落在 65..120（注释写明「`[etc]` 消耗品兜底、落 Use 页」）—— 共用一段是既有口径。
	// 而 `Slots` 的消费方全是**正向**查表（`Slots[kind]` → 该类型可用的槽位区间：
	// bag.Add / box_native / disjoint 都是这个方向），共用一段不会产生歧义；
	// 真正会歧义的是**部分重叠**（区间交叉），所以那条仍然拒绝。
	//
	// 触发本改动的实例：沉月湖的誓约·星蕴石全是 `[etc]`，背包表里没有它 ⇒ 这一族永远发不出来。
	for _, v := range r.Slots {
		if v[0] == 0 || v[0] > v[1] || v[1] > 65534 {
			return r, fmt.Errorf("invalid bag slot range")
		}
		exact := false
		for _, other := range r.Slots {
			if other == v {
				exact = true
				break
			}
		}
		for n := uint32(v[0]); n <= uint32(v[1]); n++ {
			if !seen[uint16(n)] {
				continue
			}
			if exact {
				continue // 与别的类型整段相同：共用同一段槽位，合法
			}
			return r, fmt.Errorf("partially overlapping bag ranges")
		}
	}
	// 校验通过后统一登记（放在这里，避免"自己和自己重叠"被误判）。
	for _, v := range r.Slots {
		for n := uint32(v[0]); n <= uint32(v[1]); n++ {
			seen[uint16(n)] = true
		}
	}
	return r, nil
}

type BagItem struct {
	ExtraFields      map[string]json.RawMessage `json:"-"`
	Slot             uint16                     `json:"slot"`
	Template, Amount uint32
	ExpireTime       uint32 `json:"expire_time,omitempty"`
}
type Bag struct {
	TitleDisjointSeq    uint64 `json:"title_disjoint_seq,omitempty"`
	EquipmentQualitySeq uint64 `json:"equipment_quality_seq,omitempty"`
	// Legacy saves start at zero; every paid affix change advances atomically.
	MagicSealChangeSeq uint64 `json:"magic_seal_change_seq,omitempty"`
	// Missing in legacy saves; fences atomic emblem insertion/replacement.
	EmblemInlaySeq uint64 `json:"emblem_inlay_seq,omitempty"`

	// Old inventories omit the sequence and start at zero. It distinguishes
	// repeated compounds using stacks that keep the same slots and templates.
	EmblemCompoundSeq uint64 `json:"emblem_compound_seq,omitempty"`

	// Legacy inventories omit this field and keep their original avatar capacity.
	AvatarExpansion byte `json:"avatar_expansion,omitempty"`
	Expansion       byte `json:"expansion,omitempty"`
	// ClosetExpansion 是衣柜（Avatar Closet）档位：0=未购买（按官方默认档 1 下发），
	// N=已买到 Tier N。对应 PVF 商品 "Avatar Closet Expansion Kit"（3001197/8/9）。
	ClosetExpansion byte `json:"closet_expansion,omitempty"`
	// AvatarPresetPages 是装扮预设（Avatar Preset）已解锁的**页数**（= 页签/栏位数）。
	// 0 = 存档里没写过（按官方默认 1 页下发），N = 已用券解锁到 N+1 页。
	// 字段名 2026-10-10 从 avatar_preset_slots 改成 avatar_preset_pages：语义从
	// "每页条目数" 纠正为 "页签（栏位）数"，旧键自然作废、不用改存档。
	// 对应 PVF 商品 "Avatar Preset Expansion Ticket"（3003017 / 模板 590723098）。
	AvatarPresetPages byte                    `json:"avatar_preset_pages,omitempty"`
	Version           string                  `json:"version"`
	Gold              uint32                  `json:"gold"`
	Coin              uint32                  `json:"coin,omitempty"`
	Items             []BagItem               `json:"items"`
	PetItems          []BagItem               `json:"pet_items,omitempty"`
	Equipment         []BagEquipment          `json:"equipment,omitempty"`
	Worn              []BagEquipment          `json:"worn,omitempty"`
	Special           map[byte][]BagEquipment `json:"special_equipment,omitempty"`
	// Missing in legacy saves. Socket zero is projected from Worn slot 24;
	// the other four entries are the client's Reserved shield positions.
	KnightShieldDeck []uint32 `json:"knight_shield_deck,omitempty"`
	// CreatureExperience is keyed by the creature instance key stored in its
	// equipment record. Older saves omit it and start at zero experience.
	CreatureExperience      map[uint32]uint32                   `json:"creature_experience,omitempty"`
	MonsterCompanions       map[uint32]MonsterCompanionProgress `json:"monster_companions,omitempty"`
	NextMonsterCompanionKey uint32                              `json:"next_monster_companion_key,omitempty"`
	// Missing values in old saves mean a fully fed creature.
	CreatureSatiety map[uint32]byte `json:"creature_satiety,omitempty"`
	// Loyalty accrues in 1/360 point units: town/unequipped +1 per second,
	// equipped in a dungeon -6 per second. Old saves start at login time.
	CreatureLoyaltyUpdatedAt  int64            `json:"creature_loyalty_updated_at,omitempty"`
	CreatureLoyaltyDungeonKey uint32           `json:"creature_loyalty_dungeon_key,omitempty"`
	CreatureLoyaltyFraction   map[uint32]int64 `json:"creature_loyalty_fraction,omitempty"`
	// ExpandEquipFlags carries the extended equipment-slot unlock bits the
	// armoury draws its padlocks from: support 1<<0, magic stone 1<<1 and
	// earring 1<<4. Legacy quests 649/650/2636 awarded one bit each; every award
	// must accumulate, so this field is only ever OR-ed - assigning it would
	// relock whatever an earlier quest opened. The client reads the byte from
	// the USERINFO1 unlock slot (protocol entry_addition, native 14563d692)
	// and gates equipment slots 22/23/25 on bits 1/2/16. ReadBag and SaveBag
	// now add DefaultEquipSlotFlags for both existing and new characters.
	ExpandEquipFlags byte `json:"expand_equip_flags,omitempty"`
	// WeaponSkin 是幻化仓库（Skin Storage）里应用的武器外观：皮肤 id，实机就是被
	// 幻化那把武器的模板。0 表示没有应用，装备外观投影照旧使用穿戴中的武器模板，
	// 因此缺席（老存档）与 0 同义。
	//
	// 它只改外观：穿戴容器（list 3）里的武器对象、金库与背包里的物品都不动，
	// 所以脱装/换装的身份校验（stale equipment identity）不受影响。
	WeaponSkin uint32 `json:"weapon_skin,omitempty"`
	// WeaponSkins 是幻化仓库武器外观页签（NOTI1545 subtype 4）里已复制的皮肤 id，
	// 按复制顺序排列。
	//
	// 客户端把这个容器当会话态：NOTI1545 只在复制（CMD1592）时推过一次，重登后
	// 容器是空的，所以列表必须落库，入场时再按它重推一次。WeaponSkin（已应用的那
	// 一个）正常是它的成员；老存档没有本字段，见 WeaponSkinStorage 的兜底。
	WeaponSkins []uint32 `json:"weapon_skins,omitempty"`
	// WeaponSkinSeq 是幻化应用/解除的单调序号，每真正改一次外观加一。
	//
	// 它只服务于幂等键：CMD1565 的 Apply 与「浏览选中」是同一个帧，服务端按
	// 「角色 + 上一个皮肤 + 新皮肤」落事务，于是 A→B→A 的第三次和第一次键完全相同，
	// CommitCharacterEvent 会当成重放命中旧 receipt、闭包根本不执行，
	// 玩家看到的就是「替换不生效、状态停在 B」（实机 2026-09-27）。
	// 把序号一起编进键，每次真实切换都是新键；序号本身不参与任何投影。
	WeaponSkinSeq uint32 `json:"weapon_skin_seq,omitempty"`
	// AvatarDisjointSeq separates successive instances of the same avatar in
	// the same slot. Old saves begin at zero; it is not sent to the client.
	AvatarDisjointSeq uint64 `json:"avatar_disjoint_seq,omitempty"`
	// Old saves start at zero. Successive opening operations get distinct receipts.
	AvatarSocketSeq uint64 `json:"avatar_socket_seq,omitempty"`
	AvatarRecastSeq uint64 `json:"avatar_recast_seq,omitempty"`

	// tutorialActive 由 ReadBag 从角色 state 现算（不落库、不序列化）：当前角色是否还在
	// Starter Boost 训练轨道里。封存门禁 = 行的来源标记 TutorialLocked && 本字段为真，
	// 所以出关后同一件装备自动恢复出售/丢弃/寄件/入仓。
	tutorialActive bool
	customOwner    CustomOptionOwner
}

// inBoostTraining 是训练轨道探测谓词，由装配层（cmd/wireprobe/main.go）注入，
// 避免 inventory 反向依赖 boostup 包。nil = 活动关闭，一切照旧。
var inBoostTraining func(state json.RawMessage) bool

func SetInBoostTraining(fn func(json.RawMessage) bool) { inBoostTraining = fn }

// TutorialSealed 判定行是否处于封存中：来源在训练期内 **且** 当前仍在训练轨道。
// 包内三处门禁（出售/寄件/入仓）与装配层（CMD18 丢弃、开箱直落）共用这一个口径。
func (b Bag) TutorialSealed(row BagEquipment) bool {
	return row.TutorialLocked && b.tutorialActive
}

// TutorialMode 报告该背包读出时角色是否仍在训练轨道（给不经 AddEquipment 的建装路径盖同一个锁）。
func (b Bag) TutorialMode() bool { return b.tutorialActive }

// WeaponSlot 是穿戴容器（list 3）里的武器槽。[equipment type] 的序号空间里
// weapon = 12，装备外观块（0x145639840）与主副手互换都用同一个槽号。
const WeaponSlot uint16 = 12

// WeaponSkinStorage 给出幻化仓库武器页签要显示的皮肤 id 列表。
//
// 已应用的 WeaponSkin 一定也在里面（它本来就是从这个仓库里选出来应用的），所以
// 即使列表里没有它也要补进去 —— 老存档更是只有这一个可用。重复 id 只保留第一次：
// 客户端仓库行的身份就是皮肤 id，重复行会让选择/应用指到同一格。
func (b Bag) WeaponSkinStorage() []uint32 {
	seen := make(map[uint32]bool, len(b.WeaponSkins)+1)
	out := make([]uint32, 0, len(b.WeaponSkins)+1)
	for _, id := range b.WeaponSkins {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if b.WeaponSkin != 0 && !seen[b.WeaponSkin] {
		out = append(out, b.WeaponSkin)
	}
	return out
}

// AvatarPresetCount bounds only the native view; the saved extension stays intact.
func (b Bag) AvatarPresetCount() byte {
	pages := uint16(protocol.DefaultAvatarPresetPages()) + uint16(b.AvatarPresetPages)
	return byte(min(pages, uint16(protocol.MaxAvatarPresetPages)))
}

func ReadBag(state json.RawMessage) (Bag, error) {
	var fields map[string]json.RawMessage
	var b Bag
	if e := json.Unmarshal(state, &fields); e != nil {
		return b, e
	}
	if fields == nil {
		return b, fmt.Errorf("character state is not an object")
	}
	if inBoostTraining != nil {
		b.tutorialActive = inBoostTraining(state)
	}
	if p, ok := fields["inventory"]; ok {
		if e := json.Unmarshal(p, &b); e != nil {
			return b, e
		}
	} else {
		b.Version = "ordinary-bag-v1"
	}
	b.customOwner = CustomOwnerFromState(state)
	// Storage expansions are a server-wide entitlement for every character.
	// Apply it when reading both old and new saves so every operation and
	// client snapshot sees the same capacity, without touching stored items.
	b.Expansion = 2
	b.AvatarExpansion = protocol.MaxAvatarInventoryExpansion
	b.ClosetExpansion = protocol.MaxAvatarClosetExpansion
	b.ExpandEquipFlags |= DefaultEquipSlotFlags
	// Each operation and native payload owns its actual target/row requirements.
	// Reading an account must not preflight every unrelated container.
	return b, nil
}

// durabilityLimit 由启动期注入：给定模板返回源 `.equ` 里的 `[durability]` 上限。
// nil 时不做任何修正（行为与修复前一致）。
var durabilityLimit func(template uint32) (uint16, bool)

// SetDurabilityLimit 安装"装备耐久上限"查询源（cmd/wireprobe 装载完装备目录后调用）。
//
// 为什么需要它：每件装备的**耐久上限**写在源 `.equ` 的 `[durability]`（例如 11701025x
// 武器是 48），而耐久是**服务端权威**的实例字段。一旦有别的写入方把它写成超过上限的值
// （实机 2026-09-30：存档里出现 `100/48`），客户端会判定这件装备**非法** —— 表现正是
// "不能在装备库里登记 / 分解点不动 / 装备变换界面卡死"。落库前统一 clamp 是最省事也最
// 彻底的堵口：无论耐久从哪来（GM 工具、外部脚本、旧数据），写进存档时都合法。
func SetDurabilityLimit(fn func(template uint32) (uint16, bool)) { durabilityLimit = fn }

// clampDurability 把超出源上限的耐久压回上限。上限查不到、或为 0（该部位本来就无耐久
// 上限，如首饰/称号）时**不动**，避免把这类部位误改成 0。
func clampDurability(items []BagEquipment) {
	if durabilityLimit == nil {
		return
	}
	for i := range items {
		if items[i].Template == 0 {
			continue
		}
		if max, ok := durabilityLimit(items[i].Template); ok && max > 0 && items[i].Durability > max {
			items[i].Durability = max
		}
	}
}

func SaveBag(state json.RawMessage, b Bag) (json.RawMessage, error) {
	b.ExpandEquipFlags |= DefaultEquipSlotFlags
	b.customOwner = CustomOwnerFromState(state)

	// [ALIGN-20260930-DURABILITY] 落库前 clamp 耐久（见 SetDurabilityLimit 的说明）。
	// 先拷贝切片，避免就地改到调用方那份 Bag。
	b.Worn = append([]BagEquipment(nil), b.Worn...)
	b.Equipment = append([]BagEquipment(nil), b.Equipment...)
	if len(b.Special) > 0 {
		m := make(map[byte][]BagEquipment, len(b.Special))
		for space, rows := range b.Special {
			m[space] = append([]BagEquipment(nil), rows...)
		}
		b.Special = m
	}
	clampDurability(b.Worn)
	for i, item := range b.Worn {
		if item.CloneSource != nil && b.CloneAvatarLook(item) == 0 {
			b.Worn[i].CloneSource = nil
		}
	}
	clampDurability(b.Equipment)
	for _, rows := range b.Special {
		clampDurability(rows)
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(state, &fields); e != nil {
		return nil, e
	}
	if fields == nil {
		return nil, fmt.Errorf("character state is not an object")
	}
	v, e := json.Marshal(b)
	if e != nil {
		return nil, e
	}
	// Preserve future/private inventory fields during a lossless upgrade.
	// Known omitted fields still clear normally (e.g. weapon_skin=0).
	var existing map[string]json.RawMessage
	if old := fields["inventory"]; len(old) > 0 {
		if e = json.Unmarshal(old, &existing); e != nil {
			return nil, e
		}
	}
	if existing == nil {
		existing = map[string]json.RawMessage{}
	}
	typ := reflect.TypeOf(b)
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		key := strings.Split(f.Tag.Get("json"), ",")[0]
		if key == "" {
			key = f.Name
		}
		delete(existing, key)
	}
	var known map[string]json.RawMessage
	if e = json.Unmarshal(v, &known); e != nil {
		return nil, e
	}
	for key, value := range known {
		existing[key] = value
	}
	v, e = json.Marshal(existing)
	if e != nil {
		return nil, e
	}
	fields["inventory"] = v
	return json.Marshal(fields)
}
func (b Bag) Rows() [][protocol.CurrentItemRecordSize]byte {
	items := append([]BagItem(nil), b.Items...)
	sort.Slice(items, func(i, j int) bool { return items[i].Slot < items[j].Slot })
	rows := [][protocol.CurrentItemRecordSize]byte{
		protocol.OrdinaryItem(0, 0, b.Gold),
		protocol.OrdinaryItem(1, 1, b.Coin),
	}
	for _, i := range items {
		rows = append(rows, protocol.OrdinaryItem(i.Slot, i.Template, i.Amount, i.ExpireTime))
	}
	for _, i := range b.Equipment {
		rows = append(rows, EquipmentRow(i))
	}
	sort.Slice(rows, func(i, j int) bool {
		return uint16(rows[i][0])|uint16(rows[i][1])<<8 < uint16(rows[j][0])|uint16(rows[j][1])<<8
	})
	return rows
}

// RowAt returns the protocol row for one slot, matching the Rows() layout for
// that slot. It lets callers publish an incremental NOTI14 update so the
// client only marks the changed slot as newly obtained instead of flashing
// the whole bag's new-item highlight on every pickup.
func (b Bag) RowAt(slot uint16) ([protocol.CurrentItemRecordSize]byte, bool) {
	switch slot {
	case 0:
		return protocol.OrdinaryItem(0, 0, b.Gold), true
	case 1:
		return protocol.OrdinaryItem(1, 1, b.Coin), true
	}
	for _, i := range b.Items {
		if i.Slot == slot {
			return protocol.OrdinaryItem(i.Slot, i.Template, i.Amount, i.ExpireTime), true
		}
	}
	for _, e := range b.Equipment {
		if e.Slot == slot {
			return EquipmentRow(e), true
		}
	}
	return [protocol.CurrentItemRecordSize]byte{}, false
}

// Add updates the whole bag in the caller's character transaction. It does
// not silently spill, drop or partially grant a stack when the bag is full.
func (b Bag) Add(c catalog.LootCatalog, r BagRules, id, amount uint32, expireTime ...uint32) (Bag, uint16, error) {
	id = CanonicalMaterialTemplate(id)
	if amount == 0 {
		return b, 0, fmt.Errorf("invalid inventory award/source")
	}
	var exp uint32
	if len(expireTime) > 0 {
		exp = expireTime[0]
	}
	b.Items = append([]BagItem(nil), b.Items...)
	if id == 0 {
		if uint64(b.Gold)+uint64(amount) > math.MaxUint32 {
			return b, 0, fmt.Errorf("gold overflow")
		}
		b.Gold += amount
		return b, 0, nil
	}
	if id == 1 {
		if uint64(b.Coin)+uint64(amount) > math.MaxUint32 {
			return b, 0, fmt.Errorf("coin overflow")
		}
		b.Coin += amount
		return b, 1, nil
	}
	item, ok := c.Items[id]
	if !ok || item.Kind != "stackable" {
		return b, 0, fmt.Errorf("unsupported source item")
	}
	if c.HasRuntimeDetails() {
		if _, err := c.ItemScript(id); err != nil {
			return b, 0, err
		}
	}
	if IsPetConsumable(item.StackableType) {
		return b.addPetStack(r, id, amount, exp, item.StackLimit)
	}
	slots := stackableSlotRange(r, item.StackableType)
	limit := stackLimitFor(r, item.StackableType, item.StackLimit)
	if amount > limit {
		return b, 0, fmt.Errorf("award exceeds stack limit")
	}
	original := b
	occupied := map[uint16]bool{}
	for _, i := range b.Equipment {
		occupied[i.Slot] = true
	}
	for i, row := range b.Items {
		occupied[row.Slot] = true
		// 新发放的限时物品不能继承另一堆的非零期限（尤其是已过期的旧堆）。
		if exp != 0 && row.ExpireTime != 0 && row.ExpireTime != exp {
			continue
		}
		// 快捷栏上的同模板堆就是这堆本身（next79 2026-10-03）：发放必须并进
		// 它，否则段内另起一叠、客户端陷入 findItemSlot "multiple slot issues"
		// 死循环。belt 行作合并目标与其余守卫（期限、上限）完全同规则。
		if row.Template == id && (r.Quick(row.Slot) || row.Slot >= slots[0] && row.Slot <= slots[1]) && row.Amount < limit {
			added := min(amount, limit-row.Amount)
			b.Items[i].Amount += added
			amount -= added
			if exp != 0 && b.Items[i].ExpireTime == 0 {
				b.Items[i].ExpireTime = exp
			}
			if amount == 0 {
				return b, row.Slot, nil
			}
		}
	}
	for n := uint32(slots[0]); n <= uint32(slots[1]); n++ {
		slot := uint16(n)
		if !occupied[slot] {
			b.Items = append(b.Items, BagItem{Slot: slot, Template: id, Amount: amount, ExpireTime: exp})
			return b, slot, nil
		}
	}
	return original, 0, ErrBagFull
}

// WornBaseItems filters b.Worn down to at most one item per slot (0..47),
// preferring Group 0 (Clone or base equipment) over Group 1 (Appearance).
// This is used for NOTI 13/14 packets which require unique slot entries.
func (b Bag) WornBaseItems() []BagEquipment {
	bySlot := make(map[uint16]BagEquipment)
	for _, item := range b.Worn {
		if item.Group == 1 {
			bySlot[item.Slot] = item
		}
	}
	for _, item := range b.Worn {
		if item.Group == 0 {
			bySlot[item.Slot] = item
		}
	}
	res := make([]BagEquipment, 0, len(bySlot))
	for _, item := range bySlot {
		res = append(res, item)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Slot < res[j].Slot })
	return res
}
