package pvf

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// scriptindex.go 提供 script/ 文本源的「路径 → 条目」紧凑索引。
//
// 规模约束（规格 §5.1）：manifest.tsv 实测 >460 MB、约 560 万行；全量 map[string]{dt,size}
// 会到 GB 级。这里采用**只保留定长记录**的方案：
//
//   - 内存只装 []indexRecord{hash uint64, off uint64}（16 B/条 ≈ 90 MB @5.6M），
//     按 pathHash 升序排列，二分查找 O(logN)。
//   - 条目的真实路径 / dataType / size **不常驻内存**：命中后按 off 从 manifest 上
//     随机读一行解析（一次小读）。这样既满足 ≤150 MB，也无需把 460 MB manifest 装内存。
//   - 首次打开扫描 manifest 建索引并落盘 `<scriptDir>/.pvf-sync/index.bin`；
//     后续打开直接读 index.bin（约 90 MB 顺序读，<2 s）。manifest 指纹变化即重建。
//
// 指纹与校验和：
//   - manifest 头含 `# pvf-sha256=<hex>` 时，Snapshot().Checksum 用该值（与二进制路径的
//     「内层归档 SHA256」语义对齐，规格 §5.4）。
//   - 开发期的 manifest.tsv.partial 没有 header：用 sha256(路径+size+mtime) 作稳定
//     fallback 指纹（同一文件状态稳定，内容变化即变），Checksum 用其 hex。

const (
	scriptIndexMagic     = "PVFIDX01"
	scriptIndexVersion   = uint32(1)
	scriptIndexManifestN = "manifest.tsv"
	scriptIndexMetaDir   = ".pvf-sync"
	scriptIndexCacheFile = "index.bin"
)

// indexRecord 是定长索引记录：路径哈希 + 该条目在 manifest 中的行起始字节偏移。
type indexRecord struct {
	hash uint64
	off  uint64
}

type scriptIndex struct {
	fingerprint    [32]byte
	checksum       string
	headerChecksum bool // checksum 来自 manifest 头 pvf-sha256（而非 fallback 指纹）
	manifestPath   string
	manifestSize   int64
	cacheFile      string
	recs           []indexRecord // 按 hash 升序
}

// openScriptIndex 打开脚本源目录的 manifest 并返回索引（命中 index.bin 则直接加载）。
func openScriptIndex(manifestPath string) (*scriptIndex, error) {
	info, err := os.Stat(manifestPath)
	if err != nil {
		return nil, err
	}
	fp, checksum, hasHeader, err := scriptManifestFingerprint(manifestPath, info)
	if err != nil {
		return nil, err
	}
	cachePath := filepath.Join(filepath.Dir(manifestPath), scriptIndexCacheFile)
	if recs, ok := loadScriptIndex(cachePath, fp); ok {
		return &scriptIndex{fingerprint: fp, checksum: checksum, headerChecksum: hasHeader,
			manifestPath: manifestPath, manifestSize: info.Size(), cacheFile: cachePath, recs: recs}, nil
	}
	recs, err := buildScriptIndex(manifestPath, info.Size())
	if err != nil {
		return nil, err
	}
	si := &scriptIndex{fingerprint: fp, checksum: checksum, headerChecksum: hasHeader,
		manifestPath: manifestPath, manifestSize: info.Size(), cacheFile: cachePath, recs: recs}
	// 索引是纯派生缓存：写入失败不影响正确性（下次打开重建），故忽略错误。
	_ = saveScriptIndex(cachePath, si)
	return si, nil
}

// scriptManifestFingerprint 计算 manifest 的稳定指纹与对外 Checksum；hasHeader 表示
// Checksum 来自 manifest 头的 `# pvf-sha256=`（真归档哈希），否则是 fallback 指纹。
func scriptManifestFingerprint(manifestPath string, info os.FileInfo) (fp [32]byte, checksum string, hasHeader bool, err error) {
	checksum, err = manifestHeaderChecksum(manifestPath)
	if err != nil {
		return [32]byte{}, "", false, err
	}
	hasHeader = checksum != ""
	desc := "PVFIDX1\x00" + manifestPath + "\x00" +
		strconv.FormatInt(info.Size(), 10) + "\x00" +
		strconv.FormatInt(info.ModTime().UnixNano(), 10) + "\x00"
	if hasHeader {
		desc += "hdr\x00" + checksum
	} else {
		desc += "nohdr"
	}
	fp = sha256.Sum256([]byte(desc))
	if !hasHeader {
		checksum = hex.EncodeToString(fp[:])
	}
	return fp, checksum, hasHeader, nil
}

