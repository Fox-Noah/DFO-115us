package pvf

import (
	"bufio"
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// scriptsource.go 实现「服务端直读 script/ 文本源」的读取器（里程碑 1/2）。
//
// 它把 unpack-script 导出的 `script/` 目录（type-1 为经典脚本文本，其余为原始字节）
// 表现为规格 §1.7 的 Reader 接口，是服务端运行路径的**唯一数据源**。
//
// 与二进制路径的语义对齐（规格 §3）：
//   - 非 type-1：磁盘内容就是归档条目原字节，ReadRaw/ReadText 逐字节同源（§3.3）。
//   - type-1：磁盘是经典文本，Tokens()/TokensFromRaw() 用 ParseScriptText 还原单元格；
//     ReadRaw() 返回文本文件字节（源身份 = 文本字节 SHA256，决策 3）；
//     ReadText() 复刻现役 decodeScript 的渲染（空格分隔、\n 换行、%.2f、丢弃 0x08）。
//
// M2 收敛（决策 2/3）：
//   - Type 10 (0x0A) 的池偏移经 `<dir>/.pvf-sync/pools.bin` sidecar 解析（ResolveString）。
//   - type-1 的 ResolveString 消费方（bakal/legion）在 sidecar 可用时零改动恢复语义。

// FormatScriptSource 标识 script/ 文本源（区别于二进制 nkpi 归档格式）。
const FormatScriptSource ArchiveFormat = "script_source"

var (
	// ErrScriptTextNoRaw 保留作为历史语义标记；M2 起 ReadRaw(type-1) 返回磁盘文本字节，
	// 不再返回该错误（源身份口径 = 文本文件字节 SHA256）。
	ErrScriptTextNoRaw = errors.New("pvf: type-1 script has no raw byte form in the text source")
	// ErrScriptSourceUnsupported 表示该操作在文本源下不可用。
	ErrScriptSourceUnsupported = errors.New("pvf: operation is not supported by the script text source")
)

const defaultTokenCacheSize = 2048

// ScriptSource 是「script/ 文本源」读取器，实现 Reader。
type ScriptSource struct {
	dir          string
	manifestPath string
	manifest     *os.File
	index        *scriptIndex
	tokens       *tokenLRU
	loadedAt     time.Time
	closed       atomic.Bool

	// 字符串池 sidecar（决策 2）：懒加载，仅供 ResolveString 解析 Type 10 (0x0A) 偏移。
	pools       atomic.Pointer[runtimeStringPools]
	poolsOnce   sync.Once
	poolsWarned atomic.Bool

	// 子视图（Narrow 产物）：非 nil 时条目集合被裁剪，独立持有 manifest 句柄；
	// viewRecs 按「升序父索引」排列（与 Archive.ReadOnlyViewIndices 的本地索引语义一致），
	// viewMap 供 FindFile 在子集内按路径定位。
	viewRecs []indexRecord
	viewMap  map[string]int

	// 读取统计（诊断用；DFO_PVF_READ_STATS 开启时在释放缓存时打印一行）。
	// files/bytes 统计真实落盘的条目读取，tokenHits/Misses 统计脚本解析缓存命中。
	stats sourceReadStats
	// manifestView 是把 manifest.tsv 整份读进内存的视图（读取失败时为 nil，回退逐行 pread）。
	// manifest.tsv 有 5~6 百万行、约 1GB；逐条 pread 每次都要一次 512B 系统调用，
	// 在启动剖析里占了约 16s 的纯 syscall 时间。读进内存之后按偏移切行是纯内存操作。
	manifestView []byte
}

type sourceReadStats struct {
	files       atomic.Int64
	bytes       atomic.Int64
	lineReads   atomic.Int64
	tokenHits   atomic.Int64
	tokenMisses atomic.Int64
}

// OpenScripts 打开 script 文本源目录。
//
// manifest 优先取 `<scriptDir>/.pvf-sync/manifest.tsv`（完成态，带 pvf-sha256 头）；
// 开发期回退到 `manifest.tsv.partial`（无头，用稳定 fallback 指纹）。
// 索引缓存落在 `<scriptDir>/.pvf-sync/index.bin`。
func OpenScripts(scriptDir string) (*ScriptSource, error) {
	dir := strings.TrimSpace(scriptDir)
	if dir == "" {
		return nil, ErrPathRequired
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("pvf: script source %q is not a directory", abs)
	}
	metaDir := filepath.Join(abs, scriptIndexMetaDir)
	manifestPath := filepath.Join(metaDir, scriptIndexManifestN)
	if _, err := os.Stat(manifestPath); err != nil {
		partial := manifestPath + ".partial"
		if _, perr := os.Stat(partial); perr == nil {
			manifestPath = partial
		} else {
			return nil, fmt.Errorf("pvf: script manifest not found under %s: %w", metaDir, err)
		}
	}
	idx, err := openScriptIndex(manifestPath)
	if err != nil {
		return nil, err
	}
	// 只读打开 manifest，仅用于按条目的行偏移随机读取；Go 在 Windows 以
	// FILE_SHARE_READ|WRITE|DELETE 打开，因此不会阻塞 sync-script 的原子替换。
	mf, err := os.Open(manifestPath)
	if err != nil {
		return nil, err
	}
	src := &ScriptSource{
		dir:          abs,
		manifestPath: manifestPath,
		manifest:     mf,
		index:        idx,
		tokens:       newTokenLRU(defaultTokenCacheSize),
		loadedAt:     time.Now().UTC(),
	}
	// manifest 视图失败不是错误：逐行 pread 的回退路径语义完全一致，只是慢一些。
	if view, vErr := loadManifestView(manifestPath); vErr == nil {
		src.manifestView = view
	}
	return src, nil
}

// ── 条目定位 ──────────────────────────────────────────────────────────

func (s *ScriptSource) FindFile(relativePath string) (File, bool) {
	if s == nil {
		return File{}, false
	}
	pos, ok := s.locate(relativePath)
	if !ok {
		return File{}, false
	}
	f, err := s.fileAt(pos)
	if err != nil {
		return File{}, false
	}
	return f, true
}

func (s *ScriptSource) FindFileIndex(relativePath string) int {
	if s == nil {
		return -1
	}
	pos, ok := s.locate(relativePath)
	if !ok {
		return -1
	}
	return pos
}

// locate 返回条目在**当前视图**内的位置：根视图 = 父（hash 序）索引位置；
// 子视图 = 裁剪后按「升序父索引」排列的位置（供设备懒加载按索引绑定）。
func (s *ScriptSource) locate(relativePath string) (int, bool) {
	key := pathKey(relativePath)
	if s.viewRecs != nil {
		pos, ok := s.viewMap[key]
		return pos, ok
	}
	return s.index.lookup(key, s.lineAt)
}

// lineAt 读取 manifest 第 off 字节处的一行：有内存视图时纯切片，否则回退逐行 pread。
func (s *ScriptSource) lineAt(off int64) (string, error) {
	if s.manifestView != nil {
		s.stats.lineReads.Add(1)
		return manifestLineFromView(s.manifestView, off)
	}
	s.stats.lineReads.Add(1)
	return readLineAt(s.manifest, off)
}

// manifestLineFromView 从只读映射里切出一行（manifest 是纯数据行 + 头行，不含 NUL）。
func manifestLineFromView(view []byte, off int64) (string, error) {
	if off < 0 || off >= int64(len(view)) {
		return "", fmt.Errorf("%w: manifest offset %d out of mapped range", ErrInvalidArchive, off)
	}
	rest := view[off:]
	end := 0
	for end < len(rest) && rest[end] != '\n' {
		end++
	}
	line := rest[:end]
	if n := len(line); n > 0 && line[n-1] == '\r' {
		line = line[:n-1]
	}
	return string(line), nil
}

func (s *ScriptSource) FileCount() int {
	if s == nil || s.index == nil {
		return 0
	}
	if s.viewRecs != nil {
		return len(s.viewRecs)
	}
	return len(s.index.recs)
}

func (s *ScriptSource) FileInfo(index int) (File, error) {
	if err := s.ReadError(); err != nil {
		return File{}, err
	}
	return s.fileAt(index)
}

func (s *ScriptSource) Files() []File {
	if s == nil || s.FileCount() == 0 {
		return nil
	}
	out := make([]File, 0, s.FileCount())
	// 与 IterateFiles 同源：根视图下顺序流式扫描 manifest（非逐条目随机读）。
	_ = s.IterateFiles(func(f File) error {
		out = append(out, f)
		return nil
	})
	return out
}

// IterateFiles 遍历**当前视图**内的全部条目。
//
// 根视图下不再逐条目随机读 manifest —— 那是 5650632 次 ReadAt（实测 60~85s）。
// 改为顺序流式扫描 manifest 一次（≈ 数秒），条目顺序 = manifest 行序（即归档序，
// 与二进制 Archive 的文件序一致）。每条目的 Index 仍取其在哈希序索引中的位置，
// 从而 FileInfo(Index)/FileText(Index) 的语义完全不变。
func (s *ScriptSource) IterateFiles(fn func(File) error) error {
	if s == nil || fn == nil {
		return fmt.Errorf("invalid script file iterator")
	}
	if err := s.ReadError(); err != nil {
		return err
	}
	if s.viewRecs != nil {
		for i := 0; i < len(s.viewRecs); i++ {
			f, err := s.fileAt(i)
			if err != nil {
				return err
			}
			if err := fn(f); err != nil {
				return err
			}
		}
		return nil
	}
	return s.iterateManifest("", fn)
}

// IterateFilesUnder 遍历当前视图内位于 prefix 子树下的条目。
//
// 根视图下走 iterateManifest 的单次顺序扫描并按前缀过滤（前缀归一化后比较，语义与
// 旧的「全量遍历 + HasPrefix」完全一致）；子视图条目集合本就有界，沿用逐条目过滤。
func (s *ScriptSource) IterateFilesUnder(prefix string, visit func(File) error) error {
	if s == nil || visit == nil {
		return fmt.Errorf("invalid script file iterator")
	}
	key := pathKey(prefix)
	if key == "" {
		return s.IterateFiles(visit)
	}
	if s.viewRecs != nil {
		return s.IterateFiles(func(f File) error {
			if strings.HasPrefix(pathKey(f.ArchivePath), key+"/") {
				return visit(f)
			}
			return nil
		})
	}
	return s.iterateManifest(key, visit)
}

// iterateManifest 顺序流式扫描 manifest，对每条数据行构造 File 并回调。
//
// prefixKey == "" 表示全部条目；否则只回调 pathKey 以 `prefixKey+"/"` 开头的条目。
// 索引命中用「哈希 + 行起始偏移」二分定位：偏移唯一，故能精确还原该条目在哈希序索引
// 中的下标。极端情况下（索引与 manifest 不同步）回退到 index.lookup 的单次随机读，保证不漏条目。
// 本函数只在根视图运行，故兜底直接查哈希索引即可（子视图有独立映射）。
func (s *ScriptSource) iterateManifest(prefixKey string, fn func(File) error) error {
	f, err := os.Open(s.manifestPath)
	if err != nil {
		return err
	}
	defer f.Close()

	prefix := ""
	if prefixKey != "" {
		prefix = prefixKey + "/"
	}
	br := bufio.NewReaderSize(f, 1<<20)
	var off uint64
	for {
		line, rerr := br.ReadString('\n')
		lineStart := off
		off += uint64(len(line))
		if line != "" {
			trimmed := strings.TrimRight(line, "\r\n")
			if trimmed != "" && trimmed[0] != '#' {
				if rel, dt, size, ok := parseManifestFields(trimmed); ok {
					// 归一化只算一次：norm 用于 ArchivePath，key 只是它的小写形式。
					norm := normalizePath(rel)
					if norm != "" {
						key := strings.ToLower(norm)
						if prefix == "" || strings.HasPrefix(key, prefix) {
							pos := s.indexPosition(pathHash(key), lineStart)
							if pos < 0 {
								// 索引与 manifest 万一不同步时的兜底：单次定位，保证不漏条目。
								if p, found := s.index.lookup(key, s.lineAt); found {
									pos = p
								}
							}
							if pos >= 0 {
								dir, name := splitArchivePath(norm)
								if err := fn(File{Index: pos, Path: dir, Name: name, ArchivePath: norm, DataType: dt, Size: size}); err != nil {
									return err
								}
							}
						}
					}
				}
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				return nil
			}
			return rerr
		}
	}
}

// indexPosition 在哈希序索引里定位「哈希 + 行偏移」完全匹配的记录下标。
// recs 按 (hash, off) 升序，故同哈希段内偏移也升序，可提前结束。
// 手写二分（不用 sort.Search 闭包）：单条全量扫描要调用 565 万次，闭包开销可观。
func (s *ScriptSource) indexPosition(hash, lineStart uint64) int {
	recs := s.index.recs
	lo, hi := 0, len(recs)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if recs[mid].hash < hash {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	for i := lo; i < len(recs) && recs[i].hash == hash; i++ {
		switch {
		case recs[i].off == lineStart:
			return i
		case recs[i].off > lineStart:
			return -1
		}
	}
	return -1
}

// parseManifestFields 从一条数据行中取出 relPath / dataType / size，不分配 []string。
// 校验口径与 parseManifestDataLine 一致（至少 3 段、非空路径、size ∈ [0, 2^31)）。
func parseManifestFields(line string) (relPath string, dataType, size int, ok bool) {
	t0 := strings.IndexByte(line, '\t')
	if t0 <= 0 {
		return "", 0, 0, false
	}
	rest := line[t0+1:]
	t1 := strings.IndexByte(rest, '\t')
	if t1 < 0 {
		return "", 0, 0, false
	}
	dt, err := strconv.Atoi(strings.TrimSpace(rest[:t1]))
	if err != nil {
		return "", 0, 0, false
	}
	tail := rest[t1+1:]
	t2 := strings.IndexByte(tail, '\t')
	if t2 < 0 {
		t2 = len(tail)
	}
	sz, err := strconv.ParseInt(strings.TrimSpace(tail[:t2]), 10, 64)
	if err != nil || sz < 0 || sz > 1<<31 {
		return "", 0, 0, false
	}
	return line[:t0], dt, int(sz), true
}

// ── 条目读取 ──────────────────────────────────────────────────────────

// ReadRaw 返回条目原始字节。非 type-1 逐字节等于归档条目（规格 §3.3）；
// type-1 返回磁盘上的经典脚本文本字节（源身份口径 = 文本文件字节的 SHA256，见 rawAt）。
func (s *ScriptSource) ReadRaw(relativePath string) ([]byte, error) {
	f, ok := s.FindFile(relativePath)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrFileNotFound, relativePath)
	}
	return s.rawAt(f)
}

