package cli

import (
	"testing"
)

func TestDisplayedReadingKeepsRenameSideSeparateFromListPath(t *testing.T) {
	v := DisplayedReading{Commit: "c", Old: "o", New: "n", Scope: "s"}
	if target := v.OnSide("", nil, nil); target.Kind != "commit" || target.Commit != "c" || target.Scope != "s" {
		t.Fatal(target)
	}
	v.Path = "listed"
	if d := v.OnSide("", nil, nil); d.Kind != "file" || d.Path != "listed" || d.ListPath != "listed" {
		t.Fatal(d)
	}
	v.Diff = true
	source := func(old bool) (string, string) {
		if old {
			return "o", "old/name"
		}
		return "n", "new/name"
	}
	for _, tc := range []struct {
		side            string
		old             bool
		want, rev, path string
	}{
		{"", true, "old", "o", "old/name"}, {"", false, "new", "n", "new/name"}, {"old", false, "old", "o", "old/name"}, {"new", true, "new", "n", "new/name"},
	} {
		d := v.OnSide(tc.side, func() bool {
			if tc.side != "" {
				t.Fatal("read active side")
			}
			return tc.old
		}, source)
		if d.Kind != "diff" || d.Side != tc.want || d.Version != tc.rev || d.Path != tc.path || d.ListPath != "listed" {
			t.Error(tc, d)
		}
	}
	if v.OnSide("third", nil, nil) != (ReadingAddress{}) {
		t.Fatal("unknown side")
	}
	v.Preview, v.Source, v.SourcePath, v.Revision = 1, true, "source", "r"
	if d := v.OnSide("ignored", nil, nil); d.Kind != "source" || d.Path != "source" || d.Version != "r" || d.Side != "" || d.ListPath != "listed" {
		t.Fatal(d)
	}
}
