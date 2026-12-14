//go:build !darwin

package selfupdate

import "errors"

func SwapBundles(target, candidate string) error {
	return errors.New("application bundle replacement requires macOS")
}