func (s *ScriptSource) FileRaw(idx int) ([]byte, error) {
	f, err := s.fileAt(idx)
	if err != nil {
		return nil, err
	}
	return s.rawAt(f)
}

// rawAt 返回条目原始字节。
//
//   - 非 type-1：磁盘内容逐字节等于归档条目（规格 §3.3），直接读取。
//   - type-1：磁盘就是经典脚本文本，返回**文本文件字节**。这样 ReadScript 的
//     `sha256(ReadRaw)`（源身份）在文本源下语义 = 文本文件字节的 SHA256（决策 3），
//     且 `TokensFromRaw(raw)`（文本源逐字节 ParseScriptText）同源可用。
//     注意：该哈希与二进制侧「单元格字节」的哈希不同，禁止跨源比较（P11）。
func (s *ScriptSource) rawAt(f File) ([]byte, error) {
	return s.readEntryFile(f.ArchivePath)
}

// readEntryFile 读取脚本源目录里的单个条目文件，并记账（诊断统计）。
// 条目是磁盘上的独立小文件：一次 open+read+close 约十几微秒，几十万次就成秒级开销。
func (s *ScriptSource) readEntryFile(archivePath string) ([]byte, error) {
	s.stats.files.Add(1)
	raw, err := os.ReadFile(s.absPath(archivePath))
	if err == nil {
		s.stats.bytes.Add(int64(len(raw)))
	}
	return raw, err
}

