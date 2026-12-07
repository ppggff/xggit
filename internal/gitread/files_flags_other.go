//go:build !darwin && !linux

package gitread

// os.Root still confines paths; POSIX FIFO/open race acceptance targets macOS.
const nonblockingReadFlag = 0
