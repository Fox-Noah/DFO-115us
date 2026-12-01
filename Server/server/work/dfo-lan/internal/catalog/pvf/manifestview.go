package pvf

import (
	"fmt"
	"os"
)

// manifestview.go 把 manifest.tsv 整份读进内存，供按偏移切行使用。
//
// 为什么不用逐行 pread：manifest 有 565 万行、约 1GB，启动装载要按偏移取十几万行；
// 逐行 pread 每次是一个 512B 的 ReadAt 系统调用，实机剖析里占约 16s 的纯 syscall 时间。
// 一次性顺序读入后，取行只是切片 + 一次 string 转换。
//
// 为什么不用内存映射：映射要走 syscall.MapViewOfFile 并把返回的 uintptr 转成
// unsafe.Pointer，`go vet` 的 unsafeptr 检查会判为 possible misuse（构建脚本跑
// `go vet ./...`）。整份读入在 64 位机器上只多占一份清单大小的常驻内存（约 1GB，
// 且是不含指针的 noscan 区），换来同样没有逐行系统调用的读取路径，行为也更可预测：
// 读到的是**打开那一刻**的快照，不随 sync-script 的原子替换而变。
const maxManifestView = 3 << 30 // 3GB：超过这个体量就不是本项目清单，退回逐行读取

func loadManifestView(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() <= 0 || info.Size() > maxManifestView {
		return nil, fmt.Errorf("manifest size %d out of view range", info.Size())
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, info.Size())
	if _, err := f.ReadAt(buf, 0); err != nil {
		return nil, err
	}
	return buf, nil
}
