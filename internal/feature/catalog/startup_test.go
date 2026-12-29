package catalog

import (
	"errors"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func TestStartupIdentityAndLocationAreSeparate(t *testing.T) {
	h := newHost(t)
	h.read(t, "alpha", "a-main")
	store := h.engine.Store()
	lookup := func(k string) (repocatalog.Reference, bool) { return store.ResolveFirst(k) }
	target := StartupTarget(store, "/alpha", lookup)
	if target.Expected == "" || !target.Current(store) || target.Ready(nil) != nil || !target.Accept(true, "/alpha", "/alpha", &gitread.Repo{Path: "/alias", Common: target.Expected}) {
		t.Fatal(target)
	}
	if target.Current(nil) || target.Accept(true, "/alpha", "/other", &gitread.Repo{}) || target.Accept(true, "/alpha", "/alpha", &gitread.Repo{Path: "/other"}) || target.Accept(false, "/alpha", "/alpha", nil) {
		t.Fatal("wrong target")
	}
	if missing := StartupTarget(store, "/missing", lookup); !missing.Current(nil) || missing.Expected != "" {
		t.Fatal(missing)
	}
	if x := (StartupSource{ref: target.ref}); x.Ready(nil) == nil {
		t.Fatal("missing source key")
	}
	first := func(path string) (readingSample, bool) {
		return readingSample{path: path, body: "first"}, path == "/open"
	}
	closed := func(repocatalog.Reference) (readingSample, bool) {
		return readingSample{path: "/alpha", body: "closed"}, true
	}
	detach := func(v readingSample) (readingSample, error) { v.body += " copy"; return v, nil }
	if v, err := StartupReading(target, "/open", first, nil, detach); err != nil || v.body != "first copy" {
		t.Fatal(v, err)
	}
	if v, err := StartupReading(target, "/alpha", first, closed, detach); err != nil || v.body != "closed copy" {
		t.Fatal(v, err)
	}
	if v, err := StartupReading(target, "/other", first, closed, nil); err != nil || v != nil {
		t.Fatal(v, err)
	}
	fail := errors.New("bad saved record")
	if _, err := StartupReading(target, "/open", first, nil, func(readingSample) (readingSample, error) { return readingSample{}, fail }); err != fail {
		t.Fatal(err)
	}
}
