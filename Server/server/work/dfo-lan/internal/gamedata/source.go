// Package gamedata selects the source of static game catalogs. It never opens
// storage or rewrites source versions in player saves.
package gamedata

import (
	"dfolan/internal/adventure"
	"dfolan/internal/adventurecollection"
	"dfolan/internal/cashshop"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/character"
	"dfolan/internal/expertjob"
	"dfolan/internal/inventory"
	"dfolan/internal/loot"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

type Mode string

const (
	JSON            Mode  = "json"
	PVF             Mode  = "pvf"
	DefaultMaxBytes int64 = 1024 * 1024 * 1024
)

type Options struct {
	Mode        Mode
	ArchivePath string
	// ScriptDir 指向 unpack-script 导出的 `script/` 文本源目录。
	// 服务端运行路径现在只读它；ArchivePath 仅保留给离线验证工具当"标准答案"。
	ScriptDir string
	// ExpectedChecksum 为空 = 自动派生：信任内层归档自身算出的 SHA256。
	// 非空 = 显式校验（发布 / 审计场景钉死某一版）。
	// 为什么允许为空：内层 PVF 是本地按需生成的产物（见 internal/launcher/innerpvf.go），
	// 手写常量会与文件脱钩 —— 自愈更新了文件、常量没更新就启动失败（next142 的事故）。
	// 自动派生不额外读一遍归档：OpenReadOnly完整流式计算一次SHA256并复用它。
	ExpectedChecksum string
	// TrustedChecksum lets a caller reuse an already verified full archive
	// hash; normal callers leave it empty and derive it from the held file.
	TrustedChecksum string
	MaxBytes        int64
	// Empty or "-" disables derived files. The archive is verified even on hits.
	DerivedCacheDir string
}

// openRuntimeSource 打开服务端运行路径的唯一数据源。
//
// 2026-10-17 用户裁定：**客户端与服务端共通直读同一份 Script.pvf**。服务端不再
// 直读 script/ 文本树；script/ 只作为 AI 编辑面，由启动器在拉起服务端之前同步进
// Script.pvf。运行时只有 PVF 一个真源，因此两端看到的数据必然一致，解析缓存的身份
// 也天然是同一个归档哈希。
//
// 剥壳发生在读取层（outerArchiveReader：每 10 MiB 只有前 10 KiB 受 AES 保护，按需
// 就地解密），不会落第二份内层文件，也不改写客户端 Script.pvf。
//
// 归档不可用时直接报错，不回退 script/：静默回退会让服务端跑在与客户端不同的数据上，
// 这正是本次改造要消除的状态。
func openRuntimeSource(inputs CatalogInputs) (*Source, error) {
	if archive := strings.TrimSpace(inputs.ArchivePath); archive != "" {
		src, err := Open(Options{
			Mode:            PVF,
			ArchivePath:     archive,
			DerivedCacheDir: inputs.DerivedCacheDir,
		})
		if err != nil {
			return nil, fmt.Errorf("open client Script.pvf %s: %w", archive, err)
		}
		return src, nil
	}
	// 没有归档路径的调用方（离线工具、测试）仍可显式给 script/ 目录。
	return OpenScripts(inputs.ScriptDir, inputs.DerivedCacheDir)
}

// OpenScripts 打开 `script/` 文本源目录——服务端运行路径的唯一数据源。
//
// 与二进制路径一样，返回的 Source 以 Mode=PVF 记录"原生内容可用"，因此
// `s.mode != PVF` 的既有守卫全部照常通过；差别只在 s.archive 是 *pvf.ScriptSource。
func OpenScripts(scriptDir, derivedCacheDir string) (*Source, error) {
	dir := strings.TrimSpace(scriptDir)
	if dir == "" {
		return nil, fmt.Errorf("script source requires an explicit script directory")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	a, err := pvf.OpenScripts(abs)
	if err != nil {
		return nil, fmt.Errorf("open script source: %w", err)
	}
	return &Source{mode: PVF, archive: a, cacheDir: derivedCacheDir}, nil
}

// Source owns one read-only archive shared by sequential catalog imports.
type Source struct {
	mode       Mode
	archive    pvf.Reader
	cacheDir   string
	cacheStats derivedCacheCounters
	cacheFiles map[string]bool
}

func (s *Source) VisitItemDisplay(index catalog.ItemIndex, visit func(catalog.ItemDisplay) error) error {
	return catalog.VisitItemDisplay(s.archive, index, visit)
}

func (s *Source) ItemShops(policy catalog.ItemShopSourcePolicy) (catalog.NativeItemShops, error) {
	return catalog.ImportItemShops(s.archive, policy)
}

func (s *Source) Boxes(index catalog.ItemIndex, policy inventory.BoxSourcePolicy) (*inventory.BoxCatalog, error) {
	return inventory.ImportBoxes(s.archive, index, policy)
}

func (s *Source) AvatarDisjoint(index catalog.ItemIndex) (*inventory.AvatarDisjointRules, error) {
	return inventory.ImportAvatarDisjointRules(s.archive, index)
}

func (s *Source) DisjointRules(index catalog.ItemIndex) (*catalog.DisjointRules, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("equipment disjoint rules require native PVF")
	}
	rules, err := catalog.ImportDisjointRules(s.archive)
	if err != nil {
		return nil, err
	}
	if err = catalog.ValidateDisjointReferences(rules, index); err != nil {
		return nil, err
	}
	return rules, nil
}

func (s *Source) EmblemInlay(index catalog.ItemIndex) (*inventory.EmblemInlayRules, error) {
	return inventory.ImportEmblemInlayRules(s.archive, index)
}

func (s *Source) AvatarSockets(index catalog.ItemIndex) (*inventory.AvatarSocketRules, error) {
	return inventory.ImportAvatarSocketRules(s.archive, index)
}

func (s *Source) AvatarRecast(index catalog.ItemIndex) (*inventory.AvatarRecastRules, error) {
	return inventory.ImportAvatarRecastRules(s.archive, index)
}

func (s *Source) EmblemCompound(index catalog.ItemIndex) (*inventory.EmblemCompoundRules, error) {
	return inventory.ImportEmblemCompoundRules(s.archive, index)
}

func (s *Source) CashShop() (cashshop.PilotConfig, error) {
	return cashshop.ImportPilot(s.archive)
}

func (s *Source) Adventure(index catalog.ItemIndex) (*adventure.Rules, error) {
	return adventure.ImportRules(s.archive, index)
}

func (s *Source) RecommendedDungeons() (*adventure.RecommendedRules, error) {
	return adventure.ImportRecommendedRules(s.archive)
}

func (s *Source) Season(index catalog.ItemIndex) (*adventure.SeasonRules, error) {
	return cachedProjection(s, "season", itemIndexIdentity(index), func() (*adventure.SeasonRules, error) { return adventure.ImportSeasonRules(s.archive, index) }, func(r *adventure.SeasonRules) (*adventure.SeasonRules, error) {
		if r == nil || r.SourceChecksum != s.Snapshot().Checksum {
			return nil, fmt.Errorf("season cache source mismatch")
		}
		return adventure.NewSeasonRules(*r)
	})
}

func (s *Source) OdysseyJournalRoutes() (*catalog.OdysseyJournalRoutes, error) {
	return catalog.ImportOdysseyJournalRoutes(s.archive)
}

func (s *Source) RosterBackgrounds(index catalog.ItemIndex) (*character.RosterBackgroundTicketCatalog, error) {
	return cachedProjection(s, "roster", itemIndexIdentity(index), func() (*character.RosterBackgroundTicketCatalog, error) {
		return character.ImportRosterBackgroundTickets(s.archive, index)
	}, func(r *character.RosterBackgroundTicketCatalog) (*character.RosterBackgroundTicketCatalog, error) {
		if r == nil || r.Source != s.Snapshot().Checksum {
			return nil, fmt.Errorf("background cache source mismatch")
		}
		return character.NewRosterBackgroundTicketCatalog(*r)
	})
}

func (s *Source) Fame(index catalog.ItemIndex) (*character.FameRules, error) {
	return character.ImportFameRules(s.archive, index)
}

// ChronologyGroups 直读 n_quest/chronology/chronology.cos 的 [group] [index]
// 注册表；NOTI2309 登录推送以它为准，不存在 JSON 回落源。
func (s *Source) ChronologyGroups() ([]uint32, error) {
	return catalog.NativeChronologyGroups(s.archive)
}

// AchievementBook 直读 etc/achievements/*.cos 三张成就书表（CMD1983/1984 与
// NOTI2168 A-section 的唯一内容源）；不存在 JSON 回落源。
func (s *Source) AchievementBook() (*catalog.AchievementBook, error) {
	return catalog.NativeAchievementBook(s.archive)
}

// MonsterCollection 直读 monstercollection/ 五张 .cos（CMD2023/2024 与
// NOTI2200-2204 的唯一内容源）；不存在 JSON 回落源。
func (s *Source) MonsterCollection() (*catalog.MonsterCollection, error) {
	return catalog.NativeMonsterCollection(s.archive)
}

func (s *Source) AdventureCollection() (*adventurecollection.Catalog, error) {
	return adventurecollection.ImportCatalog(s.archive)
}

// ExpertJob ֱ�� enchanter.exj ����������.stk ��������.stk��
// CMD593 ����ħ�����Ψһ����Դ���������� JSON ����Դ��
func (s *Source) ExpertJob(index catalog.ItemIndex) (*expertjob.Catalog, error) {
	return expertjob.NativeCatalog(s.archive, index)
}

func (s *Source) Lottery(index catalog.ItemIndex, policy catalog.LotteryPolicy) (catalog.LotteryTables, error) {
	return catalog.ImportLotteryTables(s.archive, index, policy)
}

func (s *Source) DiscoverLottery(index catalog.ItemIndex) (catalog.LotteryTables, catalog.LotteryScope, error) {
	return catalog.DiscoverLotteryTables(s.archive, index)
}

func (s *Source) SelectionBoxes(index catalog.ItemIndex, policy catalog.SelectionBoxPolicy) (*catalog.SelectionBoxes, error) {
	return catalog.ImportSelectionBoxes(s.archive, index, policy)
}

func (s *Source) AuditSelectionScope(index catalog.ItemIndex, issueLimit int) (catalog.SelectionScopeAudit, error) {
	return catalog.AuditSelectionScope(s.archive, index, issueLimit)
}

func (s *Source) TerminalScenes(d catalog.DungeonCatalog, q catalog.QuestCatalog) (catalog.TerminalSceneOverlay, error) {
	return cachedProjection(s, "terminal", struct {
		D catalog.DungeonCatalog
		Q catalog.QuestCatalog
	}{stableDungeonInput(d), stableQuestInput(q)}, func() (catalog.TerminalSceneOverlay, error) { return catalog.ImportTerminalScenes(s.archive, d, q) }, func(r catalog.TerminalSceneOverlay) (catalog.TerminalSceneOverlay, error) {
		copy := d
		if err := catalog.ApplyTerminalScenes(&copy, r); err != nil {
			return r, err
		}
		r.Source.Checksum = s.Snapshot().Checksum
		return r, nil
	})
}

func (s *Source) TournamentQuestMaps(d catalog.DungeonCatalog) (catalog.SourceMapOverlay, error) {
	return catalog.ImportTournamentQuestMaps(s.archive, d)
}

func Open(options Options) (*Source, error) {
	if options.Mode == "" {
		options.Mode = JSON
	}
	if options.Mode != JSON && options.Mode != PVF {
		return nil, fmt.Errorf("unknown catalog source %q; expected json or pvf", options.Mode)
	}
	s := &Source{mode: options.Mode, cacheDir: options.DerivedCacheDir}
	if options.Mode == JSON {
		return s, nil
	}
	if strings.TrimSpace(options.ArchivePath) == "" {
		return nil, fmt.Errorf("PVF source requires an explicit inner archive path")
	}
	// 空 ExpectedChecksum = 自动派生（见 Options 注释）。显式给出时必须是一个
	// 合法的 32 字节 SHA256，避免把拼错的常量静默当作"没给"。
	expected := strings.ToLower(strings.TrimSpace(options.ExpectedChecksum))
	if expected != "" {
		decoded, err := hex.DecodeString(expected)
		if err != nil || len(decoded) != 32 {
			return nil, fmt.Errorf("PVF source requires the expected SHA256 of the inner archive")
		}
	}
	path, err := filepath.Abs(options.ArchivePath)
	if err != nil {
		return nil, err
	}
	if options.MaxBytes == 0 {
		options.MaxBytes = DefaultMaxBytes
	}
	parser := ""
	if options.DerivedCacheDir != "" && options.DerivedCacheDir != "-" {
		parser, err = derivedParserIdentity()
		if err != nil {
			log.Printf("PVF metadata cache unavailable; native parse: %v", err)
		}
	}
	a, err := pvf.OpenReadOnlyCached(pvf.Options{Path: path, MaxBytes: options.MaxBytes, TrustedChecksum: options.TrustedChecksum}, expected, options.DerivedCacheDir, parser)
	if err != nil {
		return nil, fmt.Errorf("open inner PVF: %w", err)
	}
	s.archive = a
	return s, nil
}

func (s *Source) Close() error {
	if s == nil || s.archive == nil {
		return nil
	}
	return s.archive.Close()
}

func (s *Source) CompactRuntimeStrings() error {
	if s == nil || s.archive == nil {
		return nil
	}
	if err := s.archive.CompactRuntimeStrings(); err != nil {
		return err
	}
	s.pruneDerivedCaches()
	return nil
}

func (s *Source) EnableRuntimeDetails(q *catalog.QuestCatalog, l *character.LearningCatalog, items *catalog.LootCatalog, index *catalog.ItemIndex) (err error) {
	defer func() {
		if err != nil {
			if q != nil {
				q.Close()
			}
			if l != nil {
				l.Close()
			}
			if items != nil {
				items.CloseDetails()
			}
		}
	}()
	if q != nil {
		if err := q.EnableRuntimeDetails(s.archive); err != nil {
			return err
		}
	}
	if l != nil {
		if err := l.EnableRuntimeDetails(s.archive); err != nil {
			return err
		}
	}
	if items != nil && index != nil {
		if err := items.EnableRuntimeDetails(s.archive, *index); err != nil {
			return err
		}
		if err := items.EnableMonsterItemDetails(s.archive); err != nil {
			return err
		}
		if err := items.EnableWorldDrop(s.archive); err != nil {
			return err
		}
	}
	return nil
}

func (s *Source) Snapshot() pvf.ArchiveSnapshot {
	if s.archive == nil {
		return pvf.ArchiveSnapshot{}
	}
	return s.archive.Snapshot()
}

// ReleaseReadCaches may be called between import stages. Imported catalogs own
// their decoded values; clearing temporary reads does not alter those catalogs.
func (s *Source) ReleaseReadCaches() {
	if s.archive != nil {
		s.archive.ReleaseReadCaches()
	}
}

func (s *Source) Characters(path string) (catalog.Characters, error) {
	if s.mode != PVF {
		return catalog.Characters{}, nativeContentRequired("characters")
	}
	return catalog.ImportCharacters(s.archive)
}

func (s *Source) World(path string) (catalog.WorldCatalog, error) {
	if s.mode != PVF {
		return catalog.WorldCatalog{}, fmt.Errorf("world requires native PVF")
	}
	w, err := catalog.ImportWorldRuntime(s.archive)
	if err != nil {
		return w, err
	}
	w.Favor, err = catalog.ImportNPCFavorRules(s.archive)
	return w, err
}

func (s *Source) Quests(path string) (catalog.QuestCatalog, error) {
	if s.mode != PVF {
		return catalog.QuestCatalog{}, fmt.Errorf("quests require native PVF")
	}
	return catalog.ImportQuests(s.archive)
}

func (s *Source) Progression(path string) (catalog.Progression, error) {
	if s.mode != PVF {
		return catalog.Progression{}, nativeContentRequired("progression")
	}
	return catalog.ImportProgression(s.archive)
}

// MaxLevelReward reads etc/titlebook.etc's [maxlevel reward], the source's own
// definition of what every character receives on reaching the level cap.
func (s *Source) MaxLevelReward(index catalog.ItemIndex) (*catalog.MaxLevelReward, error) {
	return catalog.ImportMaxLevelReward(s.archive, index)
}

func (s *Source) ItemIndex(path string) (catalog.ItemIndex, error) {
	if s.mode != PVF {
		return catalog.ItemIndex{}, fmt.Errorf("item index requires native PVF")
	}
	return catalog.ImportItemIndex(s.archive)
}

func (s *Source) ItemBasics(options catalog.ItemBasicOptions) (catalog.ItemBasics, error) {
	if s.mode != PVF {
		return catalog.ItemBasics{}, fmt.Errorf("joint item import requires PVF")
	}
	return catalog.ImportItemBasics(s.archive, options)
}

type JointItemCatalogs struct {
	Basics       catalog.ItemBasics
	Enhancements *inventory.EnhancementCatalog
	Fame         *character.FameRules
}

// ItemCatalogs streams common script bytes into selected domain consumers.
// It publishes nothing globally and returns no partial catalog on failure.
func (s *Source) ItemCatalogs(options catalog.ItemBasicOptions, enhancements bool, policyPath string, fame bool) (JointItemCatalogs, error) {
	return s.cachedItemCatalogs(options, enhancements, policyPath, fame)
}

func (s *Source) importItemCatalogs(options catalog.ItemBasicOptions, enhancements bool, policyPath string, fame bool) (JointItemCatalogs, error) {
	var out JointItemCatalogs
	if s.mode != PVF {
		return out, fmt.Errorf("joint item import requires PVF")
	}
	var enhancementImport *inventory.EnhancementItemImport
	var fameImport *character.FameItemImport
	var err error
	if enhancements {
		enhancementImport, err = inventory.NewEnhancementItemImport(s.archive, policyPath)
		if err != nil {
			return out, err
		}
		options.Consumers = append(options.Consumers, enhancementImport.Consume)
	}
	if fame {
		fameImport, err = character.NewFameItemImport(s.archive)
		if err != nil {
			return out, err
		}
		options.Consumers = append(options.Consumers, fameImport.Consume)
	}
	out.Basics, err = s.ItemBasics(options)
	if err != nil {
		return JointItemCatalogs{}, err
	}
	if enhancementImport != nil {
		out.Enhancements, err = enhancementImport.Finish(out.Basics.Index)
		if err != nil {
			return JointItemCatalogs{}, err
		}
	}
	if fameImport != nil {
		out.Fame, err = fameImport.Finish()
		if err != nil {
			return JointItemCatalogs{}, err
		}
	}
	return out, nil
}

func (s *Source) Equipment(index catalog.ItemIndex) (*inventory.FullEquipmentCatalog, error) {
	if s.mode != PVF {
		return nil, fmt.Errorf("lazy PVF equipment requires a PVF source")
	}
	p, err := cachedProjection(s, "equipment", itemIndexIdentity(index), func() (inventory.PVFEquipmentProjection, error) {
		return inventory.ProjectPVFEquipment(s.archive, index)
	}, func(p inventory.PVFEquipmentProjection) (inventory.PVFEquipmentProjection, error) {
		return p, inventory.ValidatePVFEquipmentProjection(s.archive, p)
	})
	if err != nil {
		return nil, err
	}
	return inventory.RestorePVFEquipment(s.archive, p)
}

func (s *Source) Learning(c catalog.Characters) (*character.LearningCatalog, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("learning import requires PVF")
	}
	return character.ImportLearningCatalog(s.archive, c)
}

