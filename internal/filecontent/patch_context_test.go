package filecontent

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestSamePatchChangesIgnoresHowMuchContextIsAround(t *testing.T) {
	parse := func(hunk string) editor.FilePatch {
		t.Helper()
		files, err := editor.ParsePatch("--- a/a.txt\n+++ b/a.txt\n" + hunk)
		if err != nil {
			t.Fatal(err)
		}
		return files[0]
	}
	for name, c := range map[string]struct {
		wide, narrow, other string
	}{
		"an added line":   {"@@ -1,2 +1,3 @@\n one\n+mid\n two\n", "@@ -1,0 +2 @@\n+mid\n", "@@ -2,0 +3 @@\n+mid\n"},
		"a deleted line":  {"@@ -1,3 +1,2 @@\n one\n-mid\n two\n", "@@ -2 +1,0 @@\n-mid\n", "@@ -2 +1,0 @@\n-low\n"},
		"no last newline": {"@@ -1,2 +1,2 @@\n one\n-two\n\\ No newline at end of file\n+two\n", "@@ -2 +2 @@\n-two\n\\ No newline at end of file\n+two\n", "@@ -2 +2 @@\n-one\n+two\n"},
	} {
		if !samePatchChanges(parse(c.wide), parse(c.narrow)) {
			t.Error(name, "differs with less context")
		}
		if samePatchChanges(parse(c.wide), parse(c.other)) {
			t.Error(name, "equals another change")
		}
	}
}
