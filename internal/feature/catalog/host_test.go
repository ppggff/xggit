package catalog

import (
	"fmt"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionview"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

type fakeHost struct {
	featuretest.Host
	engine                    Engine
	opening, covered, inFront bool
	closedOthers              int
	inputs                    []string // that the user was typing into
	scene                     string   // of the component on screen
	live                      connectionview.Reading
}

func (h *fakeHost) Catalog() *Engine               { return &h.engine }
func (h *fakeHost) Opening() bool                  { return h.opening }
func (h *fakeHost) Covered() bool                  { return h.covered }
func (h *fakeHost) Front() bool                    { return h.inFront }
func (h *fakeHost) ShowFront()                     { h.inFront = true }
func (h *fakeHost) CloseOthers(*cmdexec.Execution) { h.closedOthers++ }
func (h *fakeHost) Reading() (string, connectionview.Reading, bool) {
	return h.scene, h.live, h.scene != ""
}
func (h *fakeHost) Rename(renames []Rename) {
	for i, input := range h.inputs {
		for _, r := range renames {
			input = r.Apply(input)
		}
		h.inputs[i] = input
	}
}

func (h *fakeHost) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func (h *fakeHost) run(t *testing.T, id, arguments string) *cmdexec.Execution {
	t.Helper()
	was := h.engine.State.Summary()
	e := h.commands().Run(t, id, arguments)
	is := h.engine.State.Summary()
	if (was.Key != is.Key) != (was.Session != is.Session) {
		t.Errorf("%s: only a change counts as one: %+v became %+v", id, was, is)
	}
	// The commands about a draft tell of the draft, the others of the window.
	if id == "catalog.draft" || id == "catalog.profile.draft" {
		return e
	}
	if told := panel(e); told != is {
		t.Errorf("%s: aimed at %+v, came to %+v", id, told, is)
	}
	for _, effect := range featuretest.Effects(e) {
		fact := feature.PanelFact.In(effect.After)
		if fact == nil {
			continue
		}
		told := *fact
		if told.FocusRequested = false; told != is {
			t.Errorf("%s: told %+v, came to %+v", id, told, is)
		}
	}
	return e
}

func (h *fakeHost) token() string { return h.engine.Token(h.Run()) }

// show puts a window on screen without a command.
func (h *fakeHost) show(w SavedWindow) { h.engine.Restore(h, SavedCatalog{Catalog: w}) }

// example has two sources in one group, one on a server, and an archived one.
//
//	alpha   a-main (default), a-other   group g, favorite
//	beta    b-main                      group g
//	gamma   c-main, on a server         no group
//	old     o-main                      archived
func example() repocatalog.Catalog {
	c := repocatalog.New()
	c.Executions[repocatalog.LocalDefaultExecution] = repocatalog.ExecutionProfile{ID: repocatalog.LocalDefaultExecution, Name: "Default", Backend: repocatalog.LocalGit, Adapter: "local", Git: "/app/git"}
	c.Executions["local"] = repocatalog.ExecutionProfile{ID: "local", Name: "Local", Backend: repocatalog.LocalGit, Adapter: "local"}
	c.Executions["remote"] = repocatalog.ExecutionProfile{ID: "remote", Name: "Remote", Backend: repocatalog.SSHGit, Adapter: "ssh-helper", Git: "/far/git", Python: "/far/python"}
	c.Connections["server"] = repocatalog.ConnectionProfile{ID: "server", Name: "Server", Host: "host", User: "user", Port: 22}
	local := func(id, path string) repocatalog.Source {
		return repocatalog.Source{ID: id, Kind: repocatalog.LocalGit, Local: &repocatalog.LocalLocation{Path: path}, ExecutionID: repocatalog.LocalDefaultExecution}
	}
	add := func(e repocatalog.Entry, sources ...repocatalog.Source) {
		e.Sources, e.DefaultSourceID = map[string]repocatalog.Source{}, sources[0].ID
		for _, s := range sources {
			e.Sources[s.ID] = s
			c.Aliases[sourceaccess.Location(c, s)] = repocatalog.Reference{EntryID: e.ID, SourceID: s.ID}
		}
		c.Entries[e.ID] = e
	}
	add(repocatalog.Entry{ID: "alpha", Name: "Alpha", Group: "g", Favorite: true, Order: 2, LastOpened: 1}, local("a-main", "/alpha"), local("a-other", "/alpha-2"))
	add(repocatalog.Entry{ID: "beta", Name: "beta", Group: "g", Order: 1, LastOpened: 3}, local("b-main", "/beta"))
	add(repocatalog.Entry{ID: "gamma", Name: "文件", LastOpened: 2}, repocatalog.Source{ID: "c-main", Kind: repocatalog.SSHGit, SSH: &repocatalog.SSHLocation{ConnectionID: "server", Path: "/gamma"}, ExecutionID: "remote"})
	add(repocatalog.Entry{ID: "old", Name: "Old", Archived: true}, local("o-main", "/old"))
	return c
}

func newHost(t *testing.T) *fakeHost {
	t.Helper()
	store, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	h := &fakeHost{}
	h.engine.Use(store, nil)
	h.change(t, func(c *repocatalog.Catalog) {
		revision := c.Revision
		*c = example()
		c.Revision = revision
	})
	return h
}

func (h *fakeHost) change(t *testing.T, edit func(*repocatalog.Catalog)) {
	t.Helper()
	store := h.engine.Store()
	if err := store.Update(store.Revision(), nil, func(c *repocatalog.Catalog) error { edit(c); return nil }); err != nil {
		t.Fatal(err)
	}
}

// read marks a local source as one whose repository has been read.
func (h *fakeHost) read(t *testing.T, entry, source string) {
	t.Helper()
	h.change(t, func(c *repocatalog.Catalog) {
		s := c.Entries[entry].Sources[source]
		s.CanonicalIdentity, s.TargetObserved, s.WorktreeLocations = s.Local.Path+"/.git", true, []string{s.Local.Path}
		c.Entries[entry].Sources[source] = s
		c.Aliases[s.CanonicalIdentity] = repocatalog.Reference{EntryID: entry, SourceID: source}
	})
}

func (h *fakeHost) work(fromWindow bool) (stopped *int) {
	stopped = new(int)
	h.engine.job = cmdexec.Slot{Busy: true, Seq: h.engine.job.Seq + 1, Cancel: func() { *stopped++ }}
	h.engine.Verifying(fromWindow)
	return stopped
}

func drafts(d Draft, keys ...string) map[string]*Draft {
	out := map[string]*Draft{}
	for _, key := range keys {
		out[key] = &d
	}
	return out
}

func panel(e *cmdexec.Execution) feature.PanelSummary {
	if p := feature.PanelFact.In(e.Kernel.Snapshot().Target); p != nil {
		return *p
	}
	return feature.PanelSummary{}
}

func names(entries []repocatalog.Entry) string {
	out := ""
	for _, e := range entries {
		out += e.ID + " "
	}
	return out
}

func text(v any) string { return fmt.Sprintf("%+v", v) }

type fakeSessions struct {
	Sessions
	owner *fakeHost
}

func (h *fakeHost) Sessions() Sessions                  { return fakeSessions{owner: h} }
func (s fakeSessions) CloseOthers(e *cmdexec.Execution) { s.owner.CloseOthers(e) }
