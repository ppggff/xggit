package tag

import (
	"testing"
	"xggit/internal/pagekind"
)

func TestSummaryIdentifiesTheInstalledTagWhileLoading(t *testing.T) {
	s := State{}.WithName("next")
	if s.PageSummary(pagekind.File, "rev", Content{}, true, nil) != nil {
		t.Fatal("wrong page")
	}
	if v := s.PageSummary(pagekind.Tag, "rev", Content{}, false, nil); v.Name != "next" || v.Revision != "rev" || v.Loaded || v.RequestID != "" {
		t.Fatal(v)
	}
	if v := s.PageSummary(pagekind.Tag, "rev", Content{}, true, func() string { return "reading" }); v.RequestID != "reading" {
		t.Fatal(v)
	}
}
