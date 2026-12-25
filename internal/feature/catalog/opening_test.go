package catalog

import (
	"errors"
	"testing"

	"xggit/internal/repocatalog"
)

func TestARouteLastsWhileTheSourceIsReachedTheSameWay(t *testing.T) {
	ref := repocatalog.Reference{EntryID: "gamma", SourceID: "c-main"}
	for name, c := range map[string]struct {
		change func(*fakeHost)
		holds  bool
	}{
		"nothing":  {func(*fakeHost) {}, true},
		"a name":   {func(h *fakeHost) { h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" }) }, true},
		"a window": {func(h *fakeHost) { h.run(t, "catalog.open", `{}`) }, true},
		"server": {func(h *fakeHost) {
			h.change(t, func(c *repocatalog.Catalog) { p := c.Connections["server"]; p.Host = "x"; c.Connections["server"] = p })
		}, false},
		"catalog": {func(h *fakeHost) { h.engine.Use(nil, nil) }, false},
		"closing": {func(h *fakeHost) { h.Closes = true }, false},
	} {
		h := newHost(t)
		v, err := h.engine.RouteTo(ref)
		if err != nil || v.Reference() != ref {
			t.Fatal(err)
		}
		if c.change(h); v.Holds(h) != c.holds {
			t.Error(name)
		}
	}
	h := newHost(t)
	if (Route{}).Holds(h) || (Route{store: h.engine.store, ref: repocatalog.Reference{EntryID: "gone"}}).Holds(h) {
		t.Error("goes nowhere")
	}
	for _, id := range []string{"old", "gone"} {
		if _, err := h.engine.RouteTo(repocatalog.Reference{EntryID: id, SourceID: "o-main"}); err == nil {
			t.Error("reached", id)
		}
	}
}

func TestOpeningASource(t *testing.T) {
	h := newHost(t)
	for repository, want := range map[string]string{"old": "请先恢复已归档条目", "gone": "仓库条目不存在"} {
		if _, err := PrepareOpening(h, repository, ""); err == nil || err.Error() != want {
			t.Error(repository, err)
		}
	}
	if _, err := PrepareOpening(h, "alpha", "stale"); err == nil {
		t.Error("opened from another window")
	}
	v, err := PrepareOpening(h, "alpha", h.token())
	if err != nil || v.Reference() != (repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}) || v.Location() != "/alpha" || v.Expected() != "" {
		t.Fatal(v, err)
	}
	w, err := v.Observed(ActivateCommand, Found{Identity: "/alpha/.git", Path: "/real/alpha", Location: "/real/alpha"})
	if err != nil || kinds(w.Effects) != "catalog.source.observed " || !w.Wrote {
		t.Fatal(kinds(w.Effects), err)
	}
	before, stage := told(w.Effects[0].Before)
	after, reached := told(w.Effects[0].After)
	if before.SourceID != "a-main" || stage.Phase != "registered" || stage.Operation != ActivateCommand || after.EntryID != "alpha" || reached.Phase != "observed" || reached.Repository != "/alpha/.git" {
		t.Error(before, stage, after, reached)
	}
	if v.Holds(h) {
		t.Error("goes on before it knows the source again")
	}
	if w.Install(h); !v.Holds(h) {
		t.Error("lost the source that it has read")
	}
	s := h.entry("alpha").Sources[v.Reference().SourceID]
	if s.CanonicalIdentity != "/alpha/.git" || !s.TargetObserved || s.Local.Path != "/real/alpha" {
		t.Error(s)
	}
	for _, location := range []string{"/alpha", "/real/alpha", "/alpha/.git"} {
		if ref, ok := h.engine.Snapshot().Resolve(location); !ok || ref != v.Reference() {
			t.Error("does not know", location)
		}
	}
	again, _ := PrepareOpening(h, "alpha", "")
	if w, err := again.Observed(ActivateCommand, Found{Identity: "/alpha/.git", Path: s.Local.Path, Location: s.Local.Path}); err != nil || w.Wrote || len(w.Effects) != 0 || again.Expected() != "/alpha/.git" {
		t.Error("nothing is new", w, err)
	}
	again.Reopen("/alpha-linked")
	if w, err := again.Observed(ActivateCommand, Found{Identity: "/alpha/.git", Path: "/alpha-linked", Location: "/alpha-linked"}); err != nil || !w.Wrote || again.Location() != "/alpha-linked" {
		t.Error(w, err)
	}
	if ref, ok := h.engine.Snapshot().Resolve("/alpha-linked"); !ok || ref != v.Reference() || h.entry("alpha").Sources["a-main"].Local.Path != "/real/alpha" {
		t.Error("does not know the other worktree", ref, h.entry("alpha"))
	}
}

func TestOpeningASourceOnAServer(t *testing.T) {
	h := newHost(t)
	v, err := PrepareOpening(h, "gamma", "")
	if err != nil {
		t.Fatal(err)
	}
	was := h.engine.Snapshot().Entries["gamma"].Sources["c-main"].SSH
	if _, err := v.Observed(ActivateCommand, Found{Identity: v.Location() + "/.git", Path: "/gamma/found", Location: v.Location() + "/found"}); err != nil {
		t.Fatal(err)
	}
	if s := h.entry("gamma").Sources["c-main"].SSH; s.Path != "/gamma/found" || s.ConnectionID != "server" || was.Path != "/gamma" {
		t.Error(s, was)
	}
}

func TestOpeningTellsThatTheCatalogCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	store, err := repocatalog.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	h := &fakeHost{}
	h.engine.Use(store, nil)
	h.change(t, func(c *repocatalog.Catalog) { revision := c.Revision; *c = example(); c.Revision = revision })
	v, err := PrepareOpening(h, "alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	broken(t, dir)
	var write *WriteError
	if _, err := v.Observed(ActivateCommand, found("/alpha")); !errors.As(err, &write) {
		t.Error(err)
	}
}
