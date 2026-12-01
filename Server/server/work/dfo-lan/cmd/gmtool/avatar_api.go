package main

// avatar_api.go —— 115US DFO 环境的「时装图鉴 / 套装 / 分享码」只读接口。
//
// 数据来源只用当前客户端 PVF 与 GM 物品索引，不读取参考工具的任何缓存：
// 单件部位来自 appearance 映射（buildAvatarMapFiles 生成），
// 套装来自物品脚本里显式列出的 [booster select category] / [avatar] 组合。

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// avatarPartLabels 与网页版 GM 的部位顺序、中文标签保持一致。
var avatarPartKeys = []string{"hair", "hat", "face", "breast", "coat", "waist", "pants", "shoes", "skin", "weapon", "aurora"}

var avatarPartLabels = map[string]string{
	"[hair avatar]": "头部", "[hat avatar]": "帽子", "[face avatar]": "脸部", "[breast avatar]": "胸部",
	"[coat avatar]": "上衣", "[waist avatar]": "腰带", "[pants avatar]": "下装", "[shoes avatar]": "鞋子",
	"[skin avatar]": "皮肤", "[weapon avatar]": "武器装扮", "[aurora avatar]": "光环",
}

func avatarPartLabel(part string) string {
	return avatarPartLabels["["+part+" avatar]"]
}

type avatarSet struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Source  string   `json:"source"`
	Box     uint32   `json:"box,omitempty"`
	Variant string   `json:"variant"`
	Job     string   `json:"job"`
	Family  string   `json:"family"`
	Items   []uint32 `json:"items"`
}

type avatarSetCatalog struct {
	Source string      `json:"source"`
	Sets   []avatarSet `json:"sets"`
}

type avatarSetPiece struct {
	ID   uint32 `json:"id"`
	Name string `json:"name"`
	Part string `json:"part"`
	Type string `json:"type"`
}

type avatarSetView struct {
	ID     string           `json:"id"`
	Name   string           `json:"name"`
	Source string           `json:"source"`
	Icon   uint32           `json:"icon"`
	Items  []avatarSetPiece `json:"items"`
}

// completeAvatarSet 只接受来源明确、同职业、每部位唯一的组合。
func completeAvatarSet(entry avatarSet, ids []uint32, m *avatarMapFile) (avatarSet, bool) {
	parts := map[string]uint32{}
	for _, id := range ids {
		e, ok := m.lookup(id)
		if !ok {
			return entry, false
		}
		if entry.Job == "" && !e.Universal {
			entry.Job, entry.Family = e.Job, e.Family
		}
		if !e.Universal && (e.Job != entry.Job || e.Family != entry.Family) {
			return entry, false
		}
		if old := parts[e.Part]; old != 0 && old != id {
			return entry, false
		}
		parts[e.Part] = id
	}
	if len(parts) < 2 || len(parts) > len(avatarPartKeys) {
		return entry, false
	}
	for _, part := range avatarPartKeys {
		if id := parts[part]; id != 0 {
			entry.Items = append(entry.Items, id)
		}
	}
	return entry, true
}

// avatarBoxSets 解析一件礼包物品脚本里的自选时装方案。
func avatarBoxSets(itemID uint32, tokens []pvf.Token, m *avatarMapFile) []avatarSet {
	var out []avatarSet
	category := ""
	block := 0
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if t.Type != 3 {
			continue
		}
		switch t.Text {
		case "[booster select category]":
			var values []string
			for j := i + 1; j < len(tokens) && tokens[j].Type == 0; j++ {
				values = append(values, strconv.Itoa(int(tokens[j].Value)))
			}
			category = strings.Join(values, "-")
		case "[/booster select category]":
			category = ""
		case "[avatar]":
			if category == "" {
				continue
			}
			end := i + 1
			for end < len(tokens) && tokens[end].Type != 3 {
				end++
			}
			if end >= len(tokens) || tokens[end].Text != "[/avatar]" || (end-i-1)%4 != 0 {
				continue
			}
			var ids []uint32
			valid := true
			for j := i + 1; j < end; j += 4 {
				for k := 0; k < 4; k++ {
					if tokens[j+k].Type != 0 {
						valid = false
					}
				}
				if tokens[j].Value <= 0 || tokens[j+1].Value != 1 {
					valid = false
				}
				ids = append(ids, uint32(tokens[j].Value))
			}
			block++
			if valid {
				entry := avatarSet{ID: fmt.Sprintf("box:%d:%s:%d", itemID, category, block), Box: itemID, Source: "自选礼包", Variant: "方案 " + category}
				if set, ok := completeAvatarSet(entry, ids, m); ok {
					out = append(out, set)
				}
			}
			i = end
		}
	}
	return out
}

