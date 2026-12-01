package pvf

import (
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"testing"
	"time"
)

// 回归：流式枚举（IterateFiles/IterateFilesUnder/Files）必须与「逐条目 fileAt 遍历」
// 产出完全相同的条目集合，且 File.Index 仍与哈希序索引一致（FileInfo/FileText 可用）。
func TestScriptSourceStreamedIterationMatchesIndex(t *testing.T) {
	dir, _ := writeMiniSource(t, true, defaultMiniEntries())
	src, err := OpenScripts(dir)
	if err != nil {
		t.Fatalf("OpenScripts: %v", err)
	}
	defer src.Close()

	key := func(f File) string {
		return fmt.Sprintf("%s|%d|%d|%d", f.ArchivePath, f.Index, f.DataType, f.Size)
	}

	// 参照：按哈希序索引逐条目取。
	var want []string
	for i := 0; i < src.FileCount(); i++ {
		f, err := src.fileAt(i)
		if err != nil {
			t.Fatalf("fileAt(%d): %v", i, err)
		}
		want = append(want, key(f))
	}
	sort.Strings(want)

	var got []string
	if err := src.IterateFiles(func(f File) error { got = append(got, key(f)); return nil }); err != nil {
		t.Fatalf("IterateFiles: %v", err)
	}
	sort.Strings(got)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("流式 IterateFiles 与索引遍历不一致\n got=%v\nwant=%v", got, want)
	}

	// Files() 与 IterateFiles 同集合。
	var viaFiles []string
	for _, f := range src.Files() {
		viaFiles = append(viaFiles, key(f))
	}
	sort.Strings(viaFiles)
	if strings.Join(viaFiles, "\n") != strings.Join(want, "\n") {
		t.Fatalf("Files() 与索引遍历不一致\n got=%v\nwant=%v", viaFiles, want)
	}

	// 前缀过滤：应与「按 ArchivePath 前缀筛索引遍历」一致。
	for _, prefix := range []string{"character/", "etc/foo", "nope/", "data"} {
		var gotUnder []string
		if err := src.IterateFilesUnder(prefix, func(f File) error { gotUnder = append(gotUnder, key(f)); return nil }); err != nil {
			t.Fatalf("IterateFilesUnder(%q): %v", prefix, err)
		}
		sort.Strings(gotUnder)
		// 参照用哈希序索引遍历逐条筛（不依赖被测的流式实现）。
		var wantUnder []string
		pk := pathKey(prefix) + "/"
		for i := 0; i < src.FileCount(); i++ {
			f, err := src.fileAt(i)
			if err != nil {
				t.Fatalf("fileAt(%d): %v", i, err)
			}
			if strings.HasPrefix(pathKey(f.ArchivePath), pk) {
				wantUnder = append(wantUnder, key(f))
			}
		}
		sort.Strings(wantUnder)
		if strings.Join(gotUnder, "\n") != strings.Join(wantUnder, "\n") {
			t.Fatalf("前缀 %q 过滤不一致\n got=%v\nwant=%v", prefix, gotUnder, wantUnder)
		}
	}

	// 流式取到的 Index 必须能反查回同一条目。
	if err := src.IterateFiles(func(f File) error {
		back, err := src.FileInfo(f.Index)
		if err != nil {
			t.Fatalf("FileInfo(%d): %v", f.Index, err)
		}
		if back.ArchivePath != f.ArchivePath || back.DataType != f.DataType {
			t.Fatalf("Index 反查不一致: %+v vs %+v", back, f)
		}
		return nil
	}); err != nil {
		t.Fatalf("IterateFiles: %v", err)
	}
}

// 剖面测试：量化「script/ 文本源」枚举类操作的真实成本。
//
// 仅在设置了环境变量 DFO_PVF_PROFILE_DIR（指向 script/ 目录）时运行；否则跳过，
// 因此不会影响 go test ./... 的常规结果。它不启动/停止任何进程，只是离线读源目录。
func TestScriptSourceProfileEnumeration(t *testing.T) {
	dir := strings.TrimSpace(os.Getenv("DFO_PVF_PROFILE_DIR"))
	if dir == "" {
		t.Skip("设置 DFO_PVF_PROFILE_DIR 指向 script/ 目录后运行本剖面测试")
	}
	src, err := OpenScripts(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer src.Close()
	t.Logf("FileCount=%d", src.FileCount())

	// 1) 全量 IterateFiles（box discovery 走的路径）。
	n := 0
	cosFiles := 0
	start := time.Now()
	if err := src.IterateFiles(func(f File) error {
		n++
		if path.Ext(f.ArchivePath) == ".cos" {
			cosFiles++
		}
		return nil
	}); err != nil {
		t.Fatalf("iterate: %v", err)
	}
	t.Logf("IterateFiles: files=%d elapsed=%s", n, time.Since(start))
	t.Logf("  .cos files=%d", cosFiles)

	// 2) 三个生产里用到的 IterateFilesUnder 前缀。
	for _, prefix := range []string{
		"equipment/character/common",
		"etc/rewardboostinfo",
		"etc",
		"character",
	} {
		got := 0
		start := time.Now()
		if err := src.IterateFilesUnder(prefix, func(File) error { got++; return nil }); err != nil {
			t.Fatalf("iterate under %s: %v", prefix, err)
		}
		t.Logf("IterateFilesUnder(%q): matched=%d elapsed=%s", prefix, got, time.Since(start))
	}

	// 3) 直接 FindFile 的定位成本（二分 + 一次 manifest 行读）。
	const probe = "etc/115lvability/setpointinfo.cos"
	startProbe := time.Now()
	if f, ok := src.FindFile(probe); ok {
		t.Logf("FindFile(%q): index=%d elapsed=%s", probe, f.Index, time.Since(startProbe))
	} else {
		t.Logf("FindFile(%q): miss", probe)
	}
}
