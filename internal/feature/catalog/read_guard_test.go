package catalog

import (
	"errors"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func TestBeforeReadingKeepsPendingWritesAndCatalogFencesSeparate(t *testing.T) {
	live := cmdkernel.Guard{SourceEpoch: 5}
	if g, done, stale := BeforeReading(false, func() cmdkernel.Guard { return live }, nil); !done || stale || g.SourceEpoch != 5 {
		t.Fatal(g, done, stale)
	}
	for _, v := range []error{nil, errors.New("replaced")} {
		if _, done, stale := BeforeReading(true, nil, func() error { return v }); done || stale != (v != nil) {
			t.Fatal(v, done, stale)
		}
	}
	query := gitread.Query{Path: "a"}
	first := ReadingGuard(live, false, 2, query)
	both := ReadingGuard(first, true, 3, query)
	if len(both.Requests) != 4 || both.Requests[0].Lane != "catalog-reading-choice" || both.Requests[0].Generation != 2 || both.Requests[1].Lane != "catalog-reading-query:"+cmdkernel.Key(query) || both.Requests[2].Lane != "catalog-reload-choice" || both.Requests[2].Generation != 3 || both.Requests[3].Lane != "catalog-reload-query:"+cmdkernel.Key(query) {
		t.Fatal(both)
	}
}
