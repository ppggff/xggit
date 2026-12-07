//go:build darwin || linux

package gitread

import "syscall"

const nonblockingReadFlag = syscall.O_NONBLOCK