func (s *ScriptSource) ReadText(relativePath string) (string, error) {
	f, ok := s.FindFile(relativePath)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrFileNotFound, relativePath)
	}
	return s.textAt(f)
}

func (s *ScriptSource) FileText(idx int) (string, error) {
	f, err := s.fileAt(idx)
	if err != nil {
		return "", err
	}
	return s.textAt(f)
}

func (s *ScriptSource) textAt(f File) (string, error) {
	switch f.DataType {
	case 1:
		tokens, err := s.tokensFor(f)
		if err != nil {
			return "", err
		}
		return renderScriptText(tokens), nil
	case 3:
		raw, err := s.readEntryFile(f.ArchivePath)
		if err != nil {
			return "", err
		}
		return decodeUTF16LE(raw), nil
	default:
		return "", nil
	}
}

// ── 单元格（消费方主接口）───────────────────────────────────────────

func (s *ScriptSource) Tokens(path string) ([]Token, error) {
	f, ok := s.FindFile(path)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrFileNotFound, path)
	}
	if f.DataType != 1 {
		return nil, fmt.Errorf("entry %s is not a script", path) // 与二进制 Tokens 报错文本一致
	}
	return s.tokensFor(f)
}

// TokensFromRaw 在文本源下把「已读脚本原文」解析为单元格。注意语义差异：
// 二进制侧入参是 5 字节单元格字节流（要求 len%5==0），文本源入参是经典脚本 UTF-8 文本。
// 消费方若走 ReadRaw+TokensFromRaw：文本源下 type-1 的 ReadRaw 会先返回 ErrScriptTextNoRaw，
// 需在 M2 审计调用方后改用 Tokens。
func (s *ScriptSource) TokensFromRaw(raw []byte) ([]Token, error) {
	return ParseScriptText(raw)
}

