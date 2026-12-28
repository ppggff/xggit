package clipboard

import (
	"errors"
	"testing"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/stdreader"
)

func TestCopyProjectionRejectsStaleRowsAndKeepsOriginalSections(t *testing.T) {
	absent := func() (gitread.File, bool, bool) { return gitread.File{}, false, false }
	if VisiblePath("file", "file", true, nil).Known() || VisiblePath("", "", false, nil).Known() || VisiblePath("old", "file", false, absent).Options(nil) != nil || !VisiblePath("file", "file", false, absent).Known() {
		t.Fatal("invalid path admitted or current path lost")
	}
	lookup := func() (gitread.File, bool, bool) { return gitread.File{OldPath: "before"}, true, false }
	paths := VisiblePath("now", "now", false, lookup).Options(nil)
	if value, err := ResolveMetadata("file-old-path", "now", nil, nil, nil, func() []Option { return paths }, nil); value != "before" || err != nil {
		t.Fatal(value, err)
	}
	if HeaderOptions(true, true, false, nil, nil, nil) != nil || HeaderOptions(true, false, true, nil, nil, nil) != nil {
		t.Fatal("read stale header")
	}
	failed := func() (filereading.DiffView, error) { return filereading.DiffView{}, errors.New("stale") }
	if HeaderOptions(true, false, false, failed, nil, nil) != nil {
		t.Fatal("stale view")
	}
	view := filereading.DiffView{}
	read := func() (filereading.DiffView, error) { return view, nil }
	if HeaderOptions(true, false, false, read, nil, nil) != nil {
		t.Fatal("empty view")
	}
	h := stdreader.DiffHunkRange{OldStart: 3, OldEnd: 5, NewStart: 3, NewEnd: 6}
	view.Visible, view.Headers = []stdreader.DiffHunkRange{h}, []string{"hidden"}
	headers := HeaderOptions(true, false, false, read, func() string { return "doc" }, nil)
	if len(headers) != 1 || headers[0].Text != h.Header("") {
		t.Fatal(headers)
	}
	if _, err := ResolveMetadata("hunk-header", headers[0].Target, nil, nil, nil, nil, func() []Option { return headers }); err != nil {
		t.Fatal(err)
	}
	many := make([]Option, 128)
	out := PageTargets(append(paths, many...), headers)
	if len(out) != 128 || out[0].Revision != TextKey(paths[0].Text) || out[127].Kind == "hunk-header" {
		t.Fatal("truncation or revision changed")
	}
}
