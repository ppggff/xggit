package browse

import (
	"testing"
)

func TestChooserInitialFolderNeverUsesRemotePath(t *testing.T) {
	for _, v := range [][4]bool{{true}, {false, true}, {false, false, true}, {false, false, false, true}} {
		if _, ok := InitialFolder(v[0], v[1], v[2], v[3], nil); ok {
			t.Fatal(v)
		}
	}
	for _, local := range []bool{true, false} {
		folder, ok := InitialFolder(false, false, false, false, func() (string, bool) { return "/code/repo", local })
		if !ok || local && folder != "/code" || !local && folder != "" {
			t.Fatal(local, folder, ok)
		}
	}
}