// avatarQueryMatch 支持 '*' 通配（两端锚定），无 '*' 时是子串匹配。
func avatarQueryMatch(text, query string) bool {
	text, query = strings.ToLower(text), strings.ToLower(strings.TrimSpace(query))
	if query == "" || query == "*" {
		return true
	}
	if !strings.Contains(query, "*") {
		return strings.Contains(text, query)
	}
	parts := strings.Split(query, "*")
	pos := 0
	for i, part := range parts {
		if part == "" {
			continue
		}
		at := strings.Index(text[pos:], part)
		if at < 0 {
			return false
		}
		pos += at + len(part)
		if i == len(parts)-1 && !strings.HasSuffix(query, "*") && pos != len(text) {
			return false
		}
	}
	return true
}

func (s *server) ensureAppearanceIndex() (*catalog.ItemIndex, error) {
	if s.appearanceIdx != nil {
		return s.appearanceIdx, nil
	}
	idx, _, err := loadGMItemIndex(s.paths, IndexOptions{Configs: s.paths.configs, IndexPath: s.paths.itemIndex})
	if err != nil {
		return nil, err
	}
	s.appearanceIdx = idx
	return idx, nil
}

func (s *server) ensureAvatarMap() (*avatarMapFile, error) {
	if s.avatarMap != nil {
		return s.avatarMap, nil
	}
	m, err := loadCurrentAvatarMap(s.paths)
	if err != nil {
		return nil, err
	}
	s.avatarMap = m
	return m, nil
}

