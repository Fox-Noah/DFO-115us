//go:build windows

package launcher

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func stopImagePath(handle windows.Handle) (string, error) {
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:size]), nil
}

func inventoryStopProcesses(ctx context.Context) ([]stopProcess, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	err = windows.Process32First(snapshot, &entry)
	var out []stopProcess
	for err == nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := windows.UTF16ToString(entry.ExeFile[:])
		row := stopProcess{PID: entry.ProcessID, Name: name}
		if stopCandidateName(name) {
			handle, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, entry.ProcessID)
			if openErr == nil {
				row.Path, row.Err = stopImagePath(handle)
				if row.Err != nil {
					if event, err := windows.WaitForSingleObject(handle, 0); err == nil && event == windows.WAIT_OBJECT_0 {
						row.Err = nil // exited while the snapshot was being inspected
					}
				}
				windows.CloseHandle(handle)
			} else if !errors.Is(openErr, windows.ERROR_INVALID_PARAMETER) {
				row.Err = openErr
			}
			if row.Path != "" || row.Err != nil {
				out = append(out, row)
			}
		} else {
			// Preserve PID presence even for unrelated names. A PID reused by
			// another image must not be reported as our successfully stopped one.
			out = append(out, row)
		}
		err = windows.Process32Next(snapshot, &entry)
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return out, nil
}

func terminateStopProcess(ctx context.Context, row stopProcess) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, row.PID)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil // already exited between inventory and opening its handle
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	if event, err := windows.WaitForSingleObject(handle, 0); err != nil {
		return err
	} else if event == windows.WAIT_OBJECT_0 {
		return nil
	}
	image, err := stopImagePath(handle)
	if err != nil {
		return err
	}
	if !strings.EqualFold(image, row.Path) {
		return fmt.Errorf("process image changed to %s; left running", image)
	}
	if err := windows.TerminateProcess(handle, 1); err != nil {
		return err
	}
	event, err := windows.WaitForSingleObject(handle, 1500)
	if err != nil {
		return err
	}
	if event != windows.WAIT_OBJECT_0 {
		return errors.New("process did not exit within 1500ms")
	}
	return nil
}
