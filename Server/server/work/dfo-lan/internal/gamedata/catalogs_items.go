package gamedata

import (
	"dfolan/internal/cashshop"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/inventory"
	"dfolan/internal/loot"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
)

func readPVFBoxPolicy(path string) (inventory.BoxSourcePolicy, error) {
	var p inventory.BoxSourcePolicy
	f, err := os.Open(path)
	if err != nil {
		return p, err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err = d.Decode(&p); err != nil {
		return p, err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return p, fmt.Errorf("box policy has trailing data")
	}
	return p, nil
}
func preparePVFBoxes(c *Catalogs, s *Source, selected map[string]bool, i CatalogInputs) error {
	if !selected["boxes"] {
		return nil
	}
	if c.Items == nil {
		return fmt.Errorf("native boxes require native item index")
	}
	p, err := readPVFBoxPolicy(i.BoxPolicyPath)
	if err != nil {
		return err
	}
	direct, err := cachedProjection(s, "boxes", struct {
		Index  string
		Policy inventory.BoxSourcePolicy
	}{c.startupItemIndexIdentity, p}, func() (*inventory.BoxCatalog, error) {
		return s.Boxes(*c.Items, p)
	}, func(boxes *inventory.BoxCatalog) (*inventory.BoxCatalog, error) {
		if boxes == nil || boxes.Source != s.Snapshot().Checksum {
			return nil, fmt.Errorf("boxes cache source mismatch")
		}
		return inventory.NewBoxCatalog(*boxes)
	})
	if err != nil {
		return err
	}
	c.Boxes = direct
	s.ReleaseReadCaches()
	log.Printf("PVF boxes prepared: tables=%d rewards=%d raw sources=%d; unique native COS material bindings and existing point/grant rules retained", direct.TableCount(), direct.RewardCount(), len(direct.Sources))
	return nil
}
func (c *Catalogs) LoadBoxes(path, source string) (*inventory.BoxCatalog, error) {
	if err := c.RequireSelected("boxes", c.Boxes != nil); err != nil {
		return nil, err
	}
	if c.Boxes != nil {

		return c.Boxes, nil
	}
	return nil, nativeContentRequired("boxes")
}

func preparePVFCashShop(c *Catalogs, s *Source, i CatalogInputs) error {
	raw, err := s.CashShop()
	if err != nil {
		return err
	}
	raw.Release = i.CashshopRelease
	direct, err := cashshop.NewPilot(raw, s.Snapshot().Checksum)
	if err != nil {
		return err
	}
	c.CashShop = direct
	s.ReleaseReadCaches()
	log.Printf("PVF cashshop prepared: rows=%d enabled=%d release=%t; native prices, item cells and purchase policies retained", len(direct.Config.Entries), direct.EnabledCount(), direct.Config.Release)
	return nil
}

// LoadCashShop returns the prepared PVF catalog. There is no JSON fallback:
// the historical export was a baseline snapshot and its files are gone, so a
// selected-but-unprepared domain is an explicit error.
func (c *Catalogs) LoadCashShop(source string, release bool) (*cashshop.Pilot, error) {
	if err := c.RequireSelected("cashshop", c.CashShop != nil); err != nil {
		return nil, err
	}
	if c.CashShop == nil {
		return nil, fmt.Errorf("PVF cashshop catalog is not prepared")
	}
	if c.CashShop.Config.Release != release {
		return nil, fmt.Errorf("prepared cashshop source/release settings changed")
	}
	return c.CashShop, nil
}

func preparePVFLearning(c *Catalogs, s *Source, chars catalog.Characters) error {
	if chars.Source.Checksum == "" {
		// No characters domain selected: bind the learning source to a native
		// character catalog instead of a stale historical anchor.
		native, err := s.Characters("")
		if err != nil {
			return err
		}
		chars = native
	}
	direct, err := s.Learning(chars)
	if err != nil {
		return err
	}
	c.Learning = direct
	log.Printf("PVF learning prepared: %d definitions", len(direct.Rows))
	s.ReleaseReadCaches()
	return nil
}

func preparePVFCommerce(c *Catalogs, s *Source, selected map[string]bool, inputs CatalogInputs) error {
	if selected["prices"] {
		var direct *catalog.ShopPrices
		var err error
		if c.ItemBasics != nil {
			direct = c.ItemBasics.Prices
		} else {
			direct, err = s.ShopPrices(*c.Items)
		}
		if err != nil {
			return err
		}
		c.Prices = direct
		log.Printf("PVF prices prepared: %d definitions", len(direct.Items))
		s.ReleaseReadCaches()
	}
	if selected["materials"] {
		var direct *catalog.ItemMaterials
		var err error
		if c.ItemBasics != nil && c.ItemBasics.Materials != nil {
			direct = c.ItemBasics.Materials
		} else {
			direct, err = s.ItemMaterials(*c.Items)
		}
		if err != nil {
			return err
		}
		c.Materials = direct
		log.Printf("PVF materials prepared: %d definitions", len(direct.Items))
		s.ReleaseReadCaches()
	}
	if selected["boosters"] {
		var direct map[uint32]catalog.BoosterDefinition
		var err error
		if c.ItemBasics != nil && c.ItemBasics.Boosters != nil {
			direct = c.ItemBasics.Boosters
		} else {
			direct, err = s.Boosters(*c.Items)
		}
		if err != nil {
			return err
		}
		c.Boosters = direct
		log.Printf("PVF boosters prepared: %d definitions", len(direct))
		s.ReleaseReadCaches()
	}
	return nil
}

func (c *Catalogs) LoadLearning(path, checksum string) (*character.LearningCatalog, error) {
	if err := c.RequireSelected("skills", c.Learning != nil); err != nil {
		return nil, err
	}
	if c.Learning != nil {

		return c.Learning, nil
	}
	return nil, fmt.Errorf("skills require the native PVF skills domain")
}
func (c *Catalogs) LoadShopPrices(path, checksum string) (*catalog.ShopPrices, error) {
	if err := c.RequireSelected("prices", c.Prices != nil); err != nil {
		return nil, err
	}
	if c.Prices != nil {

		return c.Prices, nil
	}
	return nil, fmt.Errorf("NPC prices require the native PVF prices domain")
}
func (c *Catalogs) LoadItemMaterials(path string) (*catalog.ItemMaterials, error) {
	if err := c.RequireSelected("materials", c.Materials != nil); err != nil {
		return nil, err
	}
	if c.Materials != nil {
		return c.Materials, nil
	}
	return nil, fmt.Errorf("item material costs require the native PVF materials domain")
}

func preparePVFLoot(c *Catalogs, s *Source, inputs CatalogInputs) error {
	policy, err := inventory.ReadDropPolicy(inputs.DropPolicyPath)
	if err != nil {
		return err
	}
	direct, err := s.Loot(policy.MaximumLootGrade)
	if err != nil {
		return err
	}
	direct.TitleVending, err = catalog.ReadTitleVendingPool(s.archive)
	if err != nil {
		return fmt.Errorf("PVF title vending: %w", err)
	}
	direct.WorldEquipment, err = catalog.ReadWorldEquipmentPolicy(s.archive)
	if err != nil {
		return err
	}
	if p := direct.WorldEquipment; p != nil {
		log.Printf("PVF world equipment: candidates=%d ordinary/story dungeons=%d regions=%d cap=%d; shared quality curves and upward levels", len(p.Equipment), len(p.Dungeons), len(p.Regions), p.LevelCap)
	}
	for _, id := range policy.ExcludedLootIDs {
		delete(direct.Items, id)
	}
	log.Printf("PVF loot selection exclusions retained: %v", policy.ExcludedLootIDs)
	direct.OrdinaryMonsterItemRate, err = loot.ParseMonsterItemDropPercent(os.Getenv("DFO_ORDINARY_MONSTER_ITEM_DROP_PERCENT"))
	if err != nil {
		return err
	}
	direct.MonsterItemExclusions = map[uint32]bool{}
	for _, id := range policy.ExcludedLootIDs {
		direct.MonsterItemExclusions[id] = true
	}
	log.Printf("ordinary MOB item compatibility rate=%d/10000 (DFO_ORDINARY_MONSTER_ITEM_DROP_PERCENT, default 10%%); source pairs retain selection weights", direct.OrdinaryMonsterItemRate)
	direct.OrdinaryWorldDropPercent, err = loot.ParseWorldDropPercent(os.Getenv("DFO_ORDINARY_WORLD_DROP_PERCENT"))
	if err != nil {
		return err
	}
	log.Printf("ordinary world drop compatibility multiplier=%d%% (DFO_ORDINARY_WORLD_DROP_PERCENT, default 100%%); source weights /100000", direct.OrdinaryWorldDropPercent)
	direct.HellPartyDrop, err = catalog.ParseHellPartyDropTable(direct.Rules["etc/itemdropinfo_monster_hell.etc"])
	if err != nil {
		return err
	}
	direct.HellPartyDropPercent, err = loot.ParseHellPartyDropPercent(os.Getenv("DFO_HELL_PARTY_DROP_PERCENT"))
	if err != nil {
		return err
	}
	log.Printf("Hell Party S4 compatibility multiplier=%d%% (DFO_HELL_PARTY_DROP_PERCENT, default 100%%); source probabilities /1001, source A/B rarity /1000000", direct.HellPartyDropPercent)
	c.Loot = &direct
	log.Printf("PVF loot prepared: maximum grade=%d stackable candidates=%d drop groups=%d dungeon indexes=%d; ordinary difficulty/creation weights from PVF", direct.MaximumGrade, len(direct.Items), len(direct.DropGroups), len(direct.DungeonDropInfo))
	s.ReleaseReadCaches()
	return nil
}

func preparePVFEquipmentSelection(c *Catalogs, s *Source, inputs CatalogInputs) error {
	policy, err := inventory.ReadDropPolicy(inputs.DropPolicyPath)
	if err != nil {
		return err
	}
	quests := c.Quests
	if quests == nil {
		native, err := s.Quests("")
		if err != nil {
			return err
		}
		quests = &native
	}
	direct, err := s.EquipmentSelection(*c.Items, *quests, policy)
	if err != nil {
		return err
	}
	c.Selection = direct
	log.Printf("PVF equipment selection prepared: basic whitelist=%d source quest additions=%d total=%d legacy drop pool=%d ordinary source pool=%d Hell source pool=%d", len(policy.BasicEquipmentIDs), len(direct.Rows)-len(policy.BasicEquipmentIDs), len(direct.Rows), len(direct.DropPool()), len(direct.OrdinaryPool), len(direct.HellPartyPool))
	s.ReleaseReadCaches()
	return nil
}

func (c *Catalogs) LoadLoot(_ string) (catalog.LootCatalog, error) {
	if c == nil || !c.Selected("loot") || !c.Prepared("loot") || c.Loot == nil {
		return catalog.LootCatalog{}, fmt.Errorf("loot requires a prepared native PVF catalog")
	}
	return *c.Loot, nil
}

func (c *Catalogs) LoadEquipmentSelection(_ string, source string) (*inventory.EquipmentCatalog, error) {
	if c == nil || !c.Selected("equipment-selection") || !c.Prepared("equipment-selection") || c.Selection == nil {
		return nil, fmt.Errorf("equipment selection requires a prepared native PVF catalog")
	}

	copy := *c.Selection
	return &copy, nil
}

func preparePVFEnhancements(c *Catalogs, s *Source, inputs CatalogInputs) error {
	direct := c.Enhancements
	var err error
	if direct == nil {
		direct, err = s.Enhancements(*c.Items, inputs.EnhancementPolicyPath)
	}
	if err != nil {
		return err
	}
	c.Enhancements = direct
	log.Printf("PVF enhancements prepared: reinforcement tickets=%d amplify tickets=%d grimoires=%d enchant beads=%d reinforcement levels=%d amplify levels=%d", len(direct.ReinforcementTickets), len(direct.AmplifyTickets), len(direct.Grimoires.Grimoires), len(direct.Enchant.Beads), len(direct.Gold.Levels), len(direct.Amplify.Levels))
	s.ReleaseReadCaches()
	return nil
}

func (c *Catalogs) LoadEnhancements(dir string) error {
	if err := c.RequireSelected("enhancements", c.Enhancements != nil); err != nil {
		return err
	}
	if c.Enhancements != nil {
		return c.Enhancements.Activate()
	}
	return fmt.Errorf("enhancements require the native PVF enhancements domain")
}

func preparePVFItemShops(c *Catalogs, s *Source, selected map[string]bool, i CatalogInputs) error {
	if !selected["item-shops"] {
		return nil
	}
	p, err := catalog.ReadItemShopSourcePolicy(i.ItemShopPolicyPath)
	if err != nil {
		return err
	}
	native, err := s.ItemShops(p)
	if err != nil {
		return err
	}
	direct := native.Catalog
	c.ItemShops = direct
	s.ReleaseReadCaches()
	count := 0
	for _, shop := range direct.Shops {
		count += len(shop.Offers)
	}
	log.Printf("PVF item shops prepared: shops=%d offers=%d native routes=%d compatibility list routes=%d explicit service routes=%d native list SHA=%s; original first-payable and unlimited policy retained", len(direct.Shops), count, native.NativeRoutes, native.AliasedRoutes, native.ExplicitRoutes, native.IndexHash)
	return nil
}
func (c *Catalogs) LoadItemShops(name, source string) (*catalog.ItemShops, error) {
	if err := c.RequireSelected("item-shops", c.ItemShops != nil); err != nil {
		return nil, err
	}
	if c.ItemShops != nil {

		return c.ItemShops, nil
	}
	return nil, nativeContentRequired("item-shops")
}

// preparePVFLottery discovers PVF pools and delegates gateway-only validation.
func preparePVFLottery(c *Catalogs, s *Source, selected map[string]bool, i CatalogInputs, adapters CatalogAdapters) error {
	if !selected["lottery"] {
		return nil
	}
	if c.Items == nil {
		return fmt.Errorf("native lotteries require native item index")
	}
	type lotteryProjection struct {
		Tables catalog.LotteryTables
		Scope  catalog.LotteryScope
	}
	projected, err := cachedProjection(s, "lottery", c.startupItemIndexIdentity, func() (lotteryProjection, error) {
		tables, scope, err := s.DiscoverLottery(*c.Items)
		return lotteryProjection{Tables: tables, Scope: scope}, err
	}, func(p lotteryProjection) (lotteryProjection, error) {
		checksum := s.Snapshot().Checksum
		if p.Tables.Items.SourcePVFSHA256 != checksum || p.Tables.Equipment.SourcePVFSHA256 != checksum {
			return p, fmt.Errorf("lottery cache source mismatch")
		}
		return p, nil
	})
	direct, scope := projected.Tables, projected.Scope
	if err != nil {
		return err
	}
	if adapters.ValidateLottery == nil {
		return fmt.Errorf("PVF lottery validation adapter is required")
	}
	if err := adapters.ValidateLottery(direct, *c.Items, "", false); err != nil {
		return fmt.Errorf("validate PVF lottery: %w", err)
	}
	c.LotteryTables = &direct
	for _, issue := range scope.Issues {
		log.Printf("PVF lottery unavailable: template=%d path=%s sha256=%s reason=%s", issue.Template, issue.Path, issue.SHA256, issue.Reason)
	}
	s.ReleaseReadCaches()
	log.Printf("PVF lotteries discovered: candidates=%d item pools=%d equipment pools=%d unavailable=%d; complete source odds retained", scope.Candidates, len(direct.Items.Pools), len(direct.Equipment.Pools), len(scope.Issues))
	return nil
}

// LoadLotteryItemPools exposes only the prepared native PVF projection.
func (c *Catalogs) LoadLotteryItemPools(_ string) (catalog.LotteryPoolCatalog, error) {
	if c.LotteryTables != nil {
		return c.acquisitionLotteryPools(c.LotteryTables.Items), nil
	}
	return catalog.LotteryPoolCatalog{}, fmt.Errorf("native PVF lottery catalog is not prepared")
}

func (c *Catalogs) LoadLotteryEquipmentPools(_ string) (catalog.LotteryPoolCatalog, error) {
	if c.LotteryTables != nil {
		return c.acquisitionLotteryPools(c.LotteryTables.Equipment), nil
	}
	return catalog.LotteryPoolCatalog{}, fmt.Errorf("native PVF lottery catalog is not prepared")
}

func (c *Catalogs) acquisitionLotteryPools(source catalog.LotteryPoolCatalog) catalog.LotteryPoolCatalog {
	if c.Loot == nil || c.Loot.WorldEquipment == nil || len(c.Loot.WorldEquipment.ArchivedEquipmentIDs) == 0 {
		return source
	}
	filtered := source
	filtered.Pools = make([]catalog.LotterySourcePool, 0, len(source.Pools))
	for _, pool := range source.Pools {
		allowed := make([][3]uint32, 0, len(pool.Candidates))
		for _, candidate := range pool.Candidates {
			if !c.Loot.WorldEquipment.AcquisitionArchived(candidate[0]) {
				allowed = append(allowed, candidate)
			}
		}
		if len(allowed) != 0 {
			pool.Candidates = allowed
			filtered.Pools = append(filtered.Pools, pool)
		}
	}
	return filtered
}

func preparePVFSelectionBoxes(c *Catalogs, s *Source, selected map[string]bool, i CatalogInputs) error {
	if !selected["selection-boxes"] {
		return nil
	}
	if c.Items == nil {
		return fmt.Errorf("native selection boxes require native item index")
	}
	policy, err := catalog.ReadSelectionBoxPolicy(i.SelectionPolicyPath)
	if err != nil {
		return err
	}
	direct, err := cachedProjection(s, "selection-boxes", struct {
		Index  string
		Policy catalog.SelectionBoxPolicy
	}{c.startupItemIndexIdentity, policy}, func() (*catalog.SelectionBoxes, error) {
		return s.SelectionBoxes(*c.Items, policy)
	}, func(boxes *catalog.SelectionBoxes) (*catalog.SelectionBoxes, error) {
		if boxes == nil || boxes.Source.Checksum != s.Snapshot().Checksum {
			return nil, fmt.Errorf("selection boxes cache source mismatch")
		}
		return catalog.NewSelectionBoxes(*boxes)
	})
	if err != nil {
		return err
	}
	c.SelectionBoxes = direct
	s.ReleaseReadCaches()
	log.Printf("PVF selection boxes prepared: boxes=%d fixed=%d unparsed=%d rejected=%d; source-discovered scope with policy whitelist", len(direct.Boxes), len(direct.Fixed), len(direct.Unparsed), len(direct.Rejected))
	return nil
}

func (c *Catalogs) LoadSelectionBoxes(path string) (*catalog.SelectionBoxes, error) {
	if err := c.RequireSelected("selection-boxes", c.SelectionBoxes != nil); err != nil {
		return nil, err
	}
	if c.SelectionBoxes != nil {
		return c.SelectionBoxes, nil
	}
	return nil, fmt.Errorf("selection boxes require the native PVF selection-boxes domain")
}
