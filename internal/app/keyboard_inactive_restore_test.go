package app

import (
	"encoding/json"
	"testing"
)

func TestKeyboardInactiveWindowPreservesInputRestorePose(t *testing.T) {
	a, _, _, tt := keyboardFixture(t)
	if err := tt.Click("侧边栏过滤"); err != nil {
		t.Fatal(err)
	}
	tt.Type("pending-filter")
	settleKeyboard(tt)
	before := a.resume.input.Focus()
	if before == "" {
		t.Fatal("missing focused input")
	}
	roots := a.commands.Len()
	tt.SetFocused(false)
	settleKeyboard(tt)
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Focus != before || !saved.Inputs[before].Focused {
		t.Fatal("window deactivation erased restoration target", saved.Focus, saved.Inputs[before])
	}
	if a.commands.Len() != roots {
		t.Fatal("deactivation replayed commands")
	}
	tt.SetFocused(true)
	settleKeyboard(tt)
	if !tt.Focused("侧边栏过滤") {
		t.Fatal("reactivation lost native focus")
	}
	if err := tt.Click("历史搜索"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.resume.input.Focus() == before || a.resume.input.Positions()[before].Focused {
		t.Fatal("real focus change incorrectly retained old target")
	}
}
