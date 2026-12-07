package appexec

import (
	"errors"
	"fmt"
	"syscall"
)

// Win32 ERROR_INVALID_PARAMETER (also syscall's private
// _ERROR_INVALID_PARAMETER) means this process no longer exists.
const errorInvalidParameter = syscall.Errno(87)

func parentAlive(pid int) (bool, error) {
	handle, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, errorInvalidParameter) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer syscall.CloseHandle(handle)
	status, err := syscall.WaitForSingleObject(handle, 0)
	if err != nil {
		return false, err
	}
	switch status {
	case syscall.WAIT_OBJECT_0:
		return false, nil
	case syscall.WAIT_TIMEOUT:
		return true, nil
	}
	return false, fmt.Errorf("unexpected restart parent wait status %d", status)
}