func (s *Source) ShopPrices(index catalog.ItemIndex) (*catalog.ShopPrices, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("price import requires PVF")
	}
	return catalog.ImportShopPrices(s.archive, index)
}

func (s *Source) ItemMaterials(index catalog.ItemIndex) (*catalog.ItemMaterials, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("material import requires PVF")
	}
	return catalog.ImportItemMaterials(s.archive, index)
}

func (s *Source) Boosters(index catalog.ItemIndex) (map[uint32]catalog.BoosterDefinition, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("booster import requires PVF")
	}
	return catalog.ImportBoosters(s.archive, index)
}

func (s *Source) ItemPeriods() (catalog.ItemPeriodCatalog, error) {
	if s.archive == nil {
		return catalog.ItemPeriodCatalog{}, fmt.Errorf("item periods import requires PVF")
	}
	return catalog.ImportItemPeriods(s.archive)
}

func (s *Source) SkinStorage() (catalog.SkinStorageCatalog, error) {
	if s.archive == nil {
		return catalog.SkinStorageCatalog{}, fmt.Errorf("skin storage import requires PVF")
	}
	return catalog.ImportSkinStorage(s.archive)
}

func (s *Source) EquipmentJournal() (catalog.EquipmentJournalRules, error) {
	if s.archive == nil {
		return catalog.EquipmentJournalRules{}, fmt.Errorf("journal import requires PVF")
	}
	return catalog.ImportEquipmentJournalRules(s.archive)
}

