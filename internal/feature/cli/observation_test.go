package cli

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/pagekind"
)

func TestPageLoadsUsePublishedContentAndRespectRestore(t *testing.T) {
	var idle cmdexec.LoadStatus
	c := PageContent{History: true, Files: true, Source: true, Large: true}
	tag := func() bool { t.Fatal("unexpected tag lookup"); return false }
	if v := c.Loads(idle, idle, idle, idle, tag); v != (PageLoads{"loaded", "loaded", "deferred", "loaded"}) {
		t.Fatal(v)
	}
	c.Pending = true
	if v := c.Loads(idle, idle, cmdexec.LoadStatus{Busy: true}, idle, tag); v != (PageLoads{"unloaded", "unloaded", "loading", "unloaded"}) {
		t.Fatal(v)
	}
	c.History, c.Pending = false, false
	if v := c.Loads(idle, idle, cmdexec.LoadStatus{Err: "failed"}, idle, func() bool { return true }); v.History != "loaded" || v.File != "error" {
		t.Fatal(v)
	}
	calls := 0
	for _, kind := range []pagekind.Kind{pagekind.File, pagekind.Blame, pagekind.Search} {
		if k := PageCollections(kind, "query", "selected", func() { calls++ }); k != (Collections{"query", "selected"}) {
			t.Fatal(k)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestViewRowsUsesOnlyTheDisplayedProjection(t *testing.T) {
	hidden := func() string { t.Fatal("read hidden table"); return "" }
	key := func() string { return "rows" }
	if ViewRows(true, true, key, hidden) != "rows" || ViewRows(false, true, hidden, key) != "rows" || ViewRows(false, false, hidden, hidden) != "" {
		t.Fatal("wrong visible list")
	}
}
