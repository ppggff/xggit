package workingcommentread

import (
	"testing"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui/editor"
)

func TestWorkingCommentLineMatching(t *testing.T) {
	patch, err := editor.ParsePatch("diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1,3 +1,6 @@\n top\n+shift\n-target\n+target\n+next\n+target\n bottom\n")
	if err != nil || len(patch) != 1 {
		t.Fatal("invalid fixture", err)
	}
	for _, c := range []struct {
		name, side, body, status string
		start, end, line         int
	}{
		{"original", "new", "target\n", "current", 3, 3, 3},
		{"moved range", "new", "target\nnext\n", "current", 2, 3, 3},
		{"ambiguous", "new", "target\n", "history", 2, 2, 0},
		{"same side", "old", "target\n", "current", 4, 4, 2},
		{"missing", "new", "elsewhere\n", "history", 2, 2, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			anchor := collaboration.Anchor{Side: c.side, Line: c.start, EndLine: c.end, Context: collaboration.Hash(c.body)}
			got := MatchLine(patch[0], anchor)
			if got.Status != c.status || got.Line != c.line {
				t.Errorf("got %#v, want %s at %d", got, c.status, c.line)
			}
		})
	}
	if got := MatchLine(editor.FilePatch{Binary: true}, collaboration.Anchor{Side: "new", Line: 1, EndLine: 1}); got.Status != "pending" {
		t.Fatal("unreadable content became history", got)
	}
}
