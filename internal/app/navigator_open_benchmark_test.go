package app

import (
	"fmt"
	"testing"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func BenchmarkNavigatorOpen(b *testing.B) {
	b.Setenv("XGGIT_STATE_DIR", b.TempDir())
	a := stateScaleFixture("history", 78_000)
	s := a.current()
	published := s.current().timeline.Commits()
	for i := range published {
		published[i].Message = "Keep the transaction state across fixture retries"
	}
	published[77_998].Message = "Calibration adjustment for the network fixture"
	s.current().timeline = s.current().timeline.WithCommits(published)
	for i := range 1_500 {
		s.refs = append(s.refs, gitread.Ref{Name: fmt.Sprintf("refs/heads/topic/%04d", i), Kind: "branch", OID: s.current().timeline.ID(i)})
	}
	for _, i := range []int{0, 77_999} {
		c := s.current().timeline.Commit(i)
		a.prefs.Recent[s.repo.Identity()] = append(a.prefs.Recent[s.repo.Identity()], bookmark.Bookmark{Kind: "commit", Target: c.OID, Label: c.Subject()})
	}
	a.prefs.OperationsDisabled = true
	a.refreshTheme()
	tt := ui.NewTester(a.view, 1200, 760)
	tt.Frame()
	close := UICommandRequest{Version: UICommandSchema, ID: "panel.close", Arguments: cmdexec.EncodeArgs(navigatorInput{Panel: "navigator"}), Source: "shortcut"}
	open := UICommandRequest{Version: UICommandSchema, ID: "navigation.open", Source: "shortcut"}
	b.Run("command", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if result := a.ExecuteUICommand(open); result.Status != "completed" {
				b.Fatal(result)
			}
			b.StopTimer()
			a.ExecuteUICommand(close)
			tt.Frame()
			b.StartTimer()
		}
	})
	b.Run("shortcut-to-input", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			tt.Key(ui.Cmd, ui.KeyK)
			tt.Frame()
			if _, ok := tt.Find("快速跳转输入"); !a.navigator.Open() || !ok {
				b.Fatal("shortcut did not mount the navigator input")
			}
			b.StopTimer()
			a.ExecuteUICommand(close)
			tt.Frame()
			b.StartTimer()
		}
	})
	b.Run("first-query", func(b *testing.B) {
		b.ReportAllocs()
		search := UICommandRequest{Version: UICommandSchema, ID: "navigation.input", Arguments: cmdexec.EncodeArgs(navigatorInput{Query: cmdexec.Text("calibration adjustment")}), Source: "button"}
		for b.Loop() {
			b.StopTimer()
			if result := a.ExecuteUICommand(open); result.Status != "completed" {
				b.Fatal(result)
			}
			b.StartTimer()
			if result := a.ExecuteUICommand(search); result.Status != "completed" {
				b.Fatal(result)
			}
			if rows := a.navigator.Matches(); len(rows) != 1 || rows[0].Item.Target != s.current().timeline.ID(77_998) {
				b.Fatal("first search missed the loaded commit")
			}
			b.StopTimer()
			a.ExecuteUICommand(close)
			tt.Frame()
			b.StartTimer()
		}
	})
}
