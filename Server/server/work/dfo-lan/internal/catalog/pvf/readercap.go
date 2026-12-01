package pvf

// readercap.go 把「归档特有但仍被消费方调用」的能力（CTP / StringTables / LocalizedText /
// ItemNameRef*）**读取器化**：抽出只依赖 Reader 接口（FindFile/ReadRaw/Tokens/ReadText/
// IterateFiles/ResolveString）的包内实现，让 *Archive 与 *ScriptSource 共用同一套逻辑，
// 避免两份实现漂移。
//
// 语义保持：
//   - *Archive 的同名方法改为委托这些 helper，签名/返回值/错误文本不变；
//   - 池失败上报（Archive.poolError）通过可选的 poolFailureReporter 断言保留，
//     文本源无池 → 跳过（不误报）。
//
// ScriptSource 侧：CTP 与非 type-1 条目同源（.ctp 是 dataType 4，磁盘即原始字节）；
// StringTables/LocalizedText/ItemNameRef* 走 Tokens/ReadText（type-1 文本解析 + type-3
// UTF-16），因此文本源下同样可用。

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// poolFailureReporter 让 helper 在二进制归档上保留原有的池失败错误上报。
type poolFailureReporter interface{ poolError() error }

func reportPoolFailure(r Reader) error {
	if p, ok := r.(poolFailureReporter); ok {
		return p.poolError()
	}
	return nil
}

// ── CTP ───────────────────────────────────────────────────────────────

// ctpFromReader 解码编译表条目（dataType 4）。结构假设全部断言，形状不符即拒绝。
func ctpFromReader(r Reader, entryPath string) (*CTPTable, error) {
	f, ok := r.FindFile(entryPath)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrFileNotFound, entryPath)
	}
	if f.DataType != 4 {
		return nil, fmt.Errorf("entry %s is data type %d, not a compiled table", entryPath, f.DataType)
	}
	raw, err := r.ReadRaw(entryPath)
	if err != nil {
		return nil, err
	}
	return ReadCTP(entryPath, raw)
}

// ── StringTables / LocalizedText ──────────────────────────────────────

// stringTablesFromReader 读取 list/n_string.lst，返回「表序号 → 表路径」。
func stringTablesFromReader(r Reader) (map[int]string, error) {
	tokens, err := r.Tokens(StringTableListPath)
	if err != nil {
		return nil, err
	}
	out := make(map[int]string, len(tokens)/2)
	pending := -1
	for _, t := range tokens {
		if t.Text != "" {
			if pending >= 0 {
				out[pending] = normalizePath(t.Text)
				pending = -1
			}
			continue
		}
		pending = int(t.Value)
	}
	return out, nil
}

// localizedTextFromReader 按引用取出文本表里的文本。
// found=false 表示表序号不在清单里，或表里没有这个键 —— 两种都不回落到猜。
func localizedTextFromReader(r Reader, ref LocalizedRef) (string, bool, error) {
	tables, err := stringTablesFromReader(r)
	if err != nil {
		return "", false, err
	}
	tablePath, ok := tables[ref.Table]
	if !ok {
		return "", false, nil
	}
	text, err := r.ReadText(tablePath)
	if err != nil {
		return "", false, err
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		i := strings.Index(line, ">")
		if i <= 0 {
			continue
		}
		if strings.TrimSpace(line[:i]) == ref.Key {
			return line[i+1:], true, nil
		}
	}
	return "", false, nil
}

// ── ItemNameRef ───────────────────────────────────────────────────────

// itemNameRefFromReader 按脚本路径定位 [name] 引用点。
func itemNameRefFromReader(r Reader, scriptPath string) (NameRef, bool, error) {
	tokens, err := r.Tokens(scriptPath)
	if err != nil {
		return NameRef{}, false, err
	}
	for i := 0; i+1 < len(tokens); i++ {
		if tokens[i].Text != nameLabel {
			continue
		}
		v := tokens[i+1]
		raw := v.Text
		if raw == "" {
			raw = v.Reference
		}
		if raw == "" && v.Type != 0 && v.Type != 2 {
			raw = r.ResolveString(int(v.Value))
			if err := reportPoolFailure(r); err != nil {
				return NameRef{}, false, err
			}
		}
		ref, isRef := ParseLocalizedRef(raw)
		return NameRef{
			Path: scriptPath, LabelIdx: i, ValueIdx: i + 1,
			Token: v, Raw: raw, Ref: ref, IsRef: isRef,
		}, true, nil
	}
	return NameRef{}, false, nil
}

