package workspace

import (
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"
)

func TestResetLayoutSummaries(t *testing.T) {
	var missing pagekind.Kind
	if _, _, err := ResetLayout(missing, TabLayout{}); err == nil {
		t.Fatal("no page")
	}
	layout := TabLayout{PaneSplit: 24}
	b, a, err := ResetLayout(pagekind.Search, layout)
	if err != nil || b.Value != cmdkernel.Key(layout) || a.Value != "" || a.Field != string(pagekind.Search) {
		t.Fatal(b, a, err)
	}
	if b, a, err := ResetLayout(pagekind.Search, TabLayout{}); err != nil || a != b {
		t.Fatal(b, a, err)
	}
}
