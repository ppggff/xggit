package filecontent

import (
	"fmt"
	"slices"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui/editor"
)

func TestUnknownEncoding(t *testing.T) {
	if readableText([]byte{0xff}) || readableText([]byte{'a', 0}) {
		t.Fatal("binary rendered as text")
	}
	if !readableText([]byte("中文\r\n")) {
		t.Fatal("valid UTF8 rejected")
	}
}

func TestFileStatsIgnoreHeadersAndNoNewlineMarker(t *testing.T) {
	patch := "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1,3 +1,4 @@\n keep\n-old\n+new\n+extra\n tail\n@@ -20,1 +21,1 @@\n-last\n\\ No newline at end of file\n+replacement\n\\ No newline at end of file\n"
	files, err := editor.ParsePatch(patch)
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	got := statsForPatch(files[0])
	if got.Added != 3 || got.Deleted != 2 || got.Binary {
		t.Fatal(got)
	}
	// Extra unchanged context must not change totals.
	files[0].Hunks[0].Lines = append([]string{" before", " more"}, files[0].Hunks[0].Lines...)
	full := statsForPatch(files[0])
	if *full != *got {
		t.Fatal("context changed totals")
	}
	if !statsForPatch(editor.FilePatch{Binary: true}).Binary {
		t.Fatal("binary counted as text")
	}
}

func TestUntrackedLineStats(t *testing.T) {
	for _, tc := range []struct {
		text string
		n    int
	}{{"", 0}, {"one", 1}, {"one\n", 1}, {"one\r\ntwo\r\n", 2}, {"\n\n", 2}} {
		got := statsForUntracked([]byte(tc.text))
		if got.Added != tc.n || got.Deleted != 0 || got.Binary {
			t.Fatal(tc, got)
		}
	}
	if !statsForUntracked([]byte{0, 1, 2}).Binary {
		t.Fatal("binary reported as added lines")
	}
}

func fullPatch(t *testing.T) editor.FilePatch {
	t.Helper()
	var lines []string
	for i := range 240 {
		if i == 80 || i == 160 {
			lines = append(lines, "-old", "+new")
		} else {
			lines = append(lines, fmt.Sprintf(" line %d\t  ", i))
		}
	}
	return editor.FilePatch{OldName: "sample.txt", NewName: "sample.txt", Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 240, NewLines: 240, Lines: lines}}}
}

func compactPatch(t *testing.T) editor.FilePatch {
	full := fullPatch(t)
	return editor.FilePatch{OldName: full.OldName, NewName: full.NewName, Hunks: []editor.PatchHunk{
		{OldStart: 78, OldLines: 7, NewStart: 78, NewLines: 7, Section: "func first()", Lines: full.Hunks[0].Lines[77:85]},
		{OldStart: 158, OldLines: 7, NewStart: 158, NewLines: 7, Section: "func second()", Lines: full.Hunks[0].Lines[158:166]},
	}}
}

func TestDiffHeadersKeepSectionsOfOriginalRangesOnly(t *testing.T) {
	headers := NewDiffHeaders(compactPatch(t))
	original := stdreader.DiffHunkRange{OldStart: 77, OldEnd: 84, NewStart: 77, NewEnd: 84}
	if got := headers.Header(original); got != "@@ -78,7 +78,7 @@ func first()" {
		t.Fatal(got)
	}
	grown := original
	grown.OldStart, grown.NewStart = 67, 67
	if got := headers.Header(grown); got != "@@ -68,17 +68,17 @@" {
		t.Fatal(got)
	}
	if got := (*DiffHeaders)(nil).Header(original); got != "@@ -78,7 +78,7 @@" {
		t.Fatal(got)
	}
}

func TestSamePatchChangesRejectsWorktreeDrift(t *testing.T) {
	a, b := fullPatch(t), compactPatch(t)
	if !samePatchChanges(a, b) {
		t.Fatal("same changes rejected")
	}
	b.Hunks[1].OldStart++
	if samePatchChanges(a, b) {
		t.Fatal("shifted patch accepted")
	}
	b = compactPatch(t)
	b.Hunks[0].Lines = append([]string(nil), b.Hunks[0].Lines...)
	b.Hunks[0].Lines[4] = "+different"
	if samePatchChanges(a, b) {
		t.Fatal("different content accepted")
	}
	// Pure insertion/deletion headers use the preceding line on the empty side.
	for _, p := range []string{"@@ -0,0 +1,2 @@\n+one\n+two\n", "@@ -1,2 +0,0 @@\n-one\n-two\n"} {
		files, err := editor.ParsePatch("--- a/a.txt\n+++ b/a.txt\n" + p)
		if err != nil || !samePatchChanges(files[0], files[0]) {
			t.Fatal(err)
		}
	}
}

func TestTypeChangeCacheRejectsChangedPatch(t *testing.T) {
	var p payload
	p.File = gitread.File{Path: "x", Status: "T"}
	p.Patch = []byte("diff --git a/x b/x\ndeleted file mode 120000\n--- a/x\n+++ /dev/null\n@@ -1 +0,0 @@\n-before\n" +
		"diff --git a/x b/x\nnew file mode 100644\n--- /dev/null\n+++ b/x\n@@ -0,0 +1 @@\n+after\n")
	p.HeaderPatch = slices.Clone(p.Patch)
	if !cacheable(p) {
		t.Fatal("valid pair rejected")
	}
	p.HeaderPatch[len(p.HeaderPatch)-2] = 'X'
	if _, _, err := p.parsedPatches(); err == nil || cacheable(p) {
		t.Fatal("changed content accepted")
	}
}
