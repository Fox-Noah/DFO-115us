package main

import (
	"bytes"
	"dfolan/internal/database"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageSyncRelativePathsBindToExplicitModuleAndKeepConfig(t *testing.T) {
	for _, name := range []string{"default-relative", "parent-relative", "absolute-custom", "absolute-external"} {
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			roots := []string{filepath.Join(base, "原包 中文"), filepath.Join(base, "迁移 包")}
			targets := make([]string, 0, len(roots))
			for _, root := range roots {
				rel := "dfolan.sqlite3"
				if name == "parent-relative" {
					rel = "../自定义 存档/我的库.sqlite3"
				}
				target := filepath.Clean(filepath.Join(storageSyncDir(root), rel))
				if name == "absolute-external" {
					target = filepath.Join(t.TempDir(), "外置 位置", "个人.sqlite3")
				}
				configured := rel
				if name == "absolute-custom" || name == "absolute-external" {
					configured = target
				}
				writeStorageFile(t, target, testSQLiteHeader)
				body, err := json.MarshalIndent(map[string]any{"driver": "sqlite", "sqlite_path": configured, "保留字段": map[string]any{"value": 42}}, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				body = append([]byte{0xef, 0xbb, 0xbf}, body...)
				path := filepath.Join(storageSyncDir(root), "local.json")
				writeStorageFile(t, path, string(body))
				store, active, err := resolveStorageSyncStore(root)
				if err != nil {
					t.Fatal(err)
				}
				if !store.usable || active != database.DriverSQLite || store.origin != path || store.config.SQLitePath != target {
					t.Fatalf("wrong config binding: %+v active=%s want %s", store, active, target)
				}
				targets = append(targets, store.config.SQLitePath)
				if err := os.Remove(target); err != nil {
					t.Fatal(err)
				}
				// Resolution is read-only even if the selected database is missing.
				if _, _, err := resolveStorageSyncStore(root); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(target); !os.IsNotExist(err) {
					t.Fatal("missing database was created")
				}
				after, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(body, after) {
					t.Fatal("config rewritten", err)
				}
			}
			if targets[0] == targets[1] {
				t.Fatal("moved package followed old database")
			}
		})
	}
}
