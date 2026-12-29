package files

import (
	"errors"
	"math"
	"slices"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/filetreecommand"
	"xggit/internal/filetreeview"
	"xggit/internal/gitread"
)

func TestTreeEventsUseOriginalFrameAndStopAtFirstCommand(t *testing.T) {
	front := func() bool { return false }
	for _, tc := range []struct{ other, loading, active, fail bool }{{true, true, false, true}, {false, true, true, false}, {false, false, false, false}, {false, false, true, true}} {
		scene := "s"
		if tc.other {
			scene = "other"
		}
		if ok, err := Admit("s", scene, tc.loading, tc.active, front); ok || (err != nil) != tc.fail {
			t.Fatal(tc, err)
		}
	}
	if ok, err := Admit("s", "s", false, true, func() bool { return true }); !ok || err != nil {
		t.Fatal(err)
	}
	if DisplayOwner(0, true, func() int { return 1 }) != 1 || DisplayOwner(2, true, nil) != 2 || DisplayOwner(0, false, nil) != 0 {
		t.Fatal("loading owner")
	}
	var calls, advance int
	var outcomes []bool
	m := Events{Scene: "s", Token: "t", Current: func() bool { return true },
		Dispatch: func(a filetreecommand.Action) error {
			calls++
			if a.Target == "bad" {
				return errors.New("failed")
			}
			return nil
		},
		Outcome: func(v bool) { outcomes = append(outcomes, v) }, Advance: func() { advance++ }}
	action := func(k filetreeview.IntentKind) filetreecommand.Action {
		return filetreecommand.Action{Kind: k, Scene: "s", Token: "t", Source: "button"}
	}
	input, expand, choose := action(filetreeview.Input), action(filetreeview.Expand), action(filetreeview.SelectFile)
	if err := m.Deliver([]filetreecommand.Action{input, expand, choose, input}, "ignored"); err != nil || calls != 3 || advance != 2 || !slices.Equal(outcomes, []bool{true}) {
		t.Fatal(err, calls, advance, outcomes)
	}
	input.Token = "stale"
	expand.Source = "external"
	choose.Target = "bad"
	for _, a := range []filetreecommand.Action{input, expand, choose} {
		if m.Deliver([]filetreecommand.Action{a}, "") == nil {
			t.Fatal(a)
		}
	}
	if calls != 4 || !slices.Equal(outcomes, []bool{true, false, false}) || m.Deliver(nil, "read error") == nil {
		t.Fatal(calls, outcomes)
	}
	s := State{}
	r := filetreeview.Reading{Version: s.Place().Version}
	if !s.AcceptsPose(1, s.Rows(1), r, false) || s.AcceptsPose(1, s.Rows(1), r, true) || s.AcceptsPose(2, s.Rows(1), r, false) {
		t.Fatal("invalid pose")
	}
	r.Position.Offset = math.Inf(1)
	if s.AcceptsPose(1, s.Rows(1), r, false) {
		t.Fatal("infinite coordinate")
	}
}
func TestRowMenuRevalidatesAndSuppressesModuleBlame(t *testing.T) {
	s := browsing()
	c := RowContext{Target: BoundTarget(cmdkernel.Owner{RepoIdentity: "r", PageID: "p"}), Text: frame().Text, Known: func(string) bool { return true }, Valid: func() bool { return true },
		Current: "a/one.go", Module: true, Side: func() int { return 1 },
		Copies:      func(path string, add func(string, string, string, string)) { add("file-old-path", path, "copy", "old") },
		Destination: func(f gitread.File, side int, history bool) (string, string, bool) { return "rev", f.Path, true }}
	menu, actions := s.RowMenu(c.Current, c)
	if len(menu) != 6 || menu[2].Disabled || !menu[3].Disabled || c.Repository != "r" || c.Page != "p" {
		t.Fatal(menu)
	}
	if v, err := actions.Choice(menu[2].Key, "", nil); err != nil || v.Command != "file.history" {
		t.Fatal(v, err)
	}
	if _, err := actions.Choice(menu[3].Key, "", nil); err == nil {
		t.Fatal("disabled command")
	}
	if items, _ := s.RowMenu("a", c); len(items) != 0 {
		t.Fatal(items)
	}
	c.Loading = true
	if _, err := actions.Choice(menu[2].Key, c.Current, func(path string) Actions { _, a := s.RowMenu(path, c); return a }); err == nil {
		t.Fatal("menu was not rebuilt")
	}
}
