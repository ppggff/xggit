package patchread

import (
	"strings"
	"testing"
)

func TestTypeChangeRequiresOneCompletePair(t *testing.T) {
	const del = "diff --git a/link b/link\ndeleted file mode 120000\n--- a/link\n+++ /dev/null\n@@ -1 +0,0 @@\n-old\n"
	const add = "diff --git a/link b/link\nnew file mode 100644\n--- /dev/null\n+++ b/link\n@@ -0,0 +1 @@\n+new\n"
	if p, err := Parse([]byte(del+add), "link", "T"); err != nil || len(p.Hunks) != 1 || p.OldMode != "120000" || p.NewMode != "100644" {
		t.Fatal(p, err)
	}
	for _, invalid := range []string{del, add, add + del, del + add + add, del + strings.ReplaceAll(add, "link", "other"), strings.Replace(del, "120000", "100755", 1) + add, del + strings.Replace(add, "+1 @@", "+2 @@", 1)} {
		if _, err := Parse([]byte(invalid), "link", "T"); err == nil {
			t.Fatalf("accepted unrelated or incomplete patches %q", invalid)
		}
	}
	if _, err := Parse([]byte(del+add), "link", "M"); err == nil {
		t.Fatal("merged records without a type change")
	}
	if _, err := Parse([]byte(del+add), "other", "T"); err == nil {
		t.Fatal("merged records for a different path")
	}
}
