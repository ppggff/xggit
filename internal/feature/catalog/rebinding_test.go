package catalog

import (
	"errors"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func configured(t *testing.T, h *fakeHost, repository string, fields Fields) *Rebinding {
	t.Helper()
	v, err := PrepareConfigured(h, repository, fields, "")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (h *fakeHost) bind(t *testing.T, v *Rebinding, r Found) Written {
	t.Helper()
	if _, err := v.Save(); !errors.Is(err, errUnread) {
		t.Error("saved what nobody has read", err)
	}
	if err := v.Reach(gitread.Executor{Executable: "/app/git"}); err != nil {
		t.Fatal(err)
	}
	ref, err := v.Observed(r)
	if err != nil || ref != v.Reference() || v.Valid(h) != nil {
		t.Fatal(ref, err, v.Valid(h))
	}
	w, err := v.Save()
	if err != nil {
		t.Fatal(err)
	}
	w.Install(h)
	if !v.Saved() || v.Valid(h) != nil {
		t.Error("ended with the save", v.Valid(h))
	}
	return w
}

func TestDescribingAnotherSource(t *testing.T) {
	h := newHost(t)
	typed := newDraft(example(), "beta")
	typed.Path, typed.Name = "/moved", "typed"
	h.show(SavedWindow{Window: Window{Open: true, Selected: "b-main"}, Drafts: drafts(typed, "b-main")})
	v := configured(t, h, "beta", Fields{Path: ptr("/moved"), Name: ptr("typed")})
	if v.Command() != ConfigureSourceCommand || v.Base() != (repocatalog.Reference{EntryID: "beta", SourceID: "b-main"}) || v.Archived() || !v.FromWindow() || v.Before().Revision != h.engine.Snapshot().Revision {
		t.Error(v)
	}
	if fact, stage := told(v.Target()); fact.EntryID != "beta" || stage.Phase != "prepared" || stage.Operation != ConfigureSourceCommand {
		t.Error(fact, stage)
	}
	w := h.bind(t, v, found("/moved"))
	e, ref := h.entry("beta"), v.Reference()
	if kinds(w.Effects) != "catalog.source.bound " || !w.Wrote || ref.EntryID != "beta" || ref.SourceID == "b-main" || e.DefaultSourceID != ref.SourceID || len(e.Sources) != 2 || e.Name != "typed" || e.Group != "g" || e.Sources[ref.SourceID].Local.Path != "/moved" || e.Sources[ref.SourceID].CanonicalIdentity != "/moved/.git" {
		t.Error(kinds(w.Effects), e, ref)
	}
	before, stage := told(w.Effects[0].Before)
	after, reached := told(w.Effects[0].After)
	if before.SourceID != "b-main" || stage.Phase != "registered" || after.SourceID != ref.SourceID || reached.Phase != "saved" {
		t.Error(before, stage, after, reached)
	}
	if h.engine.State.Shown().Selected != "b-main" {
		t.Error("the window went ahead of the pages")
	}
	if v.Settled(h).Install(h); h.engine.State.Shown().Selected != ref.SourceID || len(h.engine.State.drafts) != 0 {
		t.Error(h.engine.State.Shown(), h.engine.State.drafts)
	}
}

func TestASourceOfItsOwnReplacesAProfile(t *testing.T) {
	server := newDraft(example(), "gamma")
	for name, c := range map[string]struct {
		fields                Fields
		connection, execution string
	}{
		"nothing":             {Fields{Path: ptr("/x")}, "server", "remote"},
		"git":                 {Fields{Git: ptr("/g")}, "server", ""},
		"python":              {Fields{Python: ptr("/p")}, "server", ""},
		"adapter":             {Fields{Adapter: ptr("ssh-native")}, "server", ""},
		"git and profile":     {Fields{Git: ptr("/g"), Execution: ptr("remote")}, "server", "remote"},
		"host":                {Fields{Host: ptr("h")}, "", "remote"},
		"user":                {Fields{User: ptr("u")}, "", "remote"},
		"port":                {Fields{Port: ptr("7")}, "", "remote"},
		"host and profile":    {Fields{Host: ptr("h"), Connection: ptr("server")}, "server", "remote"},
		"another kind":        {Fields{Kind: ptr("local-git")}, "", ""},
		"the same kind":       {Fields{Kind: ptr("ssh-git")}, "server", "remote"},
		"no execution at all": {Fields{Execution: ptr("")}, "server", ""},
	} {
		v := configured(t, newHost(t), "gamma", c.fields)
		if d := v.candidate; d.Connection != c.connection || d.Execution != c.execution || d.Name != server.Name || d.User == "" {
			t.Error(name, d)
		}
	}
	if d := configured(t, newHost(t), "gamma", Fields{Kind: ptr("local-git"), Favorite: ptr(true)}).candidate; d.Kind != "local-git" || d.Adapter != "local" || !d.Favorite {
		t.Error(d)
	}
}

func TestSelectingAnotherSource(t *testing.T) {
	h := newHost(t)
	h.read(t, "alpha", "a-other")
	h.show(SavedWindow{Window: Window{Open: true, Selected: "alpha"}})
	v, err := PrepareSelected(h, "alpha", "a-other", h.token())
	if err != nil {
		t.Fatal(err)
	}
	if v.Command() != SelectSourceCommand || v.Reference() != (repocatalog.Reference{EntryID: "alpha", SourceID: "a-other"}) || v.Base().SourceID != "a-main" {
		t.Error(v)
	}
	h.bind(t, v, found("/alpha-2"))
	if e := h.entry("alpha"); e.DefaultSourceID != "a-other" || len(e.Sources) != 2 || e.Name != "Alpha" || !e.Favorite {
		t.Error(e)
	}
	if v.Settled(h).Install(h); h.engine.State.Shown().Selected != "a-other" {
		t.Error(h.engine.State.Shown())
	}
	// The one that it opens is a choice too, and can be read in another worktree.
	again, err := PrepareSelected(h, "alpha", "a-other", "")
	if err != nil {
		t.Fatal(err)
	}
	again.Reopen("/alpha-2-linked")
	r := found("/alpha-2-linked")
	r.Identity = "/alpha-2/.git"
	if h.bind(t, again, r); again.Location() != "/alpha-2-linked" || again.Reference().SourceID != "a-other" || again.Expected() != "/alpha-2/.git" {
		t.Error(again.Location(), again.Reference(), again.Expected())
	}
	if _, err := PrepareSelected(h, "alpha", "b-main", ""); err == nil || err.Error() != "来源不属于此仓库" {
		t.Error(err)
	}
	for _, repository := range []string{"gone", ""} {
		if _, err := PrepareSelected(h, repository, "a-other", ""); err == nil {
			t.Error("no such entry", repository)
		}
	}
	if _, err := PrepareConfigured(h, "gone", Fields{}, ""); err == nil {
		t.Error("no such entry")
	}
	if _, err := PrepareSelected(h, "alpha", "a-main", "stale"); err == nil {
		t.Error("selected from another window")
	}
}

func TestASourceBelongsToOneEntry(t *testing.T) {
	h := newHost(t)
	v := configured(t, h, "beta", Fields{Path: ptr("/alpha")})
	if err := v.Reach(gitread.Executor{}); err == nil || err.Error() != "目标已由其他仓库条目管理" {
		t.Error(err)
	}
	v = configured(t, h, "beta", Fields{Path: ptr("")})
	if v.Reach(gitread.Executor{}) == nil {
		t.Error("reads nowhere")
	}
	v = configured(t, h, "alpha", Fields{Path: ptr("/alpha-2")})
	if err := v.Reach(gitread.Executor{}); err != nil || v.Reference().SourceID != "a-other" {
		t.Error("does not know its own source", v.Reference(), err)
	}
}

func TestAnotherRepositoryIsNotBound(t *testing.T) {
	h := newHost(t)
	h.read(t, "beta", "b-main")
	v := configured(t, h, "beta", Fields{Name: ptr("n")})
	if err := v.Reach(gitread.Executor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Observed(found("/other")); !errors.Is(err, ErrMoved) {
		t.Error(err)
	}
	v = configured(t, h, "beta", Fields{Name: ptr("a\nb")})
	if err := v.Reach(gitread.Executor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Observed(found("/beta")); err == nil {
		t.Error("saved a bad name")
	}
}

func TestRebindingEndsWithWhatItWasPreparedFor(t *testing.T) {
	prepare := func() (*fakeHost, *Rebinding) {
		h := newHost(t)
		h.show(SavedWindow{Window: Window{Open: true, Selected: "b-main"}})
		return h, configured(t, h, "beta", Fields{Path: ptr("/moved")})
	}
	for want, change := range map[string]func(*fakeHost){
		"来源目录或存储已变化":    func(h *fakeHost) { h.engine.Use(nil, nil) },
		"来源目录已变化，请重新查询": func(h *fakeHost) { h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" }) },
		"原来源管理会话或草稿已变化": func(h *fakeHost) { h.run(t, "catalog.draft", `{"name":"typed"}`) },
	} {
		h, v := prepare()
		if change(h); v.Valid(h) == nil || v.Valid(h).Error() != want {
			t.Error(want, v.Valid(h))
		}
	}
	// Once it is saved, only what the entry opens matters.
	saved := func() (*fakeHost, *Rebinding) {
		h, v := prepare()
		h.bind(t, v, found("/moved"))
		return h, v
	}
	h, v := saved()
	h.run(t, "catalog.draft", `{"name":"typed"}`)
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" })
	if v.Valid(h) != nil {
		t.Error("the order and the window do not matter", v.Valid(h))
	}
	for name, edit := range map[string]func(*repocatalog.Entry){
		"another choice": func(e *repocatalog.Entry) { e.DefaultSourceID = "b-main" },
		"archived":       func(e *repocatalog.Entry) { e.Archived = true },
		"program": func(e *repocatalog.Entry) {
			s := e.Sources[e.DefaultSourceID]
			s.ExecutionID = "local"
			e.Sources[e.DefaultSourceID] = s
		},
	} {
		h, v := saved()
		h.change(t, func(c *repocatalog.Catalog) {
			e := c.Entries["beta"]
			edit(&e)
			c.Entries["beta"] = e
		})
		if v.Valid(h) == nil {
			t.Error("still valid", name)
		}
	}
	h, v = prepare()
	if guard := v.Guard(3); !guard.Matches(v.Guard(3)) || guard.Matches(v.Guard(4)) || guard.Matches(configured(t, h, "alpha", Fields{}).Guard(3)) {
		t.Error("does not tell its work apart")
	}
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" })
	if v.Guard(3).Matches(configured(t, h, "beta", Fields{}).Guard(3)) {
		t.Error("another version of the catalog")
	}
}

func TestChoiceIsOfOneSourceAndItsProfiles(t *testing.T) {
	c := example()
	ref := repocatalog.Reference{EntryID: "gamma", SourceID: "c-main"}
	was := choice(c, ref)
	if was == "" || choice(c, repocatalog.Reference{EntryID: "alpha", SourceID: "a-other"}) != "" || choice(c, repocatalog.Reference{EntryID: "gone", SourceID: "c-main"}) != "" || choice(c, repocatalog.Reference{EntryID: "gamma", SourceID: "gone"}) != "" {
		t.Error("choices of other sources")
	}
	for name, edit := range map[string]func(){
		"program": func() { p := c.Executions["remote"]; p.Git = "/x"; c.Executions["remote"] = p },
		"server":  func() { p := c.Connections["server"]; p.Host = "x"; c.Connections["server"] = p },
	} {
		if edit(); choice(c, ref) == was {
			t.Error("does not depend on", name)
		}
		was = choice(c, ref)
	}
	delete(c.Connections, "server")
	if choice(c, ref) != "" {
		t.Error("without its server")
	}
	c = example()
	delete(c.Executions, "remote")
	if choice(c, ref) != "" {
		t.Error("without its program")
	}
}
