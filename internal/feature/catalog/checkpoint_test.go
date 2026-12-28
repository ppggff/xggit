package catalog

import (
	"testing"
	"xggit/internal/repocatalog"
)

func TestReadingIdentityPrefersSavedSourceOnlyWhenOffline(t *testing.T) {
	snapshot := repocatalog.Catalog{Aliases: map[string]repocatalog.Reference{
		"id": {EntryID: "online", SourceID: "r"}, "src": {EntryID: "offline", SourceID: "s"}, "path": {EntryID: "legacy", SourceID: "p"},
	}}
	for _, v := range []struct {
		offline                     bool
		id, path, source, want, ref string
	}{
		{false, "id", "path", "src", "online", "r"}, {true, "id", "path", "src", "offline", "s"},
		{true, "id", "path", "", "online", "r"}, {true, "id", "path", "missing", "legacy", "p"},
		{false, "missing", "gone", "src", "keep", "src"},
	} {
		if entry, source := ReadingIdentity(snapshot, v.id, v.path, v.offline, "keep", v.source); entry != v.want || source != v.ref {
			t.Fatal(v, entry, source)
		}
	}
}
