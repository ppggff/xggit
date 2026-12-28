package search

import (
	"testing"
	"xggit/internal/pagekind"
)

func TestAppliedQueryRequiresSearchResultsAndKeepsTheirInput(t *testing.T) {
	s := State{}
	if s.AppliedQuery(pagekind.Search, "v") != nil {
		t.Fatal("unshown")
	}
	s = s.WithResults(Target{}, Results{query: Query{Text: "applied", Regexp: true}})
	if s.AppliedQuery(pagekind.History, "v") != nil {
		t.Fatal("different page")
	}
	q := s.AppliedQuery(pagekind.Search, "v")
	if q == nil || q.Text != "applied" || !q.Regexp || q.Revision != "v" {
		t.Fatal(q)
	}
}