func (s *Source) EquipmentCreateCost() (catalog.EquipmentCreateCost, error) {
	if s.archive == nil {
		return catalog.EquipmentCreateCost{}, fmt.Errorf("create cost import requires PVF")
	}
	return catalog.ImportEquipmentCreateCost(s.archive)
}

// EquipmentTransformSystem 直读装备/融合/晶体三条变换链的费用与返还表。
//
// 源 = etc/115lvability/equipmenttransformsystem.cos，不经过任何导出 JSON。
// 装备变换（CMD2259 action=1）与晶体/誓约变换（CMD2381）共用这一份表：
// 前者取 `[need materials]`/`[refund materials]`，后者取
// `[need primer materials]`/`[refund primer materials]`。
func (s *Source) EquipmentTransformSystem() (catalog.EquipmentTransformSystem, error) {
	if s.archive == nil {
		return catalog.EquipmentTransformSystem{}, fmt.Errorf("equipment transform system import requires PVF")
	}
	return catalog.ImportEquipmentTransformSystem(s.archive)
}

// PointRules 直读逐件「套装积分 / 誓约积分」表（2026-10-04）。
//
// 源 = etc/115lvability/setpointinfo.cos 与 etc/115lvability2/oathpointinfo.cos（两份 UTF-16 文本），
// 不经过任何导出 JSON。客户端只用这两张表做逐件明细，**角色总分由服务端算并推 NOTI2634** ——
// 见 docs/protocol/oath-set-points-20261004.md。
func (s *Source) PointRules() (catalog.PointRules, error) {
	if s.archive == nil {
		return catalog.PointRules{}, fmt.Errorf("point rules import requires PVF")
	}
	return catalog.ImportPointRules(s.archive)
}

