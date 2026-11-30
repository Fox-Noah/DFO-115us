package main

// DFO 环境适配层：把 dfolauncher/gm 的纸娃娃链路接到 dfolan 后端。
// 只读客户端 Script.pvf（DFO.exe + sk.dat 解壳），不碰存档写入。

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/toolcmd/gmicons/npkicon"
	"fmt"
	"path/filepath"
	"sync"
)

// appearanceArchiveCache 与源端 clientArchiveCache 等价，避免每次预览重开 PVF。
var appearanceArchiveCache struct {
	sync.Mutex
	path    string
	archive *pvf.Archive
}

func openGMArchive(path string) (*pvf.Archive, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	appearanceArchiveCache.Lock()
	defer appearanceArchiveCache.Unlock()
	if appearanceArchiveCache.archive != nil && appearanceArchiveCache.path == abs {
		return appearanceArchiveCache.archive, nil
	}
	a, err := pvf.OpenReadOnly(pvf.Options{
		Path:      abs,
		ClientDir: filepath.Dir(abs),
		MaxBytes:  2 << 30,
	}, "")
	if err != nil {
		return nil, fmt.Errorf("读取客户端 PVF：%w", err)
	}
	appearanceArchiveCache.path = abs
	appearanceArchiveCache.archive = a
	return a, nil
}

// loadGMItemIndex 在 appearance/avatar 链里只用来拿带 Path 的原生索引。
// 目标端已有 prepared.index（名字/品级），这里单独建一份原生索引供外观映射使用。
func loadGMItemIndex(p paths, o IndexOptions) (*catalog.ItemIndex, string, error) {
	a, err := openGMArchive(p.clientPVF)
	if err != nil {
		return nil, "", err
	}
	idx, err := catalog.ImportItemIndex(a)
	if err != nil {
		return nil, "", err
	}
	return &idx, a.Snapshot().Checksum, nil
}

// appearancePaths 提供 appearance.go/anim.go 需要的缓存路径。
// 源端用 s.paths.itemText 的目录；DFO 端统一落到 configs。
func appearanceCacheDir(p paths) string { return p.configs }

// newAppearanceNPCache 给 server 初始化贴图缓存。
func newAppearanceNPCache(p paths) *npkicon.Cache {
	return npkicon.NewCache(filepath.Join(filepath.Dir(p.clientPVF), "ImagePacks2"))
}