// bridgeAvatarCatalog 提供时装图鉴的单件列表，沿用网页版 GM 的筛选参数名。
func (s *server) bridgeAvatarCatalog(q url.Values, profile appearanceProfile) (any, error) {
	m, err := s.ensureAvatarMap()
	if err != nil {
		return nil, err
	}
	pvfIndex, err := s.ensureAppearanceIndex()
	if err != nil {
		return nil, err
	}
	part := strings.TrimSpace(q.Get("avatar_part"))
	if part != "" {
		valid := false
		for _, key := range avatarPartKeys {
			if key == part {
				valid = true
			}
		}
		if !valid {
			return nil, fmt.Errorf("时装部位无效")
		}
	}
	text := q.Get("q")
	rarity := strings.TrimSpace(q.Get("rarity"))
	job := strings.TrimSpace(q.Get("preview_job"))
	page := atoiDefault(q.Get("page"), 1)
	if page < 1 {
		page = 1
	}
	type itemView struct {
		ID          uint32 `json:"id"`
		Name        string `json:"name"`
		Part        string `json:"part"`
		Type        string `json:"type"`
		Level       int32  `json:"level"`
		Rarity      int32  `json:"rarity"`
		RarityLabel string `json:"rarity_label,omitempty"`
	}
	rows := []itemView{}
	raritySet := map[int32]bool{}
	pagePaths := map[uint32]string{}
	for id, entry := range pvfIndex.Items {
		if entry.Kind != "avatar" {
			continue
		}
		e, ok := m.lookup(id)
		if !ok || e.NoAppearance {
			continue
		}
		if part != "" && e.Part != part {
			continue
		}
		if job != "" && !e.Universal && !strings.EqualFold(e.Job, normalizeJob(job)) {
			continue
		}
		name, _ := s.index.display(s.index.nameKeyFor(id))
		if name == "" && entry.Path != "" {
			// 名称只在当前页回源解析：逐件扫 4 万条脚本会让首屏卡几分钟。
			pagePaths[id] = entry.Path
		}
		if name == "" {
			name = fmt.Sprintf("时装 #%d", id)
		}
		if !avatarQueryMatch(name+" #"+strconv.FormatUint(uint64(id), 10), text) {
			continue
		}
		var rarityVal, level int32
		var rarityLabel string
		if award, ok := s.index.Get(id); ok {
			rarityVal, level, rarityLabel = award.Rarity, award.Level, award.RarityLabel
		}
		if rarity != "" {
			n, valid := s.index.RarityIndex(rarity)
			if valid && rarityVal != int32(n) {
				continue
			}
		}
		raritySet[rarityVal] = true
		rows = append(rows, itemView{
			ID: id, Name: name, Part: e.Part, Type: avatarPartLabel(e.Part),
			Level: level, Rarity: rarityVal, RarityLabel: rarityLabel,
		})
	}
	// 目录按 ID 稳定排序，翻页不会因索引构建顺序变化而跳 item。
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	rarities := []map[string]any{{"key": "", "label": "全部稀有度"}}
	for i, label := range defaultRarityLabels {
		if raritySet[int32(i)] {
			rarities = append(rarities, map[string]any{"key": strconv.Itoa(i), "label": label})
		}
	}
	total := len(rows)
	start := min((page-1)*18, total)
	pageRows := rows[start:min(start+18, total)]
	if len(pagePaths) > 0 {
		if arch, e := openGMArchive(s.paths.clientPVF); e == nil {
			for i := range pageRows {
				path := pagePaths[pageRows[i].ID]
				if path == "" || !strings.HasPrefix(pageRows[i].Name, "时装 #") {
					continue
				}
				if name := avatarNameFromScript(arch, s, path); name != "" {
					pageRows[i].Name = name
				}
			}
		}
	}
	return map[string]any{
		"items": pageRows, "total": total, "page": page, "page_size": 18,
		"rarities": rarities, "avatar_part": part,
	}, nil
}

// avatarNameFromScript 从当前 PVF 的 [name] 段解析显示名，只用于当前页兜底。
func avatarNameFromScript(arch *pvf.Archive, s *server, itemPath string) string {
	tokens, err := arch.Tokens(itemPath)
	if err != nil {
		return ""
	}
	for i, token := range tokens {
		if token.Type != 3 || token.Text != "[name]" || i+1 >= len(tokens) {
			continue
		}
		next := tokens[i+1]
		key := next.Text
		if next.Reference != "" {
			key = next.Reference
			if at := strings.Index(key, "::"); at >= 0 {
				key = key[at+2:]
			}
			key = strings.Trim(key, "<>")
		}
		if name, _ := s.index.display(key); name != "" {
			return name
		}
		if next.Text != "" && !strings.HasPrefix(next.Text, "[") && !strings.Contains(next.Text, "::") {
			return next.Text
		}
	}
	return ""
}

