package pvf

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// scriptcrosscheck_test.go 是「二进制 Tokens vs 文本 Tokens」逐单元格等价交叉验证（规格 §4）。
//
// 门控（三者都设置才运行，否则 Skip）：
//
//	DFO_SCRIPTSRC_CROSSCHECK=1
//	DFO_SCRIPTSRC_DIR=<scriptDir>            例：./script
//	DFO_CROSSCHECK_PVF=<client>/Script.pvf   例：./Script.pvf
//
// 由于 `script/` 可能正在写入（unpack 进行中），只抽取 mtime 早于当前 10 分钟的文件。
// 样本按规格 §4.2 分类各 ≥target；输出 LOSSY-OK / MISMATCH 计数与样例。0 MISMATCH 为通过。

const crossDefaultTarget = 200
const crossDefaultMaxScan = 400000

// crossInt 读取整型 env 覆盖（>0 生效），便于在繁忙机器上先跑小样本。
func crossInt(name string, def int) int {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func TestScriptSourceCrossCheck(t *testing.T) {
	if os.Getenv("DFO_SCRIPTSRC_CROSSCHECK") != "1" {
		t.Skip("set DFO_SCRIPTSRC_CROSSCHECK=1 (with DFO_SCRIPTSRC_DIR and DFO_CROSSCHECK_PVF) to run")
	}
	scriptDir := strings.TrimSpace(os.Getenv("DFO_SCRIPTSRC_DIR"))
	pvfPath := strings.TrimSpace(os.Getenv("DFO_CROSSCHECK_PVF"))
	if scriptDir == "" || pvfPath == "" {
		t.Skip("DFO_SCRIPTSRC_DIR and DFO_CROSSCHECK_PVF are required")
	}
	target := crossInt("DFO_SCRIPTSRC_CROSS_TARGET", crossDefaultTarget)
	candidates := crossInt("DFO_SCRIPTSRC_CROSS_CANDIDATES", crossDefaultMaxScan)

	src, err := OpenScripts(scriptDir)
	if err != nil {
		t.Fatalf("OpenScripts(%s): %v", scriptDir, err)
	}
	defer src.Close()

	bin, err := OpenReadOnly(Options{Path: pvfPath, MaxBytes: 2 << 30, ClientDir: filepath.Dir(pvfPath)}, "")
	if err != nil {
		t.Fatalf("OpenReadOnly(%s): %v", pvfPath, err)
	}
	defer bin.Close()
	t.Logf("binary source: format=%s files=%d checksum=%s", bin.Format(), bin.FileCount(), bin.Snapshot().Checksum)

	manifestPath := locateManifest(scriptDir)
	if manifestPath == "" {
		t.Fatalf("no manifest under %s/.pvf-sync", scriptDir)
	}
	t.Logf("text source: manifest=%s checksum=%s files=%d", filepath.Base(manifestPath), src.Snapshot().Checksum, src.FileCount())

	selected, counts := sampleCrossCheck(t, scriptDir, src, candidates, target)
	t.Logf("sampled %d paths; buckets=%v", len(selected), counts)

	var ok, lossy, poolChecked int
	var mismatches []string
	dtCounts := map[int]int{}
	for _, path := range selected {
		if f, ok := src.FindFile(path); ok {
			dtCounts[f.DataType]++
		}
		status, detail, pools := crossCompareOne(bin, src, path)
		poolChecked += pools
		switch {
		case status == crossOK:
			ok++
		case status == crossLossy:
			lossy++
			t.Logf("LOSSY-OK %s: %s", path, detail)
		default:
			mismatches = append(mismatches, fmt.Sprintf("%s: %s", path, detail))
		}
	}
	t.Logf("sampled dataType histogram: %v", dtCounts)
	t.Logf("pool resolve offsets checked: %d", poolChecked)
	t.Logf("cross-check result: OK=%d LOSSY-OK=%d MISMATCH=%d", ok, lossy, len(mismatches))
	for i, m := range mismatches {
		if i >= 20 {
			t.Logf("... and %d more mismatches", len(mismatches)-20)
			break
		}
		t.Errorf("MISMATCH %s", m)
	}
	if len(mismatches) > 0 {
		t.Fatalf("%d MISMATCH found", len(mismatches))
	}
}

type crossStatus int

const (
	crossOK crossStatus = iota
	crossLossy
	crossMismatch
)

func locateManifest(scriptDir string) string {
	metaDir := filepath.Join(scriptDir, scriptIndexMetaDir)
	full := filepath.Join(metaDir, scriptIndexManifestN)
	if _, err := os.Stat(full); err == nil {
		return full
	}
	partial := full + ".partial"
	if _, err := os.Stat(partial); err == nil {
		return partial
	}
	return ""
}

// sampleCrossCheck 从已建索引中按固定步长抽样（hash 序，路径分布接近随机），
// 按扩展名与语义特征分桶，只取 mtime 早于 10 分钟的文件（避免抽到仍在写入中的文件）。
func sampleCrossCheck(t *testing.T, scriptDir string, src *ScriptSource, candidates, target int) ([]string, map[string]int) {
	t.Helper()
	limits := map[string]int{
		"act": target, "tags": target, "strings": target,
		"tables": target, "other": target, "raw": target,
		"type8": target, "type10": target, "special": target, "empty": target, "numstr": target,
	}
	counts := map[string]int{}
	selected := map[string]bool{}
	allFull := func() bool {
		for k, want := range limits {
			if counts[k] < want {
				return false
			}
		}
		return true
	}

	recs := src.index.recs
	if len(recs) == 0 {
		return nil, counts
	}
	step := len(recs) / candidates
	if step < 1 {
		step = 1
	}
	cutoff := time.Now().Add(-10 * time.Minute)
	for i := 0; i < len(recs) && !allFull(); i += step {
		line, err := readLineAt(src.manifest, int64(recs[i].off))
		if err != nil {
			continue
		}
		rel, dt, _, ok := parseManifestDataLine(line)
		if !ok {
			continue
		}
		full := filepath.Join(scriptDir, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.ModTime().After(cutoff) {
			continue // 正在写入中，跳过
		}

		var keys []string
		keys = append(keys, bucketForExt(strings.ToLower(filepath.Ext(rel))))
		if dt != 1 {
			keys = append(keys, "raw") // 非 type-1：磁盘即原始字节，验证逐字节等价
		}
		if dt == 1 {
			if tokens, err := src.Tokens(rel); err == nil {
				keys = append(keys, bucketForTokens(tokens)...)
			}
		}
		added := false
		for _, k := range keys {
			if counts[k] < limits[k] {
				counts[k]++
				added = true
			}
		}
		if added {
			selected[rel] = true
		}
	}
	out := make([]string, 0, len(selected))
	for p := range selected {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, counts
}

func bucketForExt(ext string) string {
	switch ext {
	case ".act":
		return "act"
	case ".map", ".twn":
		return "tags"
	case ".ani", ".equ", ".stk":
		return "strings"
	case ".cos", ".str", ".lst":
		return "tables"
	default:
		return "other"
	}
}

func bucketForTokens(tokens []Token) []string {
	var keys []string
	var has8, has10, special, empty, numstr bool
	for _, tk := range tokens {
		switch tk.Type {
		case 8:
			has8 = true
		case 0x0A:
			has10 = true
		case 3, 6:
			if tk.Text == "" {
				empty = true
			}
			if strings.ContainsAny(tk.Text, "\\\t\n`") {
				special = true
			}
			if _, ok := parseDotNetInt(tk.Text); ok {
				numstr = true
			} else if _, ok := parseDotNetFloat(tk.Text); ok {
				numstr = true
			}
		}
	}
	if has8 {
		keys = append(keys, "type8")
	}
	if has10 {
		keys = append(keys, "type10")
	}
	if special {
		keys = append(keys, "special")
	}
	if empty {
		keys = append(keys, "empty")
	}
	if numstr {
		keys = append(keys, "numstr")
	}
	return keys
}

// crossCompareOne 比对同一路径在二进制与文本源下的单元格/原始字节/文本输出。
// 返回第三个值：比较过的 Type10 池偏移数（供“池解析等价”统计）。
func crossCompareOne(bin *Archive, src *ScriptSource, path string) (crossStatus, string, int) {
	bf, ok := bin.FindFile(path)
	if !ok {
		return crossMismatch, "path missing in binary archive", 0
	}
	sf, ok := src.FindFile(path)
	if !ok {
		return crossMismatch, "path missing in text source", 0
	}
	if bf.DataType != sf.DataType {
		return crossMismatch, fmt.Sprintf("dataType %d vs %d", bf.DataType, sf.DataType), 0
	}

	if bf.DataType != 1 {
		rb, err1 := bin.ReadRaw(path)
		rt, err2 := src.ReadRaw(path)
		if err1 != nil || err2 != nil {
			return crossMismatch, fmt.Sprintf("ReadRaw err bin=%v txt=%v", err1, err2), 0
		}
		if !bytes.Equal(rb, rt) {
			return crossMismatch, fmt.Sprintf("ReadRaw bytes differ (bin=%d txt=%d)", len(rb), len(rt)), 0
		}
		tb, err1 := bin.ReadText(path)
		tt, err2 := src.ReadText(path)
		if err1 != nil || err2 != nil || tb != tt {
			return crossMismatch, fmt.Sprintf("ReadText differ bin=%q txt=%q err=%v/%v", tb, tt, err1, err2), 0
		}
		return crossOK, "", 0
	}

	cb, err1 := bin.Tokens(path)
	ct, err2 := src.Tokens(path)
	if err1 != nil || err2 != nil {
		return crossMismatch, fmt.Sprintf("Tokens err bin=%v txt=%v", err1, err2), 0
	}
	if detail, ok := cellsEquivalent(cb, ct); !ok {
		return crossMismatch, detail, 0
	}
	// 池解析等价：Type10 (0x0A) 的偏移在两侧相同（RAW 原样），ResolveString 必须一致。
	pools := 0
	for i := range cb {
		if cb[i].Type != 0x0A {
			continue
		}
		off := int(cb[i].Value)
		pools++
		rb, rt := bin.ResolveString(off), src.ResolveString(off)
		if rb != rt {
			return crossMismatch, fmt.Sprintf("cell #%d ResolveString(%d) bin=%q txt=%q", i, off, rb, rt), pools
		}
	}
	// 单元格等价后，type-1 的 ReadText 也应等价（复刻 decodeScript）。
	tb, err1 := bin.ReadText(path)
	tt, err2 := src.ReadText(path)
	if err1 != nil || err2 != nil || tb != tt {
		return crossLossy, fmt.Sprintf("ReadText(type-1) differ (tokens equal) bin=%q txt=%q", tb, tt), pools
	}
	return crossOK, "", pools
}

// cellsEquivalent 按规格 §4.1 判定规则比对单元格：
//   - Type3/6/8：只比 Type + (Text|Reference)，跳过 Value（文本侧 Value=0，二进制侧是池偏移）。
//   - Type0/2：比 Type + Value（浮点为位模式）。
//   - 其他（含 0x0A/RAW）：逐字段比 Type + Value。
func cellsEquivalent(a, b []Token) (string, bool) {
	if len(a) != len(b) {
		return fmt.Sprintf("cell count %d vs %d", len(a), len(b)), false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Type != y.Type {
			return fmt.Sprintf("cell #%d type %#x vs %#x", i, x.Type, y.Type), false
		}
		switch x.Type {
		case 3, 6:
			if x.Text != y.Text {
				return fmt.Sprintf("cell #%d (type %#x) text %q vs %q", i, x.Type, x.Text, y.Text), false
			}
		case 8:
			if x.Reference != y.Reference {
				return fmt.Sprintf("cell #%d (type 8) ref %q vs %q", i, x.Reference, y.Reference), false
			}
		case 2:
			if math.Float32bits(x.Number) != math.Float32bits(y.Number) || x.Value != y.Value {
				return fmt.Sprintf("cell #%d (type 2) bits %#x vs %#x", i, math.Float32bits(x.Number), math.Float32bits(y.Number)), false
			}
		default:
			if x.Value != y.Value {
				return fmt.Sprintf("cell #%d (type %#x) value %d vs %d", i, x.Type, x.Value, y.Value), false
			}
		}
	}
	return "", true
}