// ResolveString 解析 Type 10 (0x0A) 等 RAW token 携带的字符串池偏移。
//
// 文本源没有内嵌池，改为懒加载 `<scriptDir>/.pvf-sync/pools.bin`（决策 2 的 sidecar），
// 加载后用与二进制完全相同的 runtimeStringPools.resolve 解析，逐字节同源。
// sidecar 缺失/过期时返回 ""，并通过一次性 stderr 警告显式暴露（不静默返回错误数据）。
func (s *ScriptSource) ResolveString(magicOffset int) string {
	if s == nil || magicOffset < 0 {
		return ""
	}
	if pools := s.ensurePools(); pools != nil {
		return pools.resolve(magicOffset)
	}
	return ""
}

// LoadPools 直接注入池字节（不落盘），供测试/离线校验使用。
func (s *ScriptSource) LoadPools(strA, strW []byte) error {
	if s == nil {
		return fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	if len(strA) == 0 && len(strW) == 0 {
		return fmt.Errorf("%w: empty string pools", ErrScriptSourceUnsupported)
	}
	s.pools.Store(newRuntimeStringPools(append([]byte(nil), strA...), append([]byte(nil), strW...)))
	return nil
}

// ensurePools 懒加载 sidecar；过期或缺失时自动按现役客户端 PVF 重建（与 dfo-tool pvfpools
// 同源导出路径），重建失败才退化为停用 + 一次性告警。只尝试一次。
//
// 自动重建的必要性：每次 sync 重建 Script.pvf 都会换代清单头校验和，sidecar 随之过期；
// 若只告警停用，Type10(0x0A) 消费方（bakal/legion）解析失败会让启动以
// "source phase transition missing" 致命退出（2026-10-14 实况）。
func (s *ScriptSource) ensurePools() *runtimeStringPools {
	if p := s.pools.Load(); p != nil {
		return p
	}
	s.poolsOnce.Do(func() {
		path := filepath.Join(s.dir, scriptIndexMetaDir, "pools.bin")
		pvfSHA, pools, err := LoadPoolSidecar(path)
		if err != nil || s.poolsSidecarStale(pvfSHA) {
			state := fmt.Sprintf("不可用（%s：%v）", path, err)
			if err == nil {
				state = fmt.Sprintf("已过期（sidecar=%s manifest=%s）", pvfSHA, s.index.checksum)
			}
			if sha, ok := s.rebuildPoolsSidecar(path); ok {
				fmt.Fprintf(os.Stderr, "pvf: 字符串池 sidecar %s；已按现役客户端 PVF 自动重建（来源 sha=%s…）\n", state, sha[:12])
				pvfSHA, pools, err = LoadPoolSidecar(path)
			}
			if err != nil || s.poolsSidecarStale(pvfSHA) {
				s.warnPools(fmt.Sprintf("字符串池 sidecar %s，自动重建未成功或结果仍不可用；ResolveString 返回空，Type10(0x0A) 消费方（bakal/legion）将失效；请运行 dfo-tool pvfpools 生成", state))
				return
			}
		}
		s.pools.Store(pools)
	})
	return s.pools.Load()
}

// poolsSidecarStale 判断 sidecar 的来源 sha 是否与清单头校验和不一致（不一致即需重建）。
func (s *ScriptSource) poolsSidecarStale(pvfSHA string) bool {
	return pvfSHA != "" && s.index != nil && s.index.headerChecksum &&
		!strings.EqualFold(pvfSHA, s.index.checksum)
}

// rebuildPoolsSidecar 用现役客户端 PVF 重建 sidecar（与 dfo-tool pvfpools 同一导出路径）。
// 现役 PVF 取 DFO_PVF_ARCHIVE，缺省取 scriptDir 同级的 Script.pvf；任一环节失败返回 ok=false。
func (s *ScriptSource) rebuildPoolsSidecar(outPath string) (string, bool) {
	pvfPath := strings.TrimSpace(os.Getenv("DFO_PVF_ARCHIVE"))
	if pvfPath == "" {
		pvfPath = filepath.Join(filepath.Dir(s.dir), "Script.pvf")
	}
	info, err := os.Stat(pvfPath)
	if err != nil || info.IsDir() {
		return "", false
	}
	a, err := OpenReadOnly(Options{Path: pvfPath, MaxBytes: 2 << 30, ClientDir: filepath.Dir(pvfPath)}, "")
	if err != nil {
		return "", false
	}
	defer a.Close()
	sha, err := sha256FileHex(pvfPath)
	if err != nil {
		return "", false
	}
	if _, err := a.WritePoolSidecar(outPath, sha); err != nil {
		return "", false
	}
	return sha, true
}

// sha256FileHex 流式计算文件 SHA256（小写 hex，与 manifest 头 pvf-sha256 / pvfpools 口径一致）。
func sha256FileHex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, f, make([]byte, 1<<20)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *ScriptSource) warnPools(msg string) {
	if s.poolsWarned.CompareAndSwap(false, true) {
		fmt.Fprintf(os.Stderr, "pvf: %s\n", msg)
	}
}

