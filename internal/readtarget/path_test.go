package readtarget

import (
	"testing"

	"xggit/internal/gitread"
)

func TestPathTracksRenamesOnlyInItsSingleFile(t *testing.T) {
	p := ForFile(gitread.Comparison{New: "1"}, "old", "dir/b", 1)
	r := gitread.File{Path: "dir/b", OldPath: "dir/a", Status: "R092"}
	pair := gitread.Comparison{Old: "1", New: "2"}
	v := p.Configured(pair, "new", true, r)
	if v != ForFile(pair, "new", "dir/a", 1) || p.SinglePath != "dir/b" {
		t.Fatal(v, p)
	}
	if v.FileTitle("a", p) != "b" || v.FileTitle("other", p) != "other" || v.FileTitle("a", ReadingTarget{}) != "a" || (ReadingTarget{}).FileTitle(".", p) != "." {
		t.Error("title")
	}
	if got, ok := v.Renamed([]gitread.File{r}); !ok || got.SinglePath != "dir/b" || got.Side != 1 {
		t.Error(got, ok)
	}
	for _, r0 := range []gitread.File{{Path: r.Path, OldPath: r.OldPath, Status: "M"}, {Path: "x", OldPath: r.OldPath, Status: "R"}, {Path: r.Path, Status: "R"}} {
		if got := p.Configured(pair, "s", true, r0); got.SinglePath != p.SinglePath {
			t.Error(got)
		}
	}
	if p.Configured(pair, "s", false, r).SinglePath != p.SinglePath || (ReadingTarget{}).Configured(pair, "", true, gitread.File{OldPath: "a", Status: "R"}).SinglePath != "" {
		t.Error("swap scope")
	}
	for _, files := range [][]gitread.File{nil, {r, r}, {{OldPath: "bad", Path: "new"}}, {{OldPath: v.SinglePath}}} {
		if got, ok := v.Renamed(files); ok || got != v {
			t.Error(files, got, ok)
		}
	}
	if _, ok := (ReadingTarget{}).Renamed([]gitread.File{{Path: "a"}}); ok {
		t.Error("whole comparison was narrowed")
	}
}
