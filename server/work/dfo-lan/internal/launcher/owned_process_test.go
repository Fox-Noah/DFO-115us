package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fakeStopOps(rows []stopProcess) (stopProcessOps, *[]stopProcess) {
	live := append([]stopProcess(nil), rows...)
	var stopped []stopProcess
	return stopProcessOps{
		inventory: func(context.Context) ([]stopProcess, error) { return append([]stopProcess(nil), live...), nil },
		terminate: func(_ context.Context, row stopProcess) error {
			stopped = append(stopped, row)
			for i, current := range live {
				if current.PID == row.PID {
					live = append(live[:i], live[i+1:]...)
					break
				}
			}
			return nil
		},
		listening: func() bool { return false },
	}, &stopped
}

func TestOwnedStopMatchesPackageDirectoriesAndNames(t *testing.T) {
	root := t.TempDir()
	cfg, err := LoadStorageConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "server", "work", "dfo-lan", "bin")
	probe := filepath.Join(root, "server", "work", "dfo_probe_tools")
	rows := []stopProcess{
		{PID: 101, Name: "wireprobe-pvf.exe", Path: filepath.Join(bin, "wireprobe-pvf.exe")},
		{PID: 102, Name: "WIREPROBE-NEW-CANDIDATE.EXE", Path: strings.ToUpper(filepath.Join(bin, "wireprobe-new-candidate.exe"))},
		{PID: 103, Name: "probe.exe", Path: filepath.Join(probe, "probe.exe")},
		{PID: 104, Name: "probe-rebuilt.exe", Path: filepath.Join(probe, "probe-rebuilt.exe")},
		{PID: 201, Name: "wireprobe-pvf.exe", Path: filepath.Join(root, "other-package", "wireprobe-pvf.exe")},
		{PID: 202, Name: "wireprobe-pvf.exe", Path: filepath.Join(bin+"-other", "wireprobe-pvf.exe")},
		{PID: 203, Name: "probe.exe", Path: filepath.Join(bin, "probe.exe")},
		{PID: 204, Name: "wireprobe.exe", Path: filepath.Join(probe, "wireprobe.exe")},
		{PID: 205, Name: "DFO.exe", Path: filepath.Join(bin, "DFO.exe")},
		{PID: 206, Name: "postgres.exe", Path: filepath.Join(bin, "postgres.exe")},
		{PID: 207, Name: "wireprobe.exe", Path: "wireprobe.exe"},
		{PID: 208, Name: "wireprobe.exe", Path: filepath.Join(bin, "renamed.exe")},
		{PID: uint32(os.Getpid()), Name: "wireprobe.exe", Path: filepath.Join(bin, "wireprobe.exe")},
	}
	ops, stopped := fakeStopOps(rows)
	var logged []string
	report, err := stopWithProcesses(context.Background(), cfg, true, func(format string, args ...any) {
		logged = append(logged, fmt.Sprintf(format, args...))
	}, ops)
	if err != nil || len(report.Matched) != 4 || len(*stopped) != 0 || len(report.Executed) != 0 {
		t.Fatalf("dry-run ownership or side effect: %+v %v stopped=%v", report, err, *stopped)
	}
	for i, action := range report.Matched {
		if action.PID != rows[i].PID || action.Path != rows[i].Path || !strings.Contains(logged[i], rows[i].Path) {
			t.Fatalf("dry-run concealed actual pid/image: %+v %v", action, logged)
		}
	}
	report, err = stopWithProcesses(context.Background(), cfg, false, nil, ops)
	if err != nil || len(report.Executed) != 4 || !reflect.DeepEqual(*stopped, rows[:4]) {
		t.Fatalf("owned stop selected foreign/client/PG image: %+v %v stopped=%v", report, err, *stopped)
	}
	second, err := stopWithProcesses(context.Background(), cfg, false, nil, ops)
	if err != nil || len(second.Matched) != 0 || len(second.Executed) != 0 {
		t.Fatalf("stop was not idempotent: %+v %v", second, err)
	}
}

