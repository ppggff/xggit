package app

import (
	"fmt"
	"math"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/navigationui"

	"github.com/egoist/mygo/ui"
)

func TestSidebarDragHeaderTracksPreviewWithoutSavingEveryFrame(t *testing.T) {
	a, _, _ := operationFixture(t)
	tt := ui.NewTester(a.shellView, 1100, 720)
	settleKeyboard(tt)
	d, ok := tt.Find("Divider")
	if !ok {
		t.Fatal("missing divider")
	}
	before := a.prefs.Sidebar
	roots := len(a.commands.order)
	x, y := d.X+d.W/2, d.Y+d.H/2
	tt.Press(x, y)
	tt.Move(x+70, y)
	settleKeyboard(tt)
	seam, _ := tt.Find("侧栏标题分隔线")
	moved, _ := tt.Find("Divider")
	if math.Abs(float64(seam.X-moved.X)) > 3 {
		t.Fatalf("header stayed behind during drag: header=%v divider=%v", seam, moved)
	}
	if a.prefs.Sidebar != before || len(a.commands.order) != roots {
		t.Fatal("drag preview saved before release")
	}
	tt.Release(x+70, y)
	settleKeyboard(tt)
	if a.prefs.Sidebar <= before || len(a.commands.order) != roots+1 {
		t.Fatal("release did not save exactly once")
	}
}

func TestSidebarUpwardScrollKeepsReadingWithoutNotice(t *testing.T) {
	a, s, _, _ := keyboardFixture(t)
	s.refs = nil
	for i := 0; i < 100; i++ {
		s.refs = append(s.refs, gitread.Ref{Name: fmt.Sprintf("refs/heads/branch-%03d", i), Kind: "branch"})
	}
	tt := ui.NewTester(a.view, 1100, 700)
	settleKeyboard(tt)
	area, ok := tt.Find("侧栏列表")
	if !ok {
		t.Fatal("missing sidebar")
	}
	x, y := area.X+area.W/2, area.Y+area.H/2
	tt.Scroll(x, y, 0, 650)
	settleKeyboard(tt)
	before := s.current().sideReading.Position()
	if before.Row < 5 {
		t.Fatal("fixture did not scroll", before)
	}
	roots := len(a.commands.order)
	tt.Scroll(x, y, 0, -21)
	settleKeyboard(tt)
	if a.error != "" || a.UIState().Notifications.Count != 0 {
		t.Fatal("ordinary upward scroll generated error", a.error)
	}
	if s.current().sideReading.Position().Offset < 0 || s.current().sideReading.Position().Row >= before.Row || len(a.commands.order) != roots {
		t.Fatal("invalid final pose or replay", before, s.current().sideReading.Position())
	}
}

func TestSidebarReadingStillRejectsMalformedPositions(t *testing.T) {
	for _, kind := range []string{"negative-row", "nan", "infinity", "transient"} {
		t.Run(kind, func(t *testing.T) {
			a := sidebarFixture(t)
			s := a.current()
			var f sidebarFrame
			_ = ui.NewTester(func(c *ui.Context) { f = a.sidebarProjection(c, s) }, 600, 500)
			report := navigationui.Report{Scene: f.scene, Reading: f.model.Values().Sidebar.Reading}
			switch kind {
			case "negative-row":
				report.Reading.Position.Row = -1
			case "nan":
				report.Reading.Position.Offset = math.NaN()
			case "infinity":
				report.Reading.Position.Offset = math.Inf(1)
			default:
				report.Reading.Position.Offset = -1
			}
			before := s.current().sideReading.Position()
			err := a.consumeSidebarReport(f, report)
			if (err == nil) != (kind == "transient") || s.current().sideReading.Position() != before {
				t.Fatal("reading admission changed", kind, err)
			}
		})
	}
}
