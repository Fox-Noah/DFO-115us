package launcher

import (
	"context"
	"path/filepath"
	"strings"
)

type stopProcess struct {
	PID        uint32
	Name, Path string
	Err        error
}

type stopProcessOps struct {
	inventory func(context.Context) ([]stopProcess, error)
	terminate func(context.Context, stopProcess) error
	listening func() bool
}

func stopCandidateName(name string) bool {
	name = strings.ToLower(name)
	return name == "probe.exe" || name == "probe-rebuilt.exe" ||
		strings.HasPrefix(name, "wireprobe") && strings.HasSuffix(name, ".exe")
}

func matchesStopProcess(action Action, row stopProcess) bool {
	if action.Kind != "kill" || row.Err != nil || row.PID == 0 || !filepath.IsAbs(row.Path) || !filepath.IsAbs(action.Path) {
		return false
	}
	image, dir := strings.ToLower(filepath.Clean(row.Path)), strings.ToLower(filepath.Clean(action.Path))
	if !strings.EqualFold(filepath.Base(row.Path), row.Name) ||
		!strings.HasPrefix(image, strings.TrimRight(dir, string(filepath.Separator))+string(filepath.Separator)) {
		return false
	}
	matched, err := filepath.Match(strings.ToLower(action.Target), strings.ToLower(row.Name))
	return err == nil && matched
}