func TestOwnedStopRefusesUnscopedOrSerializedRoot(t *testing.T) {
	if _, err := StopPlan(StorageConfig{Driver: "sqlite"}); err == nil {
		t.Fatal("accepted stop without a package root")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "server", "work", "dfo-lan", "runtime", "storage")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "local.json"), []byte(`{"driver":"sqlite","sqlite_path":"dfolan.sqlite3","serverRoot":"C:/foreign","server_root":"C:/foreign"}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadStorageConfig(root)
	if err != nil || cfg.serverRoot != root {
		t.Fatalf("JSON overrode private root: %+v %v", cfg, err)
	}
	if lease, applicable := AdminLeasePath(cfg); !applicable || lease != filepath.Join(dir, "dfolan.sqlite3.admin-guard") {
		t.Fatalf("lease is not beside the actual config-relative DB: %q %v", lease, applicable)
	}
	raw, err := json.Marshal(cfg)
	var encoded map[string]any
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		t.Fatal(err)
	}
	if _, rootKey := encoded["serverRoot"]; rootKey || encoded["server_root"] != nil {
		t.Fatalf("process scope was serialized: %s %v", raw, err)
	}
}

func TestOwnedStopReportsInventoryAndTerminationFailures(t *testing.T) {
	root := t.TempDir()
	cfg, _ := LoadStorageConfig(root)
	row := stopProcess{PID: 111, Name: "wireprobe.exe", Path: filepath.Join(root, "server", "work", "dfo-lan", "bin", "wireprobe.exe")}
	for _, gone := range []bool{false, true} {
		calls := 0
		ops := stopProcessOps{
			inventory: func(context.Context) ([]stopProcess, error) {
				calls++
				if gone && calls > 1 {
					return nil, nil
				}
				return []stopProcess{row}, nil
			},
			terminate: func(context.Context, stopProcess) error { return errors.New("access denied") },
			listening: func() bool { return !gone },
		}
		report, err := stopWithProcesses(context.Background(), cfg, false, nil, ops)
		if gone {
			if err != nil || len(report.Executed) != 1 {
				t.Fatalf("already disappeared process was a failure: %+v %v", report, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), row.Path) || !strings.Contains(err.Error(), "access denied") || len(report.Executed) != 0 || !report.GatewayUp {
			t.Fatalf("live failure was concealed: %+v %v", report, err)
		}
	}
	ops, _ := fakeStopOps(nil)
	ops.inventory = func(context.Context) ([]stopProcess, error) { return nil, errors.New("snapshot failed") }
	if _, err := stopWithProcesses(context.Background(), cfg, false, nil, ops); err == nil || !strings.Contains(err.Error(), "snapshot failed") {
		t.Fatalf("inventory failure concealed: %v", err)
	}
}

func TestOwnedStopDoesNotTerminateUninspectableOrReusedPID(t *testing.T) {
	cfg, _ := LoadStorageConfig(t.TempDir())
	owned := stopProcess{PID: 311, Name: "wireprobe.exe", Path: filepath.Join(cfg.serverRoot, "server", "work", "dfo-lan", "bin", "wireprobe.exe")}
	ops, stopped := fakeStopOps([]stopProcess{{PID: owned.PID, Name: owned.Name, Err: errors.New("image access denied")}})
	if _, err := stopWithProcesses(context.Background(), cfg, false, nil, ops); err == nil || len(*stopped) != 0 {
		t.Fatalf("unknown image was terminated or failure concealed: %v stopped=%v", err, *stopped)
	}
	calls := 0
	ops.inventory = func(context.Context) ([]stopProcess, error) {
		calls++
		if calls == 1 {
			return []stopProcess{owned}, nil
		}
		return []stopProcess{{PID: owned.PID, Name: "DFO.exe", Path: filepath.Join(cfg.serverRoot, "foreign", "DFO.exe")}}, nil
	}
	ops.terminate = func(context.Context, stopProcess) error { return errors.New("process image changed; left running") }
	report, err := stopWithProcesses(context.Background(), cfg, false, nil, ops)
	if err == nil || !strings.Contains(err.Error(), "image changed") || len(report.Executed) != 0 {
		t.Fatalf("reused PID was reported as terminated: %+v %v", report, err)
	}
}

func TestOwnedStopKeepsLiveAndUnknownLeaseHolders(t *testing.T) {
	cfg, _ := LoadStorageConfig(t.TempDir())
	cfg.SQLitePath = filepath.Join(cfg.serverRoot, "save.sqlite3")
	lease := cfg.SQLitePath + ".admin-guard"
	if err := os.WriteFile(lease, []byte("4242"), 0600); err != nil {
		t.Fatal(err)
	}
	previous := processStatus
	t.Cleanup(func() { processStatus = previous })
	for _, status := range []PidStatus{PidAlive, PidUnknown, PidGone} {
		processStatus = func(int) PidStatus { return status }
		ops, _ := fakeStopOps(nil)
		if _, err := stopWithProcesses(context.Background(), cfg, false, nil, ops); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(lease)
		if status == PidGone && !os.IsNotExist(err) || status != PidGone && err != nil {
			t.Fatalf("lease status %d handled incorrectly: %v", status, err)
		}
	}
}