// ── 元信息与生命周期 ─────────────────────────────────────────────────

func (s *ScriptSource) Snapshot() ArchiveSnapshot {
	if s == nil {
		return ArchiveSnapshot{}
	}
	return ArchiveSnapshot{
		Format:    FormatScriptSource,
		Path:      s.dir,
		Size:      s.index.manifestSize,
		Checksum:  s.index.checksum,
		LoadedAt:  s.loadedAt.Format(rfc3339Nano),
		FileCount: s.FileCount(),
	}
}

func (s *ScriptSource) Format() ArchiveFormat {
	if s == nil {
		return ""
	}
	return FormatScriptSource
}

func (s *ScriptSource) ReadError() error {
	if s == nil || s.closed.Load() {
		return fmt.Errorf("%w: script source is closed", ErrInvalidArchive)
	}
	return nil
}

func (s *ScriptSource) ReleaseReadCaches() {
	if s == nil || s.tokens == nil {
		return
	}
	s.reportReadStats()
	s.tokens.clear()
}

// reportReadStats 在 DFO_PVF_READ_STATS 开启时打一行读取统计（诊断启动耗时用）。
func (s *ScriptSource) reportReadStats() {
	if os.Getenv("DFO_PVF_READ_STATS") == "" {
		return
	}
	log.Printf("script source read stats: entryReads=%d bytes=%d manifestLines=%d tokenHits=%d tokenMisses=%d",
		s.stats.files.Load(), s.stats.bytes.Load(), s.stats.lineReads.Load(),
		s.stats.tokenHits.Load(), s.stats.tokenMisses.Load())
}

