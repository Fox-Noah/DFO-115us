package launcher

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GuardSessionLifetime binds this orchestration process and every descendant to
// the actual session owner. A short-lived Python startup helper passes its own
// parent explicitly; direct CLI launches use their immediate parent.
func GuardSessionLifetime(ownerPID int) error {
	if ownerPID <= 0 || uint64(ownerPID) > uint64(^uint32(0)) || ownerPID == os.Getpid() {
		return fmt.Errorf("invalid session owner PID %d", ownerPID)
	}
	owner, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(ownerPID))
	if err != nil {
		return fmt.Errorf("open session owner %d: %w", ownerPID, err)
	}
	fail := func(err error) error {
		_ = windows.CloseHandle(owner)
		return err
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(owner, &created, &exited, &kernel, &user); err != nil {
		return fail(fmt.Errorf("read session owner %d: %w", ownerPID, err))
	}
	var selfCreated windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &selfCreated, &exited, &kernel, &user); err != nil {
		return fail(err)
	}
	if created.Nanoseconds() > selfCreated.Nanoseconds() {
		return fail(fmt.Errorf("session owner PID %d was reused", ownerPID))
	}
	state, err := windows.WaitForSingleObject(owner, 0)
	if err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		return fail(fmt.Errorf("session owner %d has exited (wait=%d, error=%v)", ownerPID, state, err))
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fail(fmt.Errorf("create session job: %w", err))
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err == nil {
		err = windows.AssignProcessToJobObject(job, windows.CurrentProcess())
	}
	if err != nil {
		_ = windows.CloseHandle(job)
		return fail(fmt.Errorf("bind session job: %w", err))
	}
	// The job handle is non-inheritable and intentionally lives until process exit.
	// Closing it here (or in a defer) would terminate this process as well. Windows
	// closes it even after TerminateProcess/crash, then kills the entire child tree.
	go func() {
		state, err := windows.WaitForSingleObject(owner, windows.INFINITE)
		_ = windows.CloseHandle(owner)
		fmt.Fprintf(os.Stderr, "Session owner %d exited; stopping session tree (wait=%d, error=%v).\n", ownerPID, state, err)
		_ = windows.TerminateJobObject(job, 0)
		os.Exit(0)
	}()
	return nil
}
