package viewui

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestTextCandidateCannotWriteProjectionAndRejectedEditReverts(t *testing.T) {
	projection := "seed"
	var candidate string
	var shown string
	tt := ui.NewTester(func(c *ui.Context) {
		edit := TextInput(c, "field", "owner-1", projection, TextDecoration{})
		shown = edit.Value
		input := edit.Element.Width(180).Label("field").AutoFocus()
		if input.Changed() {
			candidate = edit.Value
		}
	}, 220, 60)
	tt.Type("!")
	if projection != "seed" || candidate == "" || candidate == projection {
		t.Fatal("component wrote its source projection", projection, candidate)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if shown != projection || tt.Clipboard() != projection {
		t.Fatal("rejected candidate became retained business state")
	}
}

func TestTextCompositionAndEnterConsumeOnlyCommittedCandidate(t *testing.T) {
	value := ""
	edits, submits := 0, 0
	tt := ui.NewTester(func(c *ui.Context) {
		edit := TextInput(c, "field", "owner-1", value, TextDecoration{})
		input := edit.Element.Width(180).Label("field").AutoFocus()
		if input.Changed() {
			value = edit.Value
			edits++
		}
		input.OnSubmit(func() { submits++ })
	}, 220, 60)
	tt.Compose("zhong", 5)
	if value != "" || edits != 0 || submits != 0 {
		t.Fatal("preedit published as business text")
	}
	tt.Type("中文")
	if value != "中文" || edits != 1 {
		t.Fatal("native commit lost or repeated", value, edits)
	}
	tt.Key(0, ui.KeyEnter)
	if value != "中文" || edits != 1 || submits != 1 {
		t.Fatal("Enter lost latest committed text", value, edits, submits)
	}
}
