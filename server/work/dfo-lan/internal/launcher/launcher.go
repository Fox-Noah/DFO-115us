// Package launcher is the Go replacement for the Python orchestration scripts. It
// starts with the stop path: the smallest self-contained piece, which also establishes
// the shape the remaining subcommands (launch, server-only, configure, prepare-pvf)
// will follow.
//
// Planning is deliberately separate from execution. StopPlan is pure, so the decisions
// that matter - which processes to kill, whether a database service exists at all - are
// testable without terminating anything on the machine running the tests.
package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StorageConfig is the part of runtime/storage/local.json the launcher needs.
//
// SQLite is the only engine since 2026-10-05 (owner decision, see root AGENTS.md
// §0.6), so the PostgreSQL fields (postgres_dsn / postgres_bin / postgres_data)
// are gone: a profile still carrying them parses, but they are ignored.
type StorageConfig struct {
	Driver     string `json:"driver"`
	SQLitePath string `json:"sqlite_path"`
	serverRoot string
}

// DriverName reports the effective driver. SQLite is the only engine, so an
// explicit driver is taken as written (the plan builders reject anything that is
// not sqlite) and an empty configuration means SQLite.
func (c StorageConfig) DriverName() string {
	if driver := strings.ToLower(strings.TrimSpace(c.Driver)); driver != "" {
		return driver
	}
	return "sqlite"
}

const (
	// GatewayPort 是网关频道目录的默认基准端口；实际端口由 ResolveGatewayPort
	// 结合 launcher.local.json 的 gateway_port 与 DFO_GATEWAY_PORT 解析（自动避让）。
	GatewayPort = 7001

	// portProbeTimeout is short on purpose: a dependency check must not hang on a
	// port that is filtered rather than closed.
	portProbeTimeout = 500 * time.Millisecond
)

// Action is one planned step. Keeping them as data (rather than executing inline) is
// what lets --dry-run show exactly what a real run would do.
type Action struct {
	Kind   string // "kill" | "lease-clear"
	Target string
	Path   string // kill: owned directory, or matched image; lease-clear: lease file
	PID    uint32 // kill: populated only after matching the live inventory
	Detail string
}

// StopPlan decides what stopping this environment requires. It performs no side effects.
func StopPlan(cfg StorageConfig) ([]Action, error) {
	switch cfg.DriverName() {
	case "sqlite":
		// A sqlite profile has no service to stop: the database is a file the engine
		// opens and closes itself.
	default:
		return nil, fmt.Errorf("unsupported storage driver %q", cfg.Driver)
	}

	if !filepath.IsAbs(cfg.serverRoot) {
		return nil, errors.New("stop requires the package root from LoadStorageConfig")
	}
	plan := []Action{
		{Kind: "kill", Target: "wireprobe*.exe", Path: filepath.Join(cfg.serverRoot, "server", "work", "dfo-lan", "bin"), Detail: "package game gateway"},
		{Kind: "kill", Target: "probe.exe", Path: filepath.Join(cfg.serverRoot, "server", "work", "dfo_probe_tools"), Detail: "package client probe"},
		{Kind: "kill", Target: "probe-rebuilt.exe", Path: filepath.Join(cfg.serverRoot, "server", "work", "dfo_probe_tools"), Detail: "package client probe"},
	}
	// Last, and only after the kills above: a forced stop leaves the SQLite admin
	// lease behind, and the next start is refused until its 60s TTL runs out. If a
	// lease is present, plan to clear it once we know its recorded holder is gone
	// (see adminlease.go - the executor re-checks at run time, because a clean
	// shutdown may already have removed it).
	if path, applicable := AdminLeasePath(cfg); applicable {
		if _, err := os.Stat(path); err == nil {
			plan = append(plan, Action{
				Kind:   "lease-clear",
				Path:   path,
				Detail: "clear the SQLite admin lease if its recorded holder is gone",
			})
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("inspect SQLite admin lease %s: %w", path, err)
		}
	}
	return plan, nil
}

// StopReport records what actually happened, so the caller can print an honest summary.
type StopReport struct {
	Matched   []Action
	Executed  []Action
	GatewayUp bool
	DryRun    bool
}

