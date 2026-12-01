//go:build !windows

package launcher

// The deployed orchestration chain is Windows-only. Other platforms can still
// build and test the configuration/planning code without a Windows job object.
func GuardSessionLifetime(ownerPID int) error { return nil }
