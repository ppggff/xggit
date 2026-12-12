package filebodyui

import (
	"strings"
	"testing"
	"xggit/internal/filebodyview"
)

func TestPathHintPreservesBothRenameEndpoints(t *testing.T) {
	s := filebodyview.Surface{Path: "new/name.go", FileStats: "+1 −2"}
	hint := filePathHint(s, [2]filebodyview.DiffSource{{Label: "旧侧 aa", Tooltip: "aaaa\nold/name.go"}, {Label: "新侧 bb", Tooltip: "bbbb\nnew/name.go"}})
	for _, part := range []string{"aaaa", "bbbb", "old/name.go", "new/name.go", "+1 −2", "旧侧", "新侧"} {
		if !strings.Contains(hint, part) {
			t.Fatal(part, hint)
		}
	}
}