// EquipmentAwakening 直读装备调适规则（CMD2258）。
// 源 = etc/115lvability/equipmentawakeningoptionsystem.cos，不经过任何导出 JSON。
func (s *Source) EquipmentAwakening() (*catalog.EquipmentAwakeningRules, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("equipment awakening import requires PVF")
	}
	rules, err := catalog.ImportEquipmentAwakeningRules(s.archive)
	if err != nil {
		return nil, err
	}
	return &rules, nil
}

// EquipmentAwakeningOptions 直读调适选项索引表（`[equipment awakening option]` 的 ID → 加成表）。
func (s *Source) EquipmentAwakeningOptions() (*catalog.EquipmentAwakeningOptions, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("equipment awakening options import requires PVF")
	}
	options, err := catalog.ImportEquipmentAwakeningOptions(s.archive)
	if err != nil {
		return nil, err
	}
	return &options, nil
}

// SoleEquipment 直读秘宝精度提升规则（CMD2288）。
// 源 = etc/115lvability/soleequipmentsystem.cos，不经过任何导出 JSON。
func (s *Source) SoleEquipment() (*catalog.SoleEquipmentRules, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("sole equipment import requires PVF")
	}
	rules, err := catalog.ImportSoleEquipmentRules(s.archive)
	if err != nil {
		return nil, err
	}
	return &rules, nil
}

