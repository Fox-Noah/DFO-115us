package inventory

import (
	"dfolan/internal/catalog"
	"encoding/json"
	"fmt"
	"os"
)

func WithClearCube(base catalog.LootCatalog, path string) (catalog.LootCatalog, error) {
	raw, e := os.ReadFile(path)
	if e != nil {
		return base, e
	}
	var item catalog.LootItem
	if e = json.Unmarshal(raw, &item); e != nil {
		return base, e
	}
	return WithClearCubeItem(base, item)
}

// clearCubeSourceChecksum binds the prepared cube to the current archive.
// Startup supplies it; neither an old archive nor an old script hash qualifies.
var clearCubeSourceChecksum string

// SetClearCubeSource 由目录准备阶段调用，把源身份切到当次内层 checksum。
// 只接受 64 位十六进制，否则忽略。
func SetClearCubeSource(checksum string) {
	if len(checksum) != 64 {
		return
	}
	for i := 0; i < len(checksum); i++ {
		c := checksum[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return
		}
	}
	clearCubeSourceChecksum = checksum
}

// WithClearCubeItem applies the same source gate and storage-only projection
// regardless of whether its complete script came from PVF or an audit export.
func WithClearCubeItem(base catalog.LootCatalog, item catalog.LootItem) (catalog.LootCatalog, error) {
	if item.ID != ClearCubeFragmentID || item.Kind != "stackable" || item.StackableType != "[material]" || item.Script.Path == "" {
		return base, fmt.Errorf("clear cube source mismatch")
	}
	out := base
	out.Items = make(map[uint32]catalog.LootItem, len(base.Items)+1)
	for id, v := range base.Items {
		out.Items[id] = v
	}
	out.Items[item.ID] = item
	return out, nil
}
