//go:build !darwin && !linux && !windows

package filelock

import (
	"errors"
	"os"
)

func TryLock(*os.File) error { return errors.New("diagnostic file locking unavailable") }

func Unlock(*os.File) error { return errors.New("diagnostic file unlocking unavailable") }