func (s *Source) Tutorials() (catalog.TutorialCatalog, error) {
	if s.archive == nil {
		return catalog.TutorialCatalog{}, fmt.Errorf("tutorial import requires PVF")
	}
	return catalog.ImportTutorials(s.archive)
}

func (s *Source) Enhancements(index catalog.ItemIndex, policyPath string) (*inventory.EnhancementCatalog, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("enhancement import requires PVF")
	}
	return inventory.ImportEnhancements(s.archive, index, policyPath)
}

func (s *Source) RandomOptions() (inventory.RandomOptionData, error) {
	if s.archive == nil {
		return inventory.RandomOptionData{}, fmt.Errorf("random options require PVF")
	}
	return inventory.ImportRandomOptionData(s.archive)
}

func (s *Source) KnightShields(index catalog.ItemIndex, jobs catalog.Characters, rules inventory.WearRules) (*inventory.KnightShields, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("knight shields require PVF")
	}
	return inventory.ImportKnightShields(s.archive, index, jobs, rules)
}

func (s *Source) OathGrades() (*inventory.OathGradeTable, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("oath grades require PVF")
	}
	return inventory.ImportOathGrades(s.archive)
}

func (s *Source) VaultRules(policyPath string) (inventory.VaultRules, error) {
	if s.archive == nil {
		return inventory.VaultRules{}, fmt.Errorf("vault rules require PVF")
	}
	return inventory.ImportVaultRules(s.archive, policyPath)
}