func (s *ScriptSource) Close() error {
	if s == nil {
		return nil
	}
	var err error
	if s.closed.CompareAndSwap(false, true) {
		s.ReleaseReadCaches()
		// 视图只是普通切片：其它视图（Narrow 产物）可能还在共享它，交给 GC 回收。
		s.manifestView = nil
		if s.manifest != nil {
			err = s.manifest.Close()
		}
	}
	return err
}

// ── 内部工具 ─────────────────────────────────────────────────────────

func (s *ScriptSource) absPath(archivePath string) string {
	return filepath.Join(s.dir, filepath.FromSlash(archivePath))
}

func (s *ScriptSource) fileAt(pos int) (File, error) {
	if s.viewRecs != nil {
		if pos < 0 || pos >= len(s.viewRecs) {
			return File{}, fmt.Errorf("%w: file index %d", ErrFileNotFound, pos)
		}
		line, err := s.lineAt(int64(s.viewRecs[pos].off))
		if err != nil {
			return File{}, err
		}
		rel, dt, size, ok := parseManifestDataLine(line)
		if !ok {
			return File{}, fmt.Errorf("%w: malformed manifest line at %d", ErrInvalidArchive, pos)
		}
		norm := normalizePath(rel)
		dir, name := splitArchivePath(norm)
		return File{Index: pos, Path: dir, Name: name, ArchivePath: norm, DataType: dt, Size: size}, nil
	}
	if pos < 0 || pos >= len(s.index.recs) {
		return File{}, fmt.Errorf("%w: file index %d", ErrFileNotFound, pos)
	}
	line, err := s.lineAt(int64(s.index.recs[pos].off))
	if err != nil {
		return File{}, err
	}
	rel, dt, size, ok := parseManifestDataLine(line)
	if !ok {
		return File{}, fmt.Errorf("%w: malformed manifest line at %d", ErrInvalidArchive, pos)
	}
	norm := normalizePath(rel)
	dir, name := splitArchivePath(norm)
	return File{Index: pos, Path: dir, Name: name, ArchivePath: norm, DataType: dt, Size: size}, nil
}

