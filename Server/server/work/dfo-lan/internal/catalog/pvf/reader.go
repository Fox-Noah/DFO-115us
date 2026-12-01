package pvf

// Reader 是消费方（internal/<域> 的导入函数与 gamedata）真正依赖的「资源读取器」接口子集。
//
// 动机：现役二进制路径用具体类型 *Archive 承载（外层保护 Script.pvf，Go 原生解壳）。
// 本改造为同一消费接口接上「script/ 文本源」读取器（*ScriptSource），使消费方无感。
//
// 接口面取自规格 §1.7 + M2 决策 1；方法签名一律以 *Archive 的实际方法集为准（go doc 核对）。
//
// 决策 1 纳入的「归档特有但仍被消费方调用」的方法（由 readercap.go 读取器化实现，
// *Archive 与 *ScriptSource 同源）：
//   - CTP：12 处生产调用（adventure/catalog/loot/extradrop/oracleresearch）；文本源经 ReadRaw+ReadCTP。
//   - StringTables / LocalizedText / ItemNameRef*：经 Tokens/ReadText；文本源同源可用。
//   - Narrow(paths) Reader：替代 ReadOnlyView*（后者返回具体 *Archive，无法进接口）；
//     Archive.Narrow 调 ReadOnlyView，ScriptSource.Narrow 返回自身。
//   - MetadataCacheFile：ScriptSource 返回 ""（无 archive-meta 缓存；消费方 protectCache 安全）。
//   - CompactRuntimeStrings：ScriptSource no-op。
//
// 仍有意排除（零生产调用 / 二进制解析器内部机制，接口不表达）：
//   - ReadOnlyView / ReadOnlyViewIndices：返回 *Archive（消费方改用 Narrow）。
//   - Bytes / Reader：返回单一后备字节流（文本源无单流）。
//   - CanReadFileData / PreloadAll / PoolBytes / DistinctStrings / TokenTypeHistogram /
//     IterateStringRefs / Localize / SampleTokenStrings / MetadataCacheStats：二进制内部机制。
type Reader interface {
	// ── 条目定位 ──
	FindFile(relativePath string) (File, bool)
	FindFileIndex(relativePath string) int
	FileCount() int
	FileInfo(index int) (File, error)
	Files() []File
	IterateFiles(fn func(File) error) error
	IterateFilesUnder(prefix string, visit func(File) error) error

	// ── 条目读取 ──
	ReadRaw(relativePath string) ([]byte, error)
	ReadText(relativePath string) (string, error)
	FileRaw(idx int) ([]byte, error)
	FileText(idx int) (string, error)

	// ── 单元格（消费方主接口）──
	Tokens(path string) ([]Token, error)
	TokensFromRaw(raw []byte) ([]Token, error)

	// ── 字符串池解析（文本源经 sidecar；缺失返回 ""）──
	ResolveString(magicOffset int) string

	// ── 归档特有但消费方在用的能力（决策 1）──
	CTP(path string) (*CTPTable, error)
	StringTables() (map[int]string, error)
	LocalizedText(ref LocalizedRef) (string, bool, error)
	ItemNameRef(scriptPath string) (NameRef, bool, error)
	ItemNameRefByID(id uint32) (NameRef, bool, error)
	ItemNameRefsByIDs(ids []uint32) (map[uint32]NameRef, error)
	ItemNameRefsByPaths(paths map[uint32]string) (map[uint32]NameRef, error)
	Narrow(paths []string) Reader
	MetadataCacheFile() string
	CompactRuntimeStrings() error

	// ── 元信息与生命周期 ──
	Snapshot() ArchiveSnapshot
	Format() ArchiveFormat
	ReadError() error
	ReleaseReadCaches()
	Close() error
}

// 编译期断言：现役二进制归档与文本源都必须满足 Reader。
var (
	_ Reader = (*Archive)(nil)
	_ Reader = (*ScriptSource)(nil)
)