func (s *Source) Loot(maximumGrade uint32) (catalog.LootCatalog, error) {
	if s.archive == nil {
		return catalog.LootCatalog{}, fmt.Errorf("loot requires PVF")
	}
	return cachedProjection(s, "loot", maximumGrade, func() (catalog.LootCatalog, error) {
		direct, err := catalog.ImportLoot(s.archive, maximumGrade)
		if err != nil {
			return direct, err
		}
		return catalog.ValidateLoot(direct)
	}, func(r catalog.LootCatalog) (catalog.LootCatalog, error) {
		if r.Source.Checksum != s.Snapshot().Checksum || r.MaximumGrade != maximumGrade {
			return r, fmt.Errorf("loot cache source mismatch")
		}
		r.Source = s.Snapshot()
		// ValidateLoot appends diagnostics; keep serialized diagnostics unchanged.
		checked := r
		checked.Skipped = append([]string(nil), r.Skipped...)
		_, err := catalog.ValidateLoot(checked)
		return r, err
	})
}

func (s *Source) EquipmentSelection(index catalog.ItemIndex, quests catalog.QuestCatalog, policy inventory.DropPolicy) (*inventory.EquipmentCatalog, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("equipment selection requires PVF")
	}
	selection, err := inventory.ImportEquipmentSelection(s.archive, index, quests, policy)
	if err != nil {
		return nil, err
	}
	selection.OrdinaryPool, err = cachedProjection(s, "ordinary-equipment", struct {
		Index    string
		Excluded []uint32
		Trade    bool
	}{itemIndexIdentity(index), policy.ExcludedLootIDs, os.Getenv("DFO_ALLOW_TRADE_EQUIPMENT") == "1"}, func() ([]inventory.EquipmentDrop, error) {
		return inventory.ImportOrdinaryDropPool(s.archive, index, policy.ExcludedLootIDs)
	}, func(pool []inventory.EquipmentDrop) ([]inventory.EquipmentDrop, error) {
		for _, row := range pool {
			item, ok := index.Items[row.ID]
			if !ok || item.Kind != "equipment" || row.Weight == 0 || row.Grade <= 0 || row.Rarity < 0 || row.Rarity > 2 {
				return nil, fmt.Errorf("invalid ordinary equipment cache")
			}
		}
		return pool, nil
	})
	if err != nil {
		return nil, err
	}
	selection.HellPartyPool, err = cachedProjection(s, "hell-party-equipment", struct {
		Index    string
		Excluded []uint32
	}{itemIndexIdentity(index), policy.ExcludedLootIDs}, func() ([]inventory.EquipmentDrop, error) {
		return inventory.ImportHellPartyDropPool(s.archive, index, policy.ExcludedLootIDs)
	}, func(pool []inventory.EquipmentDrop) ([]inventory.EquipmentDrop, error) {
		for i, row := range pool {
			item, known := index.Items[row.ID]
			if !known || item.Kind != "equipment" || row.Weight == 0 || row.Grade < 1 || row.Rarity < 0 || row.Rarity > 8 || i > 0 && pool[i-1].ID >= row.ID {
				return nil, fmt.Errorf("invalid Hell equipment cache")
			}
		}
		return pool, nil
	})
	return selection, err
}

