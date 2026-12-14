package selfupdate

import "golang.org/x/sys/unix"

func SwapBundles(target, candidate string) error {
	return unix.RenamexNp(target, candidate, unix.RENAME_SWAP)
}
