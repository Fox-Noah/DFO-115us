package main

import (
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/inventory"
	"dfolan/internal/managementdata"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type preparedGMData struct {
	awarder     *inventory.Awarder
	index       *ItemIndex
	progression catalog.Progression
	quests      catalog.QuestCatalog
	skills      *character.Service
}

// 物品索引缓存只按 PVF 快照哈希复用。PVF 不变就绝不重建索引；
// 哈希变化自动换文件，旧缓存留着不影响新版本。
const nativeItemIndexCacheVersion = 1

type cachedItemEntry struct {
	ItemEntry
	Path string `json:"path"`
}

type nativeItemIndexCache struct {
	Version     int               `json:"version"`
	PVFChecksum string            `json:"pvf_checksum"`
	BuiltAt     time.Time         `json:"built_at"`
	ArchivePath string            `json:"archive_path"`
	Count       int               `json:"count"`
	Items       []cachedItemEntry `json:"items"`
}

func itemIndexCachePath(dir, checksum, kind string) string {
	return filepath.Join(dir, fmt.Sprintf("gm-%s-%s.json", kind, checksum))
}

func encodeCacheFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(value)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func loadBindingsCache(path, checksum string) (catalog.ItemIndex, bool) {
	index, err := catalog.LoadItemIndex(path)
	if err != nil || index.Source.Checksum != checksum || len(index.Items) == 0 {
		return catalog.ItemIndex{}, false
	}
	return index, true
}

func loadNativeItemIndexCache(path, checksum, archivePath string, namesClient, namesZH NameTable) (*ItemIndex, bool) {
	var cache nativeItemIndexCache
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	if err := json.NewDecoder(f).Decode(&cache); err != nil {
		return nil, false
	}
	if cache.Version != nativeItemIndexCacheVersion || cache.PVFChecksum != checksum || len(cache.Items) == 0 {
		return nil, false
	}
	ix := &ItemIndex{
		byID:        make(map[uint32]int, len(cache.Items)),
		namesClient: namesClient,
		namesZH:     namesZH,
		namesEN:     NameTable{},
		source:      "pvf",
		path:        archivePath,
		count:       cache.Count,
	}
	if ix.count == 0 {
		ix.count = len(cache.Items)
	}
	for _, row := range cache.Items {
		entry := row.ItemEntry
		entry.Path = row.Path
		ix.items = append(ix.items, entry)
	}
	ix.finish()
	return ix, true
}

func saveNativeItemIndexCache(path, checksum, archivePath string, ix *ItemIndex) {
	rows := make([]cachedItemEntry, 0, len(ix.items))
	for _, entry := range ix.items {
		rows = append(rows, cachedItemEntry{ItemEntry: entry, Path: entry.Path})
	}
	cache := nativeItemIndexCache{
		Version:     nativeItemIndexCacheVersion,
		PVFChecksum: checksum,
		BuiltAt:     time.Now(),
		ArchivePath: archivePath,
		Count:       ix.count,
		Items:       rows,
	}
	if err := encodeCacheFile(path, cache); err != nil {
		log.Printf("写入物品索引缓存失败：%v", err)
	}
}

func prepareNativeGMData(p paths, f managementdata.Flags) (*preparedGMData, error) {
	s, err := f.Open()
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, fmt.Errorf("native GM data requires catalog-source=pvf")
	}
	defer s.Close()
	profile := os.Getenv("GM_PROFILE") != ""
	started := time.Now()
	mark := func(stage string) {
		if profile {
			log.Printf("计时 %s: %s", stage, time.Since(started))
			started = time.Now()
		}
	}
	checksum := s.Snapshot().Checksum
	namesClient, namesZH := loadNames(p.namesClient), loadNames(p.namesZH)

	// 原生物品清单：按 PVF 哈希缓存，Awarder 直接复用，避免同一份清单读两遍。
	bindingsPath := itemIndexCachePath(p.cacheDir, checksum, "bindings")
	bindings, cached := loadBindingsCache(bindingsPath, checksum)
	if cached {
		log.Printf("原生物品清单缓存命中：%s", checksum[:min(12, len(checksum))])
	} else {
		bindings, err = s.ItemIndex("")
		if err != nil {
			return nil, err
		}
		if err := encodeCacheFile(bindingsPath, bindings); err != nil {
			log.Printf("写入原生物品清单缓存失败：%v", err)
		}
	}
	s.ReleaseReadCaches()
	mark("PVF 打开 + 清单缓存")

	a, err := managementdata.AwarderWithIndex(s, bindings, f.DropPolicy, p.bagRules)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			a.Equipment.Full.Close()
		}
	}()
	mark("Awarder 掉落/装备目录")

	// GM 可搜索索引：展示名/部位/稀有度已经按 PVF 展开，整体落盘复用。
	indexCachePath := itemIndexCachePath(p.cacheDir, checksum, "items")
	ix, cached := loadNativeItemIndexCache(indexCachePath, checksum, f.ArchivePath, namesClient, namesZH)
	if cached {
		log.Printf("GM 物品索引缓存命中：%d 件（%s）", ix.Count(), checksum[:min(12, len(checksum))])
	} else {
		// 原生 PVF 索引带资源路径，纸娃娃/图鉴链靠它识别职业与部位。
		nativePaths := make(map[uint32]string, len(bindings.Items))
		for id, entry := range bindings.Items {
			if entry.Path != "" {
				nativePaths[id] = entry.Path
			}
		}
		ix = &ItemIndex{byID: map[uint32]int{}, namesClient: namesClient, namesZH: namesZH, namesEN: NameTable{}, source: "pvf", path: f.ArchivePath, count: len(bindings.Items)}
		err = s.VisitItemDisplay(bindings, func(d catalog.ItemDisplay) error {
			kind := d.Kind
			if kind == "avatar" {
				kind = "equipment"
			}
			ix.push(IndexItem{ID: d.ID, Name: d.Name, NameKey: d.NameKey, NativeName: true, Kind: kind, Grade: d.Grade, Rarity: d.Rarity, StackType: d.StackableType, StackLimit: d.StackLimit})
			entry := &ix.items[len(ix.items)-1]
			entry.Path = nativePaths[d.ID]
			if kind == "equipment" {
				ix.applySlot(entry, d.EquipmentType, d.MinimumLevel)
			}
			// Gold is a native source entry but cannot be granted as an item.
			entry.Grantable = d.ID != 0
			return nil
		})
		if err != nil {
			return nil, err
		}
		ix.finish()
		saveNativeItemIndexCache(indexCachePath, checksum, f.ArchivePath, ix)
	}
	mark("GM 物品索引缓存")

	var progression catalog.Progression
	var quests catalog.QuestCatalog
	var skills *character.Service
	if defaultEdition != "" {
		progression, err = s.Progression("")
		if err != nil {
			return nil, err
		}
		quests, err = s.Quests("")
		if err != nil {
			return nil, err
		}
		jobs, e := s.Characters("")
		if e != nil {
			return nil, e
		}
		learning, e := s.Learning(jobs)
		if e != nil {
			return nil, e
		}
		skills = &character.Service{Catalog: jobs, Learning: learning}
		if _, err = os.Stat(filepath.Join(p.configs, "refine.json")); err == nil {
			if err = inventory.LoadRefineRules(filepath.Join(p.configs, "refine.json")); err != nil {
				return nil, err
			}
		}
	}
	mark("职业/任务/技能目录")
	ok = true
	return &preparedGMData{awarder: a, index: ix, progression: progression, quests: quests, skills: skills}, nil
}

// The proxy gets classification and stackability from the prepared backend.
// It does not need its own exported item, equipment or loot JSON copies.
func (s *server) handleCatalogMetadata(w http.ResponseWriter, r *http.Request) {
	rows := make(map[uint32][2]string, len(s.index.items))
	for _, it := range s.index.items {
		rows[it.ID] = [2]string{it.Kind, it.Type}
	}
	stackables := make([]uint32, 0)
	for id, it := range s.loot.Items {
		if id != 0 && it.Kind == "stackable" {
			stackables = append(stackables, id)
		}
	}
	sort.Slice(stackables, func(i, j int) bool { return stackables[i] < stackables[j] })
	writeJSON(w, map[string]any{"source": s.loot.Source.Checksum, "items": rows, "stackables": stackables})
}
