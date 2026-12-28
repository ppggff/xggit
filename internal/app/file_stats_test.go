package app

import (
	"fmt"
	"testing"
	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestFileStatsFollowLoadedIdentityAndSnapshot(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	setFileIdentity(p, gitread.File{Path: "a"})
	{
		updatedFile := p.File()
		updatedFile.Stats = &gitread.LineStats{Added: 12, Deleted: 5}
		p.installPageState(p.WithFile(updatedFile))
	}
	rememberDetail(p)
	setFileIdentity(p, gitread.File{Path: "b"})
	if p.File().Stats != nil || p.detail.shown.File().Stats.Added != 12 {
		t.Fatal("stale stats or snapshot lost")
	}
	{
		updatedFile := p.File()
		updatedFile.Stats = &gitread.LineStats{Added: 1}
		p.installPageState(p.WithFile(updatedFile))
	}
	p.clearCommitDetails("")
	if p.File().Stats != nil {
		t.Fatal("empty details retained totals")
	}
}
func TestFileStatsColumnAndNoToolbarDuplication(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = p.files.WithFiles([]gitread.File{{Path: "a.go", Status: "M", Stats: &gitread.LineStats{Added: 12, Deleted: 5}}, {Path: "b.png", Stats: &gitread.LineStats{Binary: true}}}, p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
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
	{
		updatedFile := p.File()
		updatedFile.Stats = p.files.Files()[0].Stats
		p.installPageState(p.WithFile(updatedFile))
	}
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
			p.files = p.files.WithFiles([]gitread.File{{Path: "rpccall_pb.c", Status: "M", Stats: &stats}}, p.Mode() == 1)
			p.files = p.files.Arranged(p.Mode() == 1, true)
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