func (s *Source) Town(town, area uint32) (catalog.TownArea, error) {
	if s.archive == nil {
		return catalog.TownArea{}, fmt.Errorf("town import requires PVF")
	}
	return catalog.ImportTownArea(s.archive, town, area)
}

func (s *Source) FullDungeons(world catalog.WorldCatalog, excluded []uint32) (catalog.DungeonCatalog, error) {
	if s.archive == nil {
		return catalog.DungeonCatalog{}, fmt.Errorf("dungeon import requires PVF")
	}
	return catalog.ImportFullDungeons(s.archive, world, excluded)
}

func (s *Source) RuntimeFullDungeons(world catalog.WorldCatalog, excluded []uint32) (catalog.DungeonCatalog, error) {
	if s.archive == nil {
		return catalog.DungeonCatalog{}, fmt.Errorf("dungeon import requires PVF")
	}
	return cachedProjection(s, "dungeons", struct {
		World    catalog.WorldCatalog
		Excluded []uint32
	}{stableWorldInput(world), excluded}, func() (catalog.DungeonCatalog, error) {
		return catalog.ImportRuntimeFullDungeons(s.archive, world, excluded)
	}, func(r catalog.DungeonCatalog) (catalog.DungeonCatalog, error) {
		if r.Source.Checksum != s.Snapshot().Checksum {
			return r, fmt.Errorf("dungeon cache source mismatch")
		}
		r.Source = s.Snapshot()
		return catalog.RestoreRuntimeDungeons(s.archive, r)
	})
}

func (s *Source) Dungeons(ids []uint32) (catalog.DungeonCatalog, error) {
	if s.archive == nil {
		return catalog.DungeonCatalog{}, fmt.Errorf("dungeon import requires PVF")
	}
	c, err := catalog.ImportDungeons(s.archive, ids)
	if err != nil {
		return c, err
	}
	return catalog.ValidateDungeons(c)
}

func (s *Source) TowerGrief() (catalog.TowerGriefOverlay, error) {
	if s.archive == nil {
		return catalog.TowerGriefOverlay{}, fmt.Errorf("tower import requires PVF")
	}
	return catalog.ImportTowerGriefOverlay(s.archive)
}

func (s *Source) TowerDazzlement() (catalog.DazzlementOverlay, error) {
	if s.archive == nil {
		return catalog.DazzlementOverlay{}, fmt.Errorf("tower import requires PVF")
	}
	return catalog.ImportDazzlementOverlay(s.archive)
}

func (s *Source) HellPartyMaps(c catalog.DungeonCatalog) (catalog.SourceMapOverlay, []uint32, error) {
	if s.archive == nil {
		return catalog.SourceMapOverlay{}, nil, fmt.Errorf("Hell Party maps require PVF")
	}
	return catalog.ImportHellPartyMaps(s.archive, c)
}

func (s *Source) HellPartyRules() (*catalog.HellPartyRules, error) {
	return catalog.ImportHellPartyRules(s.archive)
}

func (s *Source) Apocalypse() (*catalog.ApocalypseCatalog, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("apocalypse import requires PVF")
	}
	return catalog.ImportApocalypse(s.archive)
}

// BakalRaid reads contents/2022/bakalraid/etc/bakal.etc: the raid's rules truth
// source (waiting room, anger engine, settlement timers, bidding weights).
func (s *Source) BakalRaid() (*catalog.BakalRaidRules, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("bakal raid import requires PVF")
	}
	return catalog.ImportBakalRaid(s.archive)
}

// Attunement 的副本范围由源决定：etc/rewardboostinfo/**.ctp 各自声明 [dungeon index]。
// 不再接受外部清单（单一内容真源铁律，server/AGENTS.md §0）。
func (s *Source) Attunement() (*loot.AttunementRewards, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("attunement import requires PVF")
	}
	return loot.ImportAttunementRewards(s.archive)
}