// manifestHeaderChecksum 从 manifest 头部（# 注释行）提取 `# pvf-sha256=`。
// 未找到（开发期的 .partial）或格式非法时返回空串。
func manifestHeaderChecksum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]byte, 8192)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	for _, line := range strings.Split(string(buf[:n]), "\n") {
		line = strings.TrimRight(line, "\r")
		if !strings.HasPrefix(line, "#") {
			if line != "" {
				break // 头部结束（进入数据行）
			}
			continue
		}
		if v, ok := strings.CutPrefix(line, "# pvf-sha256="); ok {
			v = strings.TrimSpace(v)
			if isHex64(v) {
				return strings.ToLower(v), nil
			}
			return "", nil
		}
	}
	return "", nil
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// buildScriptIndex 顺序扫描 manifest，记录每条数据行的 pathHash 与行起始偏移，再按 hash 排序。
// 复制/扫描是线性的一次性成本；内存为 16 B/条（不含 manifest 本体）。
func buildScriptIndex(manifestPath string, size int64) ([]indexRecord, error) {
	f, err := os.Open(manifestPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	est := 0
	if size > 0 {
		est = int(size / 128)
	}
	recs := make([]indexRecord, 0, est)
	br := bufio.NewReaderSize(f, 1<<20)
	var off uint64
	for {
		lineStart := off
		line, err := br.ReadString('\n')
		off += uint64(len(line))
		if trimmed := strings.TrimRight(line, "\n"); trimmed != "" {
			trimmed = strings.TrimRight(trimmed, "\r")
			if trimmed != "" && trimmed[0] != '#' {
				p := trimmed
				if t := strings.IndexByte(p, '\t'); t > 0 {
					p = p[:t]
				}
				if key := pathKey(p); key != "" {
					recs = append(recs, indexRecord{hash: pathHash(key), off: lineStart})
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	slices.SortFunc(recs, func(a, b indexRecord) int {
		switch {
		case a.hash < b.hash:
			return -1
		case a.hash > b.hash:
			return 1
		case a.off < b.off:
			return -1
		case a.off > b.off:
			return 1
		default:
			return 0
		}
	})
	return recs, nil
}

// loadScriptIndex 从 index.bin 加载定长记录；magic/version/指纹任一不符即 miss。
func loadScriptIndex(cachePath string, fp [32]byte) ([]indexRecord, bool) {
	f, err := os.Open(cachePath)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 1<<20)

	var head [16]byte // magic(8) + version(4) + reserved(4)
	if _, err := io.ReadFull(br, head[:]); err != nil {
		return nil, false
	}
	if string(head[:8]) != scriptIndexMagic || binary.LittleEndian.Uint32(head[8:12]) != scriptIndexVersion {
		return nil, false
	}
	var stored [32]byte
	if _, err := io.ReadFull(br, stored[:]); err != nil {
		return nil, false
	}
	if stored != fp {
		return nil, false
	}
	var cntBuf [8]byte
	if _, err := io.ReadFull(br, cntBuf[:]); err != nil {
		return nil, false
	}
	count := binary.LittleEndian.Uint64(cntBuf[:])
	if count > 1<<32 {
		return nil, false
	}
	recs := make([]indexRecord, count)
	buf := make([]byte, 64<<10)
	for i := uint64(0); i < count; {
		want := int(count - i)
		if want > len(buf)/16 {
			want = len(buf) / 16
		}
		n := want * 16
		if _, err := io.ReadFull(br, buf[:n]); err != nil {
			return nil, false
		}
		for k := 0; k < want; k++ {
			o := k * 16
			recs[i+uint64(k)] = indexRecord{
				hash: binary.LittleEndian.Uint64(buf[o : o+8]),
				off:  binary.LittleEndian.Uint64(buf[o+8 : o+16]),
			}
		}
		i += uint64(want)
	}
	return recs, true
}

// saveScriptIndex 原子写 index.bin（.tmp → rename）。
func saveScriptIndex(cachePath string, si *scriptIndex) error {
	tmp := cachePath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 1<<20)
	var head [16]byte
	copy(head[:8], scriptIndexMagic)
	binary.LittleEndian.PutUint32(head[8:12], scriptIndexVersion)
	if _, err := bw.Write(head[:]); err != nil {
		f.Close()
		return err
	}
	if _, err := bw.Write(si.fingerprint[:]); err != nil {
		f.Close()
		return err
	}
	var cnt [8]byte
	binary.LittleEndian.PutUint64(cnt[:], uint64(len(si.recs)))
	if _, err := bw.Write(cnt[:]); err != nil {
		f.Close()
		return err
	}
	var rec [16]byte
	for i := range si.recs {
		binary.LittleEndian.PutUint64(rec[:8], si.recs[i].hash)
		binary.LittleEndian.PutUint64(rec[8:], si.recs[i].off)
		if _, err := bw.Write(rec[:]); err != nil {
			f.Close()
			return err
		}
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, cachePath); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// lookup 二分查找归一化后的路径键，返回 recs 下标。哈希冲突时逐个读 manifest 行校验原路径。
// lineAt 由调用方提供：ScriptSource 传内存视图切片，测试/独立工具可传逐行 pread。
func (si *scriptIndex) lookup(key string, lineAt func(int64) (string, error)) (int, bool) {
	if si == nil || key == "" || len(si.recs) == 0 || lineAt == nil {
		return -1, false
	}
	h := pathHash(key)
	i := 0
	if len(si.recs) > 0 {
		i = lowerBoundHash(si.recs, h)
	}
	for ; i < len(si.recs) && si.recs[i].hash == h; i++ {
		line, err := lineAt(int64(si.recs[i].off))
		if err != nil {
			continue
		}
		if p, _, _, ok := parseManifestDataLine(line); ok && pathKey(p) == key {
			return i, true
		}
	}
	return -1, false
}

func lowerBoundHash(recs []indexRecord, h uint64) int {
	return sort.Search(len(recs), func(i int) bool { return recs[i].hash >= h })
}

// parseManifestDataLine 解析一条数据行：relPath<TAB>dataType<TAB>size<TAB>mtimeTicks<TAB>sha256。
func parseManifestDataLine(line string) (relPath string, dataType int, size int, ok bool) {
	fields := strings.Split(line, "\t")
	if len(fields) < 3 || fields[0] == "" {
		return "", 0, 0, false
	}
	dt, err := strconv.Atoi(strings.TrimSpace(fields[1]))
	if err != nil {
		return "", 0, 0, false
	}
	sz, err := strconv.ParseInt(strings.TrimSpace(fields[2]), 10, 64)
	if err != nil {
		return "", 0, 0, false
	}
	if sz < 0 || sz > 1<<31 {
		return "", 0, 0, false
	}
	return fields[0], dt, int(sz), true
}

// readLineAt 从 off 处读取一行（不含换行）。行可能超过初始缓冲，按需倍增。
func readLineAt(f *os.File, off int64) (string, error) {
	if off < 0 {
		return "", fmt.Errorf("%w: negative manifest offset", ErrInvalidArchive)
	}
	buf := make([]byte, 512)
	total := 0
	for {
		if total == len(buf) {
			if len(buf) >= 1<<20 {
				return "", fmt.Errorf("%w: manifest line exceeds limit", ErrInvalidArchive)
			}
			grown := make([]byte, len(buf)*2)
			copy(grown, buf)
			buf = grown
		}
		n, err := f.ReadAt(buf[total:], off+int64(total))
		total += n
		if i := bytes.IndexByte(buf[:total], '\n'); i >= 0 {
			return strings.TrimRight(string(buf[:i]), "\r"), nil
		}
		if err != nil {
			if err == io.EOF {
				if total == 0 {
					return "", io.EOF
				}
				return strings.TrimRight(string(buf[:total]), "\r"), nil
			}
			return "", err
		}
		if n == 0 {
			return "", io.EOF
		}
	}
}
