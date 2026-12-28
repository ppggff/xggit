package files

import (
	"slices"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestDirectoryObservationIsOrderedAndReadOnly(t *testing.T) {
	var s State
	if v := ExpandedFolders(s); v == nil || len(v) != 0 {
		t.Fatal("missing empty array")
	}
	if got := DescribeDirectories(s, pagekind.Search, func() string { t.Fatal("read hidden tree token"); return "" }); got.Count != 0 || got.Omitted != 0 || got.Token != "" {
		t.Fatal(got)
	}
	s = s.WithFiles([]gitread.File{{Path: "src/x"}}, false).WithHidden(true).WithReading(Reading{Paused: true}).Opening("z", "a")
	if d := DescribeList(s); d.Count != 1 || d.Visible {
		t.Fatal(d)
	}
	v := ExpandedFolders(s)
	if !slices.Equal(v, []string{"a", "z"}) {
		t.Fatal(v)
	}
	v[0] = "changed"
	d := DescribeDirectories(s, pagekind.History, func() string { return "token" })
	if !d.Paused || d.Token != "token" || d.Count != len(d.Folders)+d.Omitted || !s.Opened("a") {
		t.Fatal(d)
	}
}
