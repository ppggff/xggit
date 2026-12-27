package files

import "testing"

func TestFileIconUsesTheLastExtension(t *testing.T) {
	for path, want := range map[string]string{"图.PNG": "image", "a.jpg.TsX": "code", "a.go/README": "file", "a.abc": "file"} {
		if got := FileIcon(path); got != want {
			t.Error(path, got)
		}
	}
}
