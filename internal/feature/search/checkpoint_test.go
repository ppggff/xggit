package search

import "testing"

func TestLegacyAppliedTextIsIndependentOfNewDraft(t *testing.T) {
	old := SavedQuery{AppliedSearch: "submitted", AppliedSearchRegexp: true}
	for _, tc := range []struct{ text, query, want string }{{"text", "query", "text"}, {"", "query", "query"}, {"", "", ""}} {
		v := old.FromLegacy(tc.text, tc.query)
		if v.AppliedSearch != tc.want || v.SearchApplied != (tc.want != "") || !v.AppliedSearchRegexp || old.AppliedSearch != "submitted" {
			t.Fatal(tc, v)
		}
	}
	for _, inputs := range []bool{true, false} {
		for _, ran := range []bool{true, false} {
			for _, text := range []string{"", "submitted"} {
				if (SavedQuery{SearchApplied: ran, AppliedSearch: text}).ShouldRestore(inputs) != (!inputs || ran || text != "") {
					t.Fatal(inputs, ran, text)
				}
			}
		}
	}
}
