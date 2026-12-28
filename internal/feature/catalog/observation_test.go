package catalog

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func TestObservedSourceKeepsIdentityAndFallsBackToLocation(t *testing.T) {
	r := &gitread.Repo{Path: "/srv/work", Common: "/srv/common/.git", Branch: "main", Head: "abc"}
	v := DescribeSource(r, "", true, true, "offline", 9)
	if v.Location != r.Location() || v.ID != r.Identity() || v.Name != "work" || !v.Active || v.Available || v.LoadedRefs != 9 || v.Error != "offline" || v.Head != "abc" || v.Branch != "main" {
		t.Fatal(v)
	}
	c := repocatalog.New()
	c.Entries["repo"] = repocatalog.Entry{ID: "repo", DefaultSourceID: "preferred", Sources: map[string]repocatalog.Source{"preferred": {Kind: "local"}, "other": {Kind: "ssh"}}}
	for _, tc := range []struct {
		c                                  *repocatalog.Catalog
		key, location, entry, source, kind string
	}{
		{nil, "repo", "other", "", "", ""}, {&c, "repo", "other", "repo", "preferred", "local"}, {&c, "missing", "other", "repo", "other", "ssh"}, {&c, "missing", "unknown", "", "", ""},
	} {
		if e, s, k := CatalogIdentity(tc.c, tc.key, tc.location); e != tc.entry || s != tc.source || k != tc.kind {
			t.Fatal(e, s, k)
		}
	}
}
