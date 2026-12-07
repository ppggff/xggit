//go:build darwin || linux

package filelock

import (
	"os"
	"syscall"
)

func TryLock(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

// Unlock releases the shared open-file-description lock before Close, including
// transient references inherited by a child between fork and exec.
func Unlock(file *os.File) error { return syscall.Flock(int(file.Fd()), syscall.LOCK_UN) }