func (s *ScriptSource) tokensFor(f File) ([]Token, error) {
	if f.DataType != 1 {
		return nil, fmt.Errorf("entry %s is not a script", f.ArchivePath)
	}
	key := pathKey(f.ArchivePath)
	if cached, ok := s.tokens.get(key); ok {
		s.stats.tokenHits.Add(1)
		return cached, nil
	}
	s.stats.tokenMisses.Add(1)
	raw, err := s.readEntryFile(f.ArchivePath)
	if err != nil {
		return nil, err
	}
	tokens, err := ParseScriptText(raw)
	if err != nil {
		return nil, err
	}
	s.tokens.put(key, tokens)
	return tokens, nil
}

func splitArchivePath(norm string) (dir, name string) {
	if i := strings.LastIndexByte(norm, '/'); i >= 0 {
		return norm[:i], norm[i+1:]
	}
	return "", norm
}

// renderScriptText 逐字节复刻现役 Archive.decodeScript 的渲染（规格 §3.4）：
// int "%d "；float "%.2f "；0x03 独立成行（换行 + str + 换行）；0x05 输出换行后的占位串；
// 0x06 反引号串（反引号 + str + 反引号 + 空格）；0x07 同 0x05 形式；0x08 静默丢弃；其余不输出。
// Type 3/6 的字符串取自解析出的 Token.Text（等价于二进制侧 resolveString 的结果）。
func renderScriptText(tokens []Token) string {
	if len(tokens) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(tokens) * 8)
	for _, t := range tokens {
		switch t.Type {
		case 0:
			fmt.Fprintf(&b, "%d ", t.Value)
		case 2:
			fmt.Fprintf(&b, "%.2f ", math.Float32frombits(uint32(t.Value)))
		case 3:
			b.WriteByte('\n')
			b.WriteString(t.Text)
			b.WriteByte('\n')
		case 5:
			b.WriteByte('\n')
			b.WriteString("{5=``}")
		case 6:
			b.WriteByte('`')
			b.WriteString(t.Text)
			b.WriteString("` ")
		case 7:
			b.WriteByte('\n')
			b.WriteString("{7=``}")
		}
	}
	return b.String()
}

// ── 进程内 Token LRU（ReleaseReadCaches 清空）─────────────────────────

type tokenLRU struct {
	mu    sync.Mutex
	cap   int
	order *list.List
	items map[string]*list.Element
}

type tokenLRUEntry struct {
	key    string
	tokens []Token
}

func newTokenLRU(capacity int) *tokenLRU {
	if capacity <= 0 {
		capacity = defaultTokenCacheSize
	}
	return &tokenLRU{cap: capacity, order: list.New(), items: make(map[string]*list.Element)}
}

func (c *tokenLRU) get(key string) ([]Token, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.items[key]; ok {
		c.order.MoveToFront(e)
		return e.Value.(*tokenLRUEntry).tokens, true
	}
	return nil, false
}

func (c *tokenLRU) put(key string, tokens []Token) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.items[key]; ok {
		e.Value.(*tokenLRUEntry).tokens = tokens
		c.order.MoveToFront(e)
		return
	}
	e := c.order.PushFront(&tokenLRUEntry{key: key, tokens: tokens})
	c.items[key] = e
	for c.order.Len() > c.cap {
		back := c.order.Back()
		if back == nil {
			break
		}
		c.order.Remove(back)
		delete(c.items, back.Value.(*tokenLRUEntry).key)
	}
}

func (c *tokenLRU) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.order.Init()
	c.items = make(map[string]*list.Element)
}
