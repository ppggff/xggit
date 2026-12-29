package operations

import (
	"testing"

	"xggit/internal/feature"
)

func TestCompanionWindowDisclosesOnlyPanelIdentity(t *testing.T) {
	v := (State{}).WithOpen(true, 9)
	want := feature.PanelSummary{Panel: "operations", Visible: true, Session: 9}
	first := v.WindowFact()
	if *first != want {
		t.Fatal(first)
	}
	first.Visible = false
	if !v.Open() || *v.WindowFact() != want {
		t.Fatal("shared fact")
	}
}
