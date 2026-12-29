package navigator

import (
	"testing"

	"xggit/internal/feature"
)

func TestCompanionWindowDisclosesOnlyPanelIdentity(t *testing.T) {
	v := (Model[int, int]{}).WithOpen(true)
	want := feature.PanelSummary{Panel: "navigator", Visible: true, Session: 0}
	first := v.WindowFact()
	if *first != want {
		t.Fatal(first)
	}
	first.Visible = false
	if !v.Open() || *v.WindowFact() != want {
		t.Fatal("shared fact")
	}
}
