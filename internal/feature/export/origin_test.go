package export

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestPageOriginUsesOnlyTheRequestedListedCommit(t *testing.T) {
	p := SourcePage{Kind: pagekind.History, Selected: 1}
	lookup := func(id string) (gitread.Commit, bool) { return gitread.Commit{OID: id}, id == "one" }
	if v := OriginFor(p, "one", lookup); v.Reading || !v.Single || !v.Listed || len(v.Commits) != 1 || v.Commits[0].OID != "one" {
		t.Fatal(v)
	}
	p.Selected, p.Loading = 2, true
	if v := OriginFor(p, "missing", lookup); !v.Reading || v.Single || v.Commits != nil {
		t.Fatal(v)
	}
	if v := OriginFor(SourcePage{Kind: pagekind.History, FileBusy: true}, "", nil); !v.Reading || v.Commits != nil {
		t.Fatal(v)
	}
	if v := OriginFor(SourcePage{Kind: pagekind.Compare, DetailBusy: true}, "one", nil); v.Single || v.Listed || !v.Reading || v.Commits != nil {
		t.Fatal(v)
	}
}
