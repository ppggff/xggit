package catalog

import (
	"testing"
	"xggit/internal/connectionform"
	"xggit/internal/repocatalog"
)

func TestSourceFormDoesNotAdoptAPageOrUnrelatedServer(t *testing.T) {
	v := map[string]string{"repository": "entry", "path": "page", "kind": "code", "host": "unrelated", "python": "wrong", "user": "other", "adapter": "local", "projectionToken": "not for this target", "connection": "live", "execution": "live", "git": "draft"}
	c := repocatalog.New()
	c.Entries["entry"] = repocatalog.Entry{ID: "entry", Name: "project", Group: "g", Favorite: true, DefaultSourceID: "source", Sources: map[string]repocatalog.Source{"source": {ID: "source", Kind: repocatalog.LocalGit, Local: &repocatalog.LocalLocation{Path: "/repo"}}}}
	SourceDefaults(v, c)
	if v["repository"] != "source" || v["target"] != "source" || v["name"] != "project" || v["group"] != "g" || v["favorite"] != "true" {
		t.Fatal(v)
	}
	for _, k := range []string{"kind", "path", "host", "user", "port", "git", "python", "adapter", "connection", "execution", "projectionToken"} {
		if x, ok := v[k]; !ok || x != "" {
			t.Fatal(k, x)
		}
	}
	EntryDefaults(v, "selected")
	if v["repository"] != "selected" || v["kind"] != "local-git" {
		t.Fatal(v)
	}
	EditDefaults(v, Draft{Name: "kept", Group: "work"})
	if v["name"] != "kept" || v["group"] != "work" || v["direction"] != "" || !MetadataField("name") || MetadataField("kind") || EditChoice("direction") == "" || EditChoice("name") != "" || !EditField("name", v) {
		t.Fatal(v)
	}
	v["direction"] = "up"
	if EditField("name", v) || !EditField("repository", v) {
		t.Fatal("renamed during move")
	}
	lookup := func(kind, key string) connectionform.Draft { return connectionform.Draft{Name: key, Backend: localGit} }
	ProfileDefaults(v, "execution/p", "execution", false, lookup)
	if v["target"] != "p" || v["kind"] != localGit || v["adapter"] != "local" {
		t.Fatal(v)
	}
	ProfileDefaults(v, "connection/other", "execution", true, lookup)
	if v["target"] != "new" || v["kind"] != "execution" {
		t.Fatal(v)
	}
}