func (s *Source) OdysseyGrowth(index catalog.ItemIndex) (*catalog.OdysseyGrowth, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("Odyssey requires PVF")
	}
	return catalog.ImportOdysseyGrowth(s.archive, index)
}
func (s *Source) OdysseyChapters() (*catalog.OdysseyChapters, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("Odyssey requires PVF")
	}
	return catalog.ImportOdysseyChapters(s.archive)
}
func (s *Source) OdysseyWeapons(index catalog.ItemIndex) (catalog.OdysseyWeaponChoices, error) {
	if s.archive == nil {
		return catalog.OdysseyWeaponChoices{}, fmt.Errorf("Odyssey requires PVF")
	}
	return catalog.ImportOdysseyWeaponChoices(s.archive, index)
}
func (s *Source) OdysseyCurrency(index catalog.ItemIndex, policy loot.OdysseyCurrencyPolicy) (*loot.OdysseyCurrency, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("Odyssey requires PVF")
	}
	return loot.ImportOdysseyCurrency(s.archive, index, policy)
}

func (s *Source) ClearCube(index catalog.ItemIndex) (catalog.LootItem, error) {
	if s.archive == nil {
		return catalog.LootItem{}, fmt.Errorf("clear cube requires PVF")
	}
	return catalog.ImportClearCube(s.archive, index)
}

func (s *Source) BlackPurgatory(index catalog.ItemIndex, policy loot.BlackPurgatoryPolicy) (*loot.BlackPurgatoryRewards, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("Black Purgatory requires PVF")
	}
	return loot.ReadBlackPurgatoryRewards(s.archive, index, policy)
}

func (s *Source) BleedingMine(index catalog.ItemIndex, policy loot.BleedingMinePolicy) (*loot.BleedingMineRewards, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("mine requires PVF")
	}
	return loot.ImportBleedingMineRewards(s.archive, index, policy)
}

func (s *Source) ScriptWarpRoutes(d catalog.DungeonCatalog, p catalog.ScriptWarpPolicy) ([]catalog.ScriptWarpRoute, error) {
	return cachedProjection(s, "warps", struct {
		D catalog.DungeonCatalog
		P catalog.ScriptWarpPolicy
	}{stableDungeonInput(d), p}, func() ([]catalog.ScriptWarpRoute, error) { return catalog.ImportScriptWarpRoutes(s.archive, d, p) }, func(r []catalog.ScriptWarpRoute) ([]catalog.ScriptWarpRoute, error) {
		if len(r) != len(p.Routes) {
			return nil, fmt.Errorf("warp cache count mismatch")
		}
		for _, route := range r {
			if route.Source != s.Snapshot().Checksum || route.DungeonSHA256 != d.Dungeons[route.Dungeon].Script.SHA256 || route.MapSHA256 != d.Maps[route.From].SHA256 || len(route.ActionSHA256) != 64 {
				return nil, fmt.Errorf("warp cache source mismatch")
			}
		}
		return r, nil
	})
}

func (s *Source) LayerRevisits(d catalog.DungeonCatalog, p catalog.LayerRevisitPolicy) (catalog.LayerRevisitOverlay, error) {
	return catalog.ImportLayerRevisits(s.archive, d, p)
}

// ChannelDirectory 直读频道属性（etc/clientchannelinfo.etc + etc/channelslotinfo.etc）。
//
// 频道目录原先整份放在 configs/channel.local34.json 里；现在规则层一律以 PVF 为准，
// 配置只声明"发布哪些频道、叫什么名"（见 internal/channelrefresh 的 Resolve）。
func (s *Source) ChannelDirectory() (*catalog.ChannelDirectory, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("channel directory import requires PVF")
	}
	dir, err := catalog.ImportChannelDirectory(s.archive)
	if err != nil {
		return nil, err
	}
	return &dir, nil
}

// ChannelInfo 直读普通频道目录（etc/channel_info.etc）：
// 每条频道行的 ID / Type / Area / 11 个 SourceValues，以及 [dungeon] 区域表。
func (s *Source) ChannelInfo() (*catalog.ChannelInfo, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("channel info import requires PVF")
	}
	info, err := catalog.ImportChannelInfo(s.archive)
	if err != nil {
		return nil, err
	}
	return &info, nil
}

// TownArea 直读指定 (城镇, 区域) 的城镇：来源是 list/town.lst + 该城镇的 .twn
// 与它引用的 .map（可行走矩形从 map 里取）。特殊频道各有自己的城镇，靠这个入口
// 按 clientchannelinfo 的 [seriaRoomTown] 读出来，不需要任何导出 JSON。
func (s *Source) TownArea(townID, areaID uint32) (*catalog.TownArea, error) {
	if s.archive == nil {
		return nil, fmt.Errorf("town area import requires PVF")
	}
	area, err := catalog.ImportTownArea(s.archive, townID, areaID)
	if err != nil {
		return nil, err
	}
	return &area, nil
}