// itemNameRefsByPathsFromReader 对给定的 ID→脚本路径映射逐个定位 [name] 引用点。
func itemNameRefsByPathsFromReader(r Reader, paths map[uint32]string) (map[uint32]NameRef, error) {
	out := make(map[uint32]NameRef, len(paths))
	for id, p := range paths {
		ref, ok, err := itemNameRefFromReader(r, p)
		if err != nil {
			return out, err
		}
		if !ok {
			continue
		}
		ref.ID = id
		ref.KeyMatchesID = ref.IsRef && ref.Ref.Key == "name_"+strconv.FormatUint(uint64(id), 10)
		out[id] = ref
	}
	return out, nil
}

// itemNameRefsByIDsFromReader 用「文件名主干即 ID」这一约定定位 [name] 引用点。
//
// 单次遍历是刻意的（归档 565 万条）。文本源下 IterateFiles 会顺序扫描 manifest，
// 首次调用可能较慢；生产侧对此仅有 ItemNameRef(path) 一处调用（item_display.go:95），
// 本函数仅供完整性/离线使用。
func itemNameRefsByIDsFromReader(r Reader, ids []uint32) (map[uint32]NameRef, error) {
	if len(ids) == 0 {
		return map[uint32]NameRef{}, nil
	}
	want := make(map[uint32]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	paths := make(map[uint32]string, len(ids))
	err := r.IterateFiles(func(f File) error {
		id, ok := ItemIDFromScriptName(f.Name)
		if !ok {
			return nil
		}
		if _, need := want[id]; !need {
			return nil
		}
		if _, dup := paths[id]; dup {
			return nil // 同名文件先出现的优先
		}
		paths[id] = f.ArchivePath
		return nil
	})
	if err != nil {
		return nil, err
	}
	return itemNameRefsByPathsFromReader(r, paths)
}

func itemNameRefByIDFromReader(r Reader, id uint32) (NameRef, bool, error) {
	m, err := itemNameRefsByIDsFromReader(r, []uint32{id})
	if err != nil {
		return NameRef{}, false, err
	}
	ref, ok := m[id]
	return ref, ok, nil
}

func localizedTextOfReader(r Reader, ref NameRef) (string, bool, error) {
	if !ref.IsRef {
		return ref.Raw, ref.Raw != "", nil
	}
	return localizedTextFromReader(r, ref.Ref)
}

func localizedNameByIDFromReader(r Reader, id uint32) (string, bool, error) {
	ref, ok, err := itemNameRefByIDFromReader(r, id)
	if err != nil || !ok {
		return "", false, err
	}
	return localizedTextOfReader(r, ref)
}

func localizedNameByPathFromReader(r Reader, scriptPath string) (string, bool, error) {
	ref, ok, err := itemNameRefFromReader(r, scriptPath)
	if err != nil || !ok {
		return "", false, err
	}
	return localizedTextOfReader(r, ref)
}

// ── ScriptSource 实现（Reader 接口追加的方法）────────────────────────

// CTP 解码编译表条目（dataType 4，文本源磁盘即原始字节）——与二进制同源。
func (s *ScriptSource) CTP(entryPath string) (*CTPTable, error) {
	return ctpFromReader(s, entryPath)
}

// StringTables 读取 list/n_string.lst（type-1 文本解析）。
func (s *ScriptSource) StringTables() (map[int]string, error) {
	if s == nil {
		return nil, fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	return stringTablesFromReader(s)
}

// LocalizedText 按引用取出文本表文本（type-3 .str 走 UTF-16 解码，与二进制同源）。
func (s *ScriptSource) LocalizedText(ref LocalizedRef) (string, bool, error) {
	if s == nil {
		return "", false, fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	return localizedTextFromReader(s, ref)
}

// ItemNameRef 按脚本路径定位 [name] 引用点。
func (s *ScriptSource) ItemNameRef(scriptPath string) (NameRef, bool, error) {
	if s == nil {
		return NameRef{}, false, fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	return itemNameRefFromReader(s, scriptPath)
}

// ItemNameRefByID 按物品 ID 定位 [name] 引用点。
func (s *ScriptSource) ItemNameRefByID(id uint32) (NameRef, bool, error) {
	if s == nil {
		return NameRef{}, false, fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	return itemNameRefByIDFromReader(s, id)
}

// ItemNameRefsByIDs 按「文件名主干即 ID」定位（单次遍历）。
func (s *ScriptSource) ItemNameRefsByIDs(ids []uint32) (map[uint32]NameRef, error) {
	if s == nil {
		return nil, fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	return itemNameRefsByIDsFromReader(s, ids)
}

// ItemNameRefsByPaths 对给定的 ID→脚本路径映射逐个定位。
func (s *ScriptSource) ItemNameRefsByPaths(paths map[uint32]string) (map[uint32]NameRef, error) {
	if s == nil {
		return nil, fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	return itemNameRefsByPathsFromReader(s, paths)
}

// LocalizedNameByID 是 ID → [name] 引用点 → 文本表的完整一趟。
func (s *ScriptSource) LocalizedNameByID(id uint32) (string, bool, error) {
	if s == nil {
		return "", false, fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	return localizedNameByIDFromReader(s, id)
}

// LocalizedNameByPath 按脚本路径取 [name] 的文本（覆盖命名脚本）。
func (s *ScriptSource) LocalizedNameByPath(scriptPath string) (string, bool, error) {
	if s == nil {
		return "", false, fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	return localizedNameByPathFromReader(s, scriptPath)
}

// MetadataCacheFile 对文本源无意义（没有 archive-meta-*.pvfc 元数据缓存），返回 ""。
// 消费方 gamedata/projection_cache.go:138 仅把它加入「保护集合」，空串经 filepath.Clean
// 变为 "."，不会匹配任何缓存文件名，行为安全。
func (s *ScriptSource) MetadataCacheFile() string { return "" }

// CompactRuntimeStrings 对文本源是 no-op（没有压缩池需要压实）。
func (s *ScriptSource) CompactRuntimeStrings() error { return nil }

// Narrow 返回一个**独立**的裁剪视图：只保留被请求的条目，并重新按「升序父索引」
// 排列本地索引——与 Archive.ReadOnlyViewIndices 的本地索引语义一致（设备懒加载按
// sort.SearchInts 绑定本地索引）。独立持有 manifest 句柄，故 Close() 不会影响父源。
//
// 若某路径不存在则返回 nil（与 Archive.Narrow 的失败语义一致，调用方据此报错）。
func (s *ScriptSource) Narrow(paths []string) Reader {
	if s == nil {
		return nil
	}
	seen := make(map[int]struct{}, len(paths))
	order := make([]int, 0, len(paths))
	for _, p := range paths {
		pos, ok := s.index.lookup(pathKey(p), s.lineAt)
		if !ok {
			return nil
		}
		if _, dup := seen[pos]; dup {
			continue
		}
		seen[pos] = struct{}{}
		order = append(order, pos)
	}
	sort.Ints(order)
	mf, err := os.Open(s.manifestPath)
	if err != nil {
		return nil
	}
	view := s.manifestView // 共享父源的 manifest 视图；子视图不持有、也不释放它
	recs := make([]indexRecord, len(order))
	vm := make(map[string]int, len(order))
	for i, p := range order {
		recs[i] = s.index.recs[p]
		line, err := manifestLineFor(view, mf, int64(recs[i].off))
		if err != nil {
			mf.Close()
			return nil
		}
		rel, _, _, ok := parseManifestDataLine(line)
		if !ok {
			mf.Close()
			return nil
		}
		vm[pathKey(rel)] = i
	}
	return &ScriptSource{
		dir:          s.dir,
		manifestPath: s.manifestPath,
		manifest:     mf,
		index:        s.index,
		tokens:       newTokenLRU(defaultTokenCacheSize),
		loadedAt:     s.loadedAt,
		viewRecs:     recs,
		viewMap:      vm,
		manifestView: view,
	}
}

// manifestLineFor 在有映射视图时切片，否则逐行 pread。
func manifestLineFor(view []byte, f *os.File, off int64) (string, error) {
	if view != nil {
		return manifestLineFromView(view, off)
	}
	return readLineAt(f, off)
}

// Narrow 保留被请求条目（复用 ReadOnlyView），返回 Reader 以进接口。
func (a *Archive) Narrow(paths []string) Reader {
	v, err := a.ReadOnlyView(paths)
	if err != nil {
		return nil
	}
	return v
}
