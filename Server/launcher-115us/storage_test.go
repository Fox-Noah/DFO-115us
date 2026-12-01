package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolveSQLitePathsAndDependencies(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, "Server", "server", "work", "dfo-lan", "runtime", "storage")
	if err := os.MkdirAll(storage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "local.json"), []byte(`{"driver":"sqlite","sqlite_path":"saved.db","max_connections":4,"sqlite_busy_timeout_ms":5000}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, cfg, err := resolvePaths(root, nil)
	if err != nil || p.storageDriver != "sqlite" || cfg.storageDriver != "sqlite" || p.sqlitePath != filepath.Join(storage, "saved.db") {
		t.Fatalf("p=%+v cfg=%+v err=%v", p, cfg, err)
	}
	if !reflect.DeepEqual(p.ports(), []int{gatewayPort}) || len(storageKillRules(p)) != 0 {
		t.Fatalf("SQLite acquired PG/Redis dependencies: %v %v", p.ports(), storageKillRules(p))
	}
	for _, f := range audit(p, cfg) {
		if f.level == "失败" && (strings.Contains(f.text, "PostgreSQL") || strings.Contains(f.text, "Redis") || strings.Contains(f.text, "数据目录未初始化")) {
			t.Fatalf("false dependency: %s", f.text)
		}
	}
	if _, err := os.Stat(p.sqlitePath); !os.IsNotExist(err) {
		t.Fatalf("read-only audit created store: %v", err)
	}
	if err := sqliteStoreError(p); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteExistingStateNeverBecomesNewStore(t *testing.T) {
	root := t.TempDir()
	p := paths{storageDriver: "sqlite", sqlitePath: filepath.Join(root, "save.db"), pgdataDir: filepath.Join(root, "pgdata")}
	if err := os.WriteFile(p.sqlitePath+"-wal", []byte("state"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := sqliteStoreError(p); err == nil {
		t.Fatal("orphan state allowed replacement")
	}
	if err := os.Remove(p.sqlitePath + "-wal"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p.pgdataDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := sqliteStoreError(p); err == nil {
		t.Fatal("legacy state allowed replacement")
	}
	if err := os.WriteFile(p.sqlitePath, []byte("SQLite format 3\x00"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := sqliteStoreError(p); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.sqlitePath, []byte("wrong"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := sqliteStoreError(p); err == nil {
		t.Fatal("invalid store accepted")
	}
}

func TestLegacyPostgresDriverAndPorts(t *testing.T) {
	for _, driver := range []string{"", "postgres", "postgresql"} {
		normalized := normalizeStorageDriver(driver)
		p := paths{storageDriver: normalized, pgPort: 25438, redisPort: 26388}
		if normalized != "postgres" || !reflect.DeepEqual(p.ports(), []int{25438, 26388, gatewayPort}) {
			t.Fatalf("legacy mode changed: %q %v", driver, p.ports())
		}
	}
}

func TestInferSQLiteDriverFromExistingPathConfiguration(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, "Server", "server", "work", "dfo-lan", "runtime", "storage")
	if err := os.MkdirAll(storage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "local.json"), []byte(`{"sqlite_path":"saved.db"}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, _, err := resolvePaths(root, nil)
	if err != nil || p.storageDriver != "sqlite" || !reflect.DeepEqual(p.ports(), []int{gatewayPort}) {
		t.Fatalf("existing SQLite mode not inferred: %+v %v", p, err)
	}
}

func TestSQLiteUsesNativeHostInsteadOfLegacyProbe(t *testing.T) {
	root := t.TempDir()
	p := paths{storageDriver: "sqlite", serverDir: root, serverBinDir: filepath.Join(root, "bin"), probeDir: filepath.Join(root, "probe")}
	if err := os.MkdirAll(p.serverBinDir, 0700); err != nil {
		t.Fatal(err)
	}
	host := filepath.Join(p.serverBinDir, "dfolauncher.exe")
	if err := os.WriteFile(host, []byte("native-host-fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, f := range audit(p, config{}) {
		if f.level == "失败" && (strings.Contains(f.text, "probe.exe") || strings.Contains(f.text, "dfolauncher.exe")) {
			t.Fatalf("wrong SQLite client host dependency: %s", f.text)
		}
	}
	rules := runKillRules(p)
	if !listenerOwned(host, rules) || listenerOwned(filepath.Join(root, "other", "dfolauncher.exe"), rules) {
		t.Fatal("native host cleanup did not retain package image scope")
	}
}