// PortListening reports whether something accepts connections on the loopback port.
func PortListening(port int, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// Stop executes the plan. With dryRun it only reports it.
func Stop(ctx context.Context, cfg StorageConfig, dryRun bool, logf func(string, ...any)) (StopReport, error) {
	return stopWithProcesses(ctx, cfg, dryRun, logf, stopProcessOps{
		inventory: inventoryStopProcesses,
		terminate: terminateStopProcess,
		// 只认【本包】网关（端口段内、镜像归属本包 bin/）：包外程序占着候选端口
		// 不影响"是否已停"的判定（多版本共存，2026-10-14）。
		listening: func() bool { _, up := GatewaySessionPort(cfg.serverRoot); return up },
	})
}

func stopWithProcesses(ctx context.Context, cfg StorageConfig, dryRun bool, logf func(string, ...any), ops stopProcessOps) (StopReport, error) {
	report := StopReport{DryRun: dryRun}
	plan, err := StopPlan(cfg)
	if err != nil {
		return report, err
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	rows, err := ops.inventory(ctx)
	if err != nil {
		return report, fmt.Errorf("inspect package processes: %w", err)
	}
	var failures []error
	var stopped []Action
	pending := map[uint32]error{}
	for _, row := range rows {
		if row.PID == uint32(os.Getpid()) {
			continue
		}
		if row.Err != nil {
			if stopCandidateName(row.Name) {
				failures = append(failures, fmt.Errorf("inspect %s pid %d: %w", row.Name, row.PID, row.Err))
			}
			continue
		}
		for _, action := range plan {
			if !matchesStopProcess(action, row) {
				continue
			}
			action.Target, action.Path, action.PID = row.Name, row.Path, row.PID
			report.Matched = append(report.Matched, action)
			if dryRun {
				logf("would stop %s pid %d (%s)", action.Target, action.PID, action.Path)
			} else {
				logf("stopping %s pid %d (%s)", action.Target, action.PID, action.Path)
				if err := ops.terminate(ctx, row); err != nil {
					pending[row.PID] = fmt.Errorf("stop %s pid %d (%s): %w", row.Name, row.PID, row.Path, err)
				}
				stopped = append(stopped, action)
			}
			break
		}
	}
	if dryRun && len(report.Matched) == 0 {
		logf("would stop 0 matching package processes")
	}
	if !dryRun {
		remaining, inspectErr := ops.inventory(ctx)
		if inspectErr != nil {
			failures = append(failures, fmt.Errorf("verify package processes stopped: %w", inspectErr))
			for _, err := range pending {
				failures = append(failures, err)
			}
		} else {
			live := map[uint32]bool{}
			for _, row := range remaining {
				live[row.PID] = true
				if row.Err != nil && stopCandidateName(row.Name) && row.PID != uint32(os.Getpid()) {
					failures = append(failures, fmt.Errorf("verify %s pid %d: %w", row.Name, row.PID, row.Err))
				}
				for _, action := range plan {
					if matchesStopProcess(action, row) && row.PID != uint32(os.Getpid()) {
						failures = append(failures, fmt.Errorf("package process still running: %s pid %d (%s)", row.Name, row.PID, row.Path))
						break
					}
				}
			}
			for pid, err := range pending {
				if live[pid] {
					failures = append(failures, err)
				}
			}
			for _, action := range stopped {
				if !live[action.PID] {
					report.Executed = append(report.Executed, action)
				}
			}
		}
	}

	for _, action := range plan {
		switch action.Kind {
		case "lease-clear":
			// Re-inspected here rather than trusting the plan: the server may have shut
			// down cleanly during the kills above and removed its own lease already.
			state, present, err := InspectAdminLease(cfg)
			if err != nil {
				logf("admin lease: %v", err)
				failures = append(failures, fmt.Errorf("admin lease: %w", err))
				continue
			}
			if !present {
				continue
			}
			if dryRun {
				logf("would clear %s if holder pid %d is gone (lease age %s)", state.Path, state.Pid, state.Age.Round(time.Second))
				continue
			}
			if cleared, _, err := ClearStaleAdminLease(cfg, logf); err != nil {
				logf("admin lease: %v", err)
				failures = append(failures, fmt.Errorf("admin lease: %w", err))
			} else if cleared {
				report.Executed = append(report.Executed, action)
			}
		}
	}

	// Reported from the same probe the summary uses, so a dry run states current
	// reality rather than a prediction it cannot verify.
	report.GatewayUp = ops.listening()
	for _, failure := range failures {
		logf("%v", failure)
	}
	return report, errors.Join(failures...)
}

// LoadStorageConfig reads runtime/storage/local.json below root. A missing file yields an
// empty configuration, which DriverName reports as SQLite - the single fallback both this
// launcher and the server use (2026-10-05 业主口径「默认 sqlite」). The server then fails
// with an explicit "sqlite storage configuration incomplete" instead of opening a database
// nobody asked for.
func LoadStorageConfig(root string) (StorageConfig, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return StorageConfig{}, fmt.Errorf("resolve package root: %w", err)
	}
	cfg := StorageConfig{serverRoot: absolute}
	path := filepath.Join(absolute, "server", "work", "dfo-lan", "runtime", "storage", "local.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return StorageConfig{}, err
	}
	if err := json.Unmarshal(stripBOM(data), &cfg); err != nil {
		return StorageConfig{}, fmt.Errorf("storage config %s: %w", path, err)
	}
	// The store resolves relative database paths against this configuration's
	// directory. Stop must inspect the very same file's admin lease, regardless
	// of the bridge's working directory.
	if strings.TrimSpace(cfg.SQLitePath) != "" {
		if !filepath.IsAbs(cfg.SQLitePath) {
			if filepath.VolumeName(cfg.SQLitePath) != "" {
				return StorageConfig{}, errors.New("sqlite_path cannot be drive-relative")
			}
			cfg.SQLitePath = filepath.Join(filepath.Dir(path), cfg.SQLitePath)
		}
		cfg.SQLitePath, err = filepath.Abs(cfg.SQLitePath)
		if err != nil {
			return StorageConfig{}, err
		}
	}
	return cfg, nil
}

// stripBOM accepts the byte-order mark the existing configuration files carry.
func stripBOM(data []byte) []byte {
	return []byte(strings.TrimPrefix(string(data), "\ufeff"))
}
