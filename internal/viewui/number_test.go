package viewui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/viewstate"
)

func TestNumberCandidateCannotWriteProjectionAndRejectedEditReverts(t *testing.T) {
	projection := viewstate.NumberInput{NumberDraft: viewstate.NumberDraft{Draft: "13", Valid: true, Initialized: true}}
	var candidate viewstate.NumberInput
	tt := ui.NewTester(func(c *ui.Context) {
		edit := NumberInput(c, "size", "settings-1", 13, 9, 30, 1, projection)
		edit.Element.Width(210).Label("size")
		if edit.State.Draft != projection.Draft {
			candidate = edit.State
		}
	}, 240, 60)
	r, ok := tt.Find("size")
	if !ok {
		t.Fatal("number input absent")
	}
	tt.ClickAt(r.X+12, r.Y+r.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("-")
	if projection.Draft != "13" || candidate.Draft != "-" || candidate.Valid {
		t.Fatal("invalid candidate was lost or wrote projection", projection, candidate)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != "13" {
		t.Fatal("rejected numeric candidate survived", tt.Clipboard())
	}
}
