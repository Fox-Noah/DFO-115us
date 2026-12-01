package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func normalizeStorageDriver(driver string) string {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "", "postgres", "postgresql":
		return "postgres"
	case "sqlite":
		return "sqlite"
	default:
		return strings.ToLower(strings.TrimSpace(driver))
	}
}

// SQLite paths are relative to local.json, matching the service loader.
// Reading the header does not open a database connection or create sidecars.
func sqliteExistingStoreError(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("读取 SQLite 存档失败（%s）：%w", path, err)
	}
	defer file.Close()
	header := make([]byte, 16)
	if _, err := io.ReadFull(file, header); err != nil {
		return fmt.Errorf("SQLite 存档头不完整（%s）：%w", path, err)
	}
	if !bytes.Equal(header, []byte("SQLite format 3\x00")) {
		return fmt.Errorf("配置路径不是有效 SQLite 存档：%s", path)
	}
	return nil
}

func sqliteStoreError(p paths) error {
	if p.sqlitePath == "" {
		return fmt.Errorf("SQLite 配置缺少 sqlite_path")
	}
	fi, err := os.Stat(p.sqlitePath)
	if err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("SQLite 存档路径不是文件：%s", p.sqlitePath)
		}
		return sqliteExistingStoreError(p.sqlitePath)
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("读取 SQLite 存档路径失败：%w", err)
	}
	if dirExists(p.pgdataDir) {
		return fmt.Errorf("SQLite 路径缺失，但已有 PostgreSQL 状态目录：%s；禁止自动建立替代存档", p.pgdataDir)
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(p.sqlitePath + suffix); err == nil {
			return fmt.Errorf("SQLite 主库缺失但已有状态文件：%s", p.sqlitePath+suffix)
		}
	}
	parent := filepath.Dir(p.sqlitePath)
	for !dirExists(parent) {
		if _, err := os.Stat(parent); !os.IsNotExist(err) {
			return fmt.Errorf("SQLite 上级路径不可用：%s", parent)
		}
		next := filepath.Dir(parent)
		if next == parent {
			return fmt.Errorf("SQLite 路径没有可用上级目录：%s", p.sqlitePath)
		}
		parent = next
	}
	return nil
}

func initSQLiteStore(p paths, lg *logger) int {
	if p.storageErr != "" || p.sqlitePath == "" {
		fail(lg, "SQLite 建库需要有效的 local.json 和 sqlite_path。", p.storageErr)
		return 1
	}
	if _, err := os.Stat(p.sqlitePath); err == nil || !os.IsNotExist(err) {
		fail(lg, "已有 SQLite 存档或路径不可读，拒绝重新初始化。", p.sqlitePath)
		return 1
	}
	if err := sqliteStoreError(p); err != nil {
		fail(lg, "拒绝创建替代存档。", err.Error())
		return 1
	}
	script := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "scripts", "bootstrap_local.py")
	prefix := p.pythonPrefix()
	if len(prefix) == 0 || !regularFile(script) {
		fail(lg, "缺少 SQLite 建库脚本或 Python。", script)
		return 1
	}
	argv := append(append([]string{}, prefix...), script, "--driver", "sqlite", "--sqlite-path", p.sqlitePath)
	if _, err := runExternal(lg, "bootstrap_local.py", p.serverDir, argv); err != nil {
		fail(lg, "SQLite 初始化失败。", err.Error())
		return 1
	}
	if err := sqliteExistingStoreError(p.sqlitePath); err != nil {
		fail(lg, "SQLite 初始化未完成。", err.Error())
		return 1
	}
	return 0
}
