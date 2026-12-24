package app

import (
	"fmt"
	"testing"
	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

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
func TestFileStatsFollowLoadedIdentityAndSnapshot(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	setFileIdentity(p, gitread.File{Path: "a"})
	p.file.Stats = &fileChangeStats{Added: 12, Deleted: 5}
	rememberDetail(p)
	setFileIdentity(p, gitread.File{Path: "b"})
	if p.file.Stats != nil || p.detail.shown.file.Stats.Added != 12 {
		t.Fatal("stale stats or snapshot lost")
	}
	p.file.Stats = &fileChangeStats{Added: 1}
	p.clearCommitDetails("")
	if p.file.Stats != nil {
		t.Fatal("empty details retained totals")
	}
}
func TestFileStatsColumnAndNoToolbarDuplication(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = []gitread.File{{Path: "a.go", Status: "M", Stats: &gitread.LineStats{Added: 12, Deleted: 5}}, {Path: "b.png", Stats: &gitread.LineStats{Binary: true}}}
	p.buildTree()
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 340, 300)
	plus, ok := tt.Find("+12")
	if !ok {
		t.Fatal("missing list additions")
	}
	minus, ok := tt.Find("−5")
	if !ok || minus.X <= plus.X || minus.X+minus.W > 340 {
		t.Fatal("stats outside list column")
	}
	if _, ok := tt.Find("二进制"); !ok {
		t.Fatal("binary label missing")
	}
	p.file.Stats = p.files[0].Stats
	detail := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 500, 300)
	if _, ok := detail.Find("+12"); ok {
		t.Fatal("duplicate toolbar count")
	}
}

func TestFileColumnsFitCountsAndGiveRoomToNames(t *testing.T) {
	for _, theme := range []string{"", "gitweb"} {
		for _, stats := range []gitread.LineStats{{Added: 84}, {Added: 123456789, Deleted: 987654321}, {Binary: true}} {
			a := &App{prefs: defaults()}
			p := newPage(&gitread.Repo{}, "history", "history")
			p.files = []gitread.File{{Path: "rpccall_pb.c", Status: "M", Stats: &stats}}
			p.buildTree()
			a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(colors.Theme(theme))
				a.filesView(c, p)
			}, 270, 240)
			tt.Frame()
			column, _ := tt.Find("行数")
			if stats.Added == 84 && column.W >= 70 {
				t.Fatalf("small counts reserve too much room: %v", column.W)
			}
			name, ok := tt.Find("rpccall_pb.c")
			if !ok || name.W < 30 {
				t.Fatal("filename lost its space", name)
			}
			if stats.Binary {
				if _, ok := tt.Find("二进制"); !ok {
					t.Fatal("binary label lost")
				}
				continue
			}
			if mark, compact := tt.Find("±"); compact {
				if name.X+name.W > mark.X {
					t.Fatal("large statistics consumed name", name, mark)
				}
				continue
			}
			plus, ok := tt.Find(fmt.Sprintf("+%d", stats.Added))
			if !ok {
				t.Fatal("additions lost")
			}
			if stats.Deleted == 0 {
				if name.X+name.W > plus.X || plus.X+plus.W > 265.5 {
					t.Fatal("inline counts overlap name", name, plus)
				}
				continue
			}
			minus, ok := tt.Find(fmt.Sprintf("−%d", stats.Deleted))
			if !ok || plus.X+plus.W > minus.X || minus.X+minus.W > 265.5 || name.X+name.W > plus.X {
				t.Fatal("columns overlap or counts clipped", name, plus, minus)
			}
		}
	}
}
