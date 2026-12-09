package viewui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestOrdinaryHintsDoNotRequireRichPreviewModifier(t *testing.T) {
	for _, mode := range []string{"shift", "alt", "always"} {
		t.Run(mode, func(t *testing.T) {
			var rich bool
			tt := ui.NewTester(func(c *ui.Context) {
				ConfigureHover(c, mode)
				rich = HoverAllowed(c)
				ui.Column(c).Padding(30).Children(func() {
					ui.Button(c, "Copy").Tooltip("Copy complete value")
				})
			}, 400, 180)
			bounds, _ := tt.Find("Copy")
			tt.Move(bounds.X+4, bounds.Y+4)
			tt.Advance(500 * time.Millisecond)
			if tt.HasText("Copy complete value") {
				t.Fatal("hint skipped initial delay")
			}
			tt.Advance(150 * time.Millisecond)
			if !tt.HasText("Copy complete value") || rich != (mode == "always") {
				t.Fatal("ordinary hint and rich preview policy were not separated", rich)
			}
			if after, _ := tt.Find("Copy"); after != bounds {
				t.Fatal("hint changed control geometry")
			}
		})
	}
}

func TestOrdinaryHintKeyboardFocusAndEscape(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ConfigureHover(c, "shift")
		ui.Column(c).Padding(30).Children(func() { ui.Button(c, "Copy").Tooltip("Full value") })
	}, 300, 150)
	tt.Key(0, ui.KeyTab)
	if !tt.HasText("Full value") {
		t.Fatal("keyboard focus did not reveal hint")
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("Full value") {
		t.Fatal("Escape did not dismiss hint")
	}
}

func TestRichPreviewModifiersRemainCompatible(t *testing.T) {
	for _, tc := range []struct {
		mode string
		mods ui.Modifiers
		want bool
	}{{"shift", 0, false}, {"shift", ui.Shift, true}, {"shift", ui.Alt, false}, {"alt", ui.Alt, true}, {"alt", ui.Shift, false}, {"always", 0, true}, {"", ui.Shift, true}} {
		if hoverAllows(tc.mode, tc.mods) != tc.want {
			t.Fatalf("policy changed: %+v", tc)
		}
	}
}

func TestListHoverKeepsSelectionAndScopesRowFeedback(t *testing.T) {
	var normal, quiet ui.ListState
	normalRow, quietRow := 1, 1
	normal.Selected, quiet.Selected = &normalRow, &quietRow
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			for i, state := range []*ui.ListState{&normal, &quiet} {
				ListHover(c, i == 1).Grow(1).FillHeight().Children(func() {
					ui.Table(c, state, []ui.TableColumn{{Title: "Files", Width: 200}}, 2, func(row, _ int) {
						labels := [2][2]string{{"Normal first", "Normal second"}, {"Quiet first", "Quiet second"}}
						ui.Text(c, labels[i][row])
					}).Fill()
				})
			}
		})
	}, 500, 180)
	check := func(label string, wantHover bool) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("could not find %s", label)
		}
		x, y := r.X+120, r.Y+r.H/2
		tt.Move(10, 160)
		before := tt.Image().RGBAAt(int(x), int(y))
		tt.Move(x, y)
		if after := tt.Image().RGBAAt(int(x), int(y)); (after != before) != wantHover {
			t.Fatalf("%s: mouse hover = %v, want %v", label, after != before, wantHover)
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Move(10, 160)
		if selected := tt.Image().RGBAAt(int(x), int(y)); selected == before {
			t.Fatalf("%s: click did not keep the selected row background", label)
		}
	}
	check("Normal first", true)
	check("Quiet first", false)
}
