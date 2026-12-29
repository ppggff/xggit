package about

import (
	"testing"

	"xggit/internal/feature"
)

func TestCompanionWindowDisclosesOnlyPanelIdentity(t *testing.T) {
	v := New("release notes").WithOpen(true, 9)
	want := feature.PanelSummary{Panel: "about", Visible: true, Session: 9}
	first := v.WindowFact()
	if *first != want {
		t.Fatal(first)
	}
	first.Visible = false
	if !v.Open() || *v.WindowFact() != want {
		t.Fatal("shared fact")
	}
}
