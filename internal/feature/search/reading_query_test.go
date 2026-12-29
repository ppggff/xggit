package search

import (
	"testing"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
)

func TestReadingQueryKeepsShownWaitingSavedAndFailedDistinct(t *testing.T) {
	empty := SavedQuery{}
	if _, ok := empty.SavedReadingQuery(pagekind.Search, true, "draft", "old"); ok {
		t.Fatal("draft became applied")
	}
	if q, ok := empty.SavedReadingQuery(pagekind.Search, false, "", "old"); !ok || q.Text != "old" || empty.SearchApplied {
		t.Fatal(q, ok, empty)
	}
	shown := Query{Text: "shown", Regexp: true}
	next := Target{Query: Query{Text: "next"}}
	displayed := State{}.WithResults(Target{Query: shown}, ResultsOf(shown, searchread.Result{}))
	if q, ok := displayed.Awaiting(next).ReadingQuery(nil, nil); !ok || q != shown {
		t.Fatal(q, ok)
	}
	if q, ok := (State{}).Awaiting(next).ReadingQuery(nil, nil); !ok || q != next.Query {
		t.Fatal(q, ok)
	}
	if q, ok := (State{}).ReadingQuery(func() (Query, bool) { return Query{Text: "old"}, true }, nil); !ok || q.Text != "old" {
		t.Fatal(q, ok)
	}
	for _, k := range []string{"code", "other"} {
		q, ok := (State{}).ReadingQuery(func() (Query, bool) { return Query{}, false }, func() (string, Query) { return k, shown })
		if ok != (k == "code") || ok && q != shown {
			t.Fatal(k, q, ok)
		}
	}
}
