package durablefile

import (
	"syscall"
	"unsafe"
)

var moveStorageFile = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")

func Replace(source, target string) error {
	from, err := syscall.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	to, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	const replaceExisting = 0x1
	const writeThrough = 0x8
	result, _, err := moveStorageFile.Call(uintptr(unsafe.Pointer(from)), uintptr(unsafe.Pointer(to)), replaceExisting|writeThrough)
	if result == 0 {
		return err
	}
	return nil
}

// The replacement above requests synchronous metadata updates on Windows.
func SyncDir(string) error { return nil }