// bridgeAvatarSets 从当前客户端 PVF 显式定义的自选礼包里汇总整套搭配。
func (s *server) bridgeAvatarSets(q url.Values, profile appearanceProfile) (any, error) {
	m, err := s.ensureAvatarMap()
	if err != nil {
		return nil, err
	}
	pvfIndex, err := s.ensureAppearanceIndex()
	if err != nil {
		return nil, err
	}
	if s.avatarSets == nil || s.avatarSets.Source != m.Source {
		// 与参考实现一致：只有 [booster selection] 礼包才声明整套搭配。
		// 不能遍历全部时装脚本——那会把几万件装扮逐条解码，首次请求要十几分钟。
		cachePath := filepath.Join(filepath.Dir(s.paths.itemIndex), "avatar.sets.json")
		if b, e := os.ReadFile(cachePath); e == nil {
			var cached avatarSetCatalog
			if json.Unmarshal(b, &cached) == nil && cached.Source == m.Source {
				s.avatarSets = &cached
			}
		}
		if s.avatarSets == nil {
			arch, err := openGMArchive(s.paths.clientPVF)
			if err != nil {
				return nil, err
			}
			sets := []avatarSet{}
			seen := map[string]bool{}
			for id, entry := range pvfIndex.Items {
				if entry.Path == "" || entry.Kind != "stackable" || entry.StackableType != "[booster selection]" {
					continue
				}
				tokens, err := arch.Tokens(entry.Path)
				if err != nil || len(tokens) == 0 {
					continue
				}
				for _, set := range avatarBoxSets(id, tokens, m) {
					if !seen[set.ID] {
						seen[set.ID] = true
						sets = append(sets, set)
					}
				}
			}
			s.avatarSets = &avatarSetCatalog{Source: m.Source, Sets: sets}
			if b, e := json.Marshal(s.avatarSets); e == nil {
				_ = os.WriteFile(cachePath, b, 0644)
			}
		}
	}
	page := atoiDefault(q.Get("page"), 1)
	if page < 1 {
		page = 1
	}
	text := q.Get("q")
	var member uint64
	if raw := strings.TrimSpace(q.Get("avatar_member")); raw != "" {
		member, err = strconv.ParseUint(raw, 10, 32)
		if err != nil || member == 0 {
			return nil, fmt.Errorf("关联时装编号无效")
		}
	}
	rows := []avatarSetView{}
	for _, set := range s.avatarSets.Sets {
		if set.Job != "" && (set.Job != profile.Job || set.Family != profile.Family) {
			continue
		}
		view := avatarSetView{ID: set.ID, Name: set.Name, Source: set.Source, Icon: set.Box}
		if boxName, _ := s.index.display(s.index.nameKeyFor(set.Box)); boxName != "" {
			view.Name = boxName
		} else if set.Box != 0 {
			view.Name = fmt.Sprintf("时装礼包 #%d", set.Box)
		}
		if view.Name == "" {
			view.Name = "时装套装"
		}
		view.Name += " · " + set.Variant
		if set.Box != 0 {
			view.Source += fmt.Sprintf(" #%d", set.Box)
		}
		contains, allowed := member == 0, true
		for _, id := range set.Items {
			e, mapped := m.lookup(id)
			if !mapped {
				allowed = false
				break
			}
			if uint64(id) == member {
				contains = true
			}
			name, _ := s.index.display(s.index.nameKeyFor(id))
			if name == "" {
				name = fmt.Sprintf("时装 #%d", id)
			}
			view.Items = append(view.Items, avatarSetPiece{ID: id, Name: name, Part: e.Part, Type: avatarPartLabel(e.Part)})
		}
		if !contains || !allowed || !avatarQueryMatch(view.Name+" "+view.Source, text) {
			continue
		}
		if view.Icon == 0 && len(set.Items) > 0 {
			view.Icon = set.Items[0]
		}
		rows = append(rows, view)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Name == rows[j].Name {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].Name < rows[j].Name
	})
	total := len(rows)
	start := min((page-1)*18, total)
	return map[string]any{"sets": rows[start:min(start+18, total)], "total": total, "page": page, "page_size": 18}, nil
}

// avatarJob 把界面传来的预览职业（可能是 [job] 或中文）归一到外观职业。
func avatarJob(raw string) appearanceProfile {
	job := normalizeJob(raw)
	family := "avatar"
	if strings.HasPrefix(strings.Trim(raw, "[] "), "at ") {
		family = "at_avatar"
	}
	return appearanceProfile{Job: job, Family: family, AnimationJob: job}
}
