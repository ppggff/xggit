package search

import (
	"testing"

	"xggit/internal/pagekind"
)

func TestEmptySearchReloadStillRespectsAppliedAndLegacyQueries(t *testing.T) {
	empty := SavedQuery{}
	if !empty.EmptyOnRestore(pagekind.Search, true) || empty.EmptyOnRestore(pagekind.Search, false) || empty.EmptyOnRestore(pagekind.History, true) {
		t.Fatal("empty or legacy query")
	}
	if (SavedQuery{SearchApplied: true}).EmptyOnRestore(pagekind.Search, true) || (SavedQuery{AppliedSearch: "stored"}).EmptyOnRestore(pagekind.Search, true) {
		t.Fatal("applied query skipped")
	}
}
