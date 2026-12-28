package detail

import (
	"testing"
)

func TestPendingModeAndUnavailableDisplay(t *testing.T) {
	next := 1
	s := State{}.WithHidden(true).WithInfo(true).WithFocused(true).WithNotice("prior")
	got := Describe(s, 0, &next, true, func() bool { t.Fatal("read unavailable detail"); return true })
	next = 0
	if got != (Display{Mode: "changes", Pending: "tree", Notice: "prior", Info: true, Focused: true}) {
		t.Fatal(got)
	}
	current := Describe(State{}, 1, nil, false, func() bool { return true })
	if current != (Display{Mode: "tree", Visible: true, Available: true}) {
		t.Fatal(current)
	}
}
