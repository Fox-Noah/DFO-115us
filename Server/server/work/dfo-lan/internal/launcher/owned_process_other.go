//go:build !windows

package launcher

import (
	"context"
	"errors"
)

func inventoryStopProcesses(context.Context) ([]stopProcess, error) {
	return nil, errors.New("package-owned Windows process inspection is unavailable on this platform")
}

func terminateStopProcess(context.Context, stopProcess) error {
	return errors.New("package-owned Windows process termination is unavailable on this platform")
}
