package pvf

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// miniSource 构造一个临时的 script/ 源目录：.pvf-sync/manifest.tsv（或 .partial）+ 条目文件。
type miniEntry struct {
	relPath  string // manifest 中的相对路径（'/' 分隔）
	dataType int
	disk     []byte // 磁盘上的字节
}

func utf16le(s string) []byte {
	buf := make([]byte, 0, len(s)*2)
	for _, r := range s {
		if r < 0x10000 {
			buf = append(buf, byte(r), byte(r>>8))
		}
	}
	return buf
}

func writeMiniSource(t *testing.T, withHeader bool, entries []miniEntry) (dir string, pvfSha string) {
	t.Helper()
	dir = t.TempDir()
	metaDir := filepath.Join(dir, scriptIndexMetaDir)
	if err := os.MkdirAll(metaDir, 0o755); err != nil {
		t.Fatalf("mkdir meta: %v", err)
	}
	var lines []string
	for _, e := range entries {
		full := filepath.Join(dir, filepath.FromSlash(e.relPath))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, e.disk, 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		sum := sha256.Sum256(e.disk)
		lines = append(lines, fmt.Sprintf("%s\t%d\t%d\t%d\t%s",
			e.relPath, e.dataType, len(e.disk), 638000000000000000, hex.EncodeToString(sum[:])))
	}
	sha := sha256.Sum256([]byte("mini-script-pvf"))
	pvfSha = hex.EncodeToString(sha[:])
	name := scriptIndexManifestN
	var body strings.Builder
	if withHeader {
		body.WriteString("# pvf-script-source-manifest v1\n")
		body.WriteString("# pvf-path=D:/fake/Script.pvf\n")
		body.WriteString("# pvf-sha256=" + pvfSha + "\n")
		body.WriteString("# 数据列：relPath<TAB>dataType<TAB>size<TAB>mtimeTicks<TAB>sha256\n")
	} else {
		name = scriptIndexManifestN + ".partial" // 开发期：无 header
	}
	for _, l := range lines {
		body.WriteString(l)
		body.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(metaDir, name), []byte(body.String()), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return dir, pvfSha
}

func defaultMiniEntries() []miniEntry {
	return []miniEntry{
		{relPath: "character/test/action/proc.act", dataType: 1,
			disk: []byte("#PVF_File\r\n[section]\r\n\t1\r\n`hello`\r\n[/section]\r\n")},
		{relPath: "character/Test/Upper.act", dataType: 1,
			disk: []byte("#PVF_File\r\n\t2.5\r\n")},
		{relPath: "etc/foo.cos", dataType: 3, disk: utf16le("[tag]\nabc\n")},
		{relPath: "data/blob.bin", dataType: 0, disk: []byte{0x00, 0x01, 0x02, 0xFE, 0xFF}},
	}
}

func TestOpenScriptsBasics(t *testing.T) {
	dir, pvfSha := writeMiniSource(t, true, defaultMiniEntries())
	src, err := OpenScripts(dir)
	if err != nil {
		t.Fatalf("OpenScripts: %v", err)
	}
	defer src.Close()

	if src.FileCount() != 4 {
		t.Fatalf("FileCount = %d want 4", src.FileCount())
	}
	// 大小写不敏感 + 归一化。
	f, ok := src.FindFile(`/Character\Test\Action\Proc.ACT`)
	if !ok {
		t.Fatalf("FindFile case-insensitive failed")
	}
	if f.DataType != 1 || f.ArchivePath != "character/test/action/proc.act" ||
		f.Path != "character/test/action" || f.Name != "proc.act" {
		t.Fatalf("unexpected File: %+v", f)
	}
	if idx := src.FindFileIndex("character/test/action/proc.act"); idx < 0 || idx != f.Index {
		t.Fatalf("FindFileIndex = %d want %d", idx, f.Index)
	}
	if fi, err := src.FileInfo(f.Index); err != nil || fi.ArchivePath != f.ArchivePath {
		t.Fatalf("FileInfo: %+v %v", fi, err)
	}
	if _, ok := src.FindFile("nope/missing.act"); ok {
		t.Fatalf("expected missing path to be absent")
	}
	if src.FindFileIndex("nope/missing.act") != -1 {
		t.Fatalf("expected -1 for missing path")
	}
	if len(src.Files()) != 4 {
		t.Fatalf("Files len = %d", len(src.Files()))
	}
	under := 0
	if err := src.IterateFilesUnder("character/", func(File) error { under++; return nil }); err != nil {
		t.Fatalf("IterateFilesUnder: %v", err)
	}
	if under != 2 {
		t.Fatalf("IterateFilesUnder character/ = %d want 2", under)
	}
	// Snapshot：Checksum = manifest 头 pvf-sha256；Format 明确。
	snap := src.Snapshot()
	if snap.Format != FormatScriptSource || snap.Checksum != pvfSha ||
		snap.FileCount != 4 || snap.Path != dir {
		t.Fatalf("Snapshot = %+v", snap)
	}
	if src.Format() != FormatScriptSource {
		t.Fatalf("Format = %q", src.Format())
	}
	// 索引缓存已落盘。
	if _, err := os.Stat(filepath.Join(dir, scriptIndexMetaDir, scriptIndexCacheFile)); err != nil {
		t.Fatalf("index.bin not written: %v", err)
	}
}

func TestScriptSourceReads(t *testing.T) {
	dir, _ := writeMiniSource(t, true, defaultMiniEntries())
	src, err := OpenScripts(dir)
	if err != nil {
		t.Fatalf("OpenScripts: %v", err)
	}
	defer src.Close()

	// 非 type-1：ReadRaw 逐字节等价。
	rawCos, err := src.ReadRaw("etc/foo.cos")
	if err != nil || !reflect.DeepEqual(rawCos, utf16le("[tag]\nabc\n")) {
		t.Fatalf("ReadRaw(cos) = %x %v", rawCos, err)
	}
	rawBin, err := src.ReadRaw("data/blob.bin")
	if err != nil || !reflect.DeepEqual(rawBin, []byte{0x00, 0x01, 0x02, 0xFE, 0xFF}) {
		t.Fatalf("ReadRaw(bin) = %x %v", rawBin, err)
	}
	// type-1：ReadRaw 返回磁盘上的经典脚本文本字节（源身份口径 = 文本文件字节 SHA256）。
	rawScript, err := src.ReadRaw("character/test/action/proc.act")
	if err != nil {
		t.Fatalf("ReadRaw(type-1) err = %v", err)
	}
	if !bytes.Contains(rawScript, []byte("[section]")) {
		t.Fatalf("ReadRaw(type-1) = %q want the on-disk script text", rawScript)
	}

	// ReadText：dt3 → UTF-16LE 解码；dt1 → 复刻 decodeScript 渲染；dt0 → 空。
	if got, err := src.ReadText("etc/foo.cos"); err != nil || got != "[tag]\nabc\n" {
		t.Fatalf("ReadText(cos) = %q %v", got, err)
	}
	wantType1 := renderScriptText(mustTokens(t, "#PVF_File\r\n[section]\r\n\t1\r\n`hello`\r\n[/section]\r\n"))
	if got, err := src.ReadText("character/test/action/proc.act"); err != nil || got != wantType1 {
		t.Fatalf("ReadText(type-1) = %q want %q (%v)", got, wantType1, err)
	}
	if got, err := src.ReadText("data/blob.bin"); err != nil || got != "" {
		t.Fatalf("ReadText(other) = %q %v", got, err)
	}

	// Tokens：type-1 还原；非 type-1 报错（与二进制一致）。
	ct, err := src.Tokens("character/test/action/proc.act")
	if err != nil {
		t.Fatalf("Tokens(type-1): %v", err)
	}
	want := mustTokens(t, "#PVF_File\r\n[section]\r\n\t1\r\n`hello`\r\n[/section]\r\n")
	if !tokensBitsEqual(ct, want) {
		t.Fatalf("Tokens(type-1) = %+v want %+v", ct, want)
	}
	if _, err := src.Tokens("etc/foo.cos"); err == nil || !strings.Contains(err.Error(), "is not a script") {
		t.Fatalf("Tokens(non-script) err = %v", err)
	}

	// FileRaw / FileText 与按路径一致。
	idx := src.FindFileIndex("etc/foo.cos")
	fr, err := src.FileRaw(idx)
	if err != nil || !reflect.DeepEqual(fr, rawCos) {
		t.Fatalf("FileRaw = %x %v", fr, err)
	}
	if ft, err := src.FileText(idx); err != nil || ft != "[tag]\nabc\n" {
		t.Fatalf("FileText = %q %v", ft, err)
	}

	// ResolveString 暂返回空；LoadPools 显式报错。
	if s := src.ResolveString(12345); s != "" {
		t.Fatalf("ResolveString = %q want empty", s)
	}
	if err := src.LoadPools(nil, nil); !errors.Is(err, ErrScriptSourceUnsupported) {
		t.Fatalf("LoadPools err = %v", err)
	}

	// ReleaseReadCaches 不影响后续读取。
	src.ReleaseReadCaches()
	if _, err := src.Tokens("character/test/action/proc.act"); err != nil {
		t.Fatalf("Tokens after ReleaseReadCaches: %v", err)
	}
}

func TestScriptSourcePartialFallbackAndReopen(t *testing.T) {
	dir, _ := writeMiniSource(t, false, defaultMiniEntries())
	src, err := OpenScripts(dir)
	if err != nil {
		t.Fatalf("OpenScripts(partial): %v", err)
	}
	snap1 := src.Snapshot()
	if len(snap1.Checksum) != 64 {
		t.Fatalf("fallback checksum = %q want 64-hex", snap1.Checksum)
	}
	src.Close()

	// 再次打开：走 index.bin 缓存，指纹稳定 → checksum 不变。
	src2, err := OpenScripts(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer src2.Close()
	if src2.Snapshot().Checksum != snap1.Checksum {
		t.Fatalf("fallback checksum unstable: %q vs %q", src2.Snapshot().Checksum, snap1.Checksum)
	}
	if src2.FileCount() != 4 {
		t.Fatalf("reopen FileCount = %d", src2.FileCount())
	}
}

func TestOpenScriptsErrors(t *testing.T) {
	// 目录不存在。
	if _, err := OpenScripts(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatalf("expected error for missing dir")
	}
	// 存在目录但缺 manifest。
	dir := t.TempDir()
	if _, err := OpenScripts(dir); err == nil {
		t.Fatalf("expected error for missing manifest")
	}
	// 关闭后读取报错。
	src, err := OpenScripts(mustMiniDir(t))
	if err != nil {
		t.Fatalf("OpenScripts: %v", err)
	}
	if err := src.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := src.ReadError(); err == nil {
		t.Fatalf("ReadError after Close should fail")
	}
	if _, err := src.FileInfo(0); err == nil {
		t.Fatalf("FileInfo after Close should fail")
	}
}

func TestScriptSourceFormatFloatRender(t *testing.T) {
	// decodeScript 对 0x02 用 "%.2f "（两位小数），确认复刻。
	if got := renderScriptText([]Token{f32(1.005), i32(-3)}); got != "1.00 -3 " {
		t.Fatalf("render = %q want %q", got, "1.00 -3 ")
	}
}

func mustMiniDir(t *testing.T) string {
	t.Helper()
	dir, _ := writeMiniSource(t, true, defaultMiniEntries())
	return dir
}

func mustTokens(t *testing.T, text string) []Token {
	t.Helper()
	tokens, err := ParseScriptText([]byte(text))
	if err != nil {
		t.Fatalf("ParseScriptText: %v", err)
	}
	return tokens
}

func TestRenderScriptTextFloatFormatting(t *testing.T) {
	// 明确断言 %.2f 的截断显示语义（与 decode.go:32 一致）。
	if got := renderScriptText([]Token{f32(float32(math.Pi))}); got != "3.14 " {
		t.Fatalf("pi render = %q want \"3.14 \"", got)
	}
}
