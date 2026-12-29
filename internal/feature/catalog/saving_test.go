package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func ptr[T any](v T) *T { return &v }

func found(path string) Found {
	return Found{Identity: path + "/.git", Path: path, Location: path, Name: "found"}
}

func (h *fakeHost) entry(id string) repocatalog.Entry { return h.engine.Snapshot().Entries[id] }

// save goes the way of a command: read if necessary, save and install.
func (h *fakeHost) save(t *testing.T, v *Saving, r Found) Written {
	t.Helper()
	if v.Verifies() {
		if _, err := v.Save(h); !errors.Is(err, errUnread) {
			t.Error("saved what nobody has read", err)
		}
		if err := v.Reach(gitread.Executor{Executable: "/app/git"}); err != nil {
			t.Fatal(err)
		}
		if err := v.Observed(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.Valid(h); err != nil {
		t.Fatal(err)
	}
	w, err := v.Save(h)
	if err != nil {
		t.Fatal(err)
	}
	w.Install(h)
	if !v.Saved() || v.Valid(h) != nil {
		t.Error("ended with the save")
	}
	return w
}

func kinds(effects []cmdkernel.Effect) string {
	out := ""
	for _, e := range effects {
		out += e.Kind + " "
	}
	return out
}

// told is what a receipt tells about the entry, and the stage it was in.
func told(t cmdkernel.Target) (feature.CatalogSummary, feature.LifecycleSummary) {
	return *feature.CatalogFact.In(t), *feature.LifecycleFact.In(t)
}

func TestAddingARepository(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Selected: NewEntry}, Drafts: drafts(Draft{Kind: "local-git", Path: "/new"}, NewEntry)})
	v, err := PrepareAdding(h, Fields{Kind: ptr("local-git"), Path: ptr("/new")}, h.token())
	if err != nil {
		t.Fatal(err)
	}
	if v.Command() != AddCommand || !v.Verifies() || !v.FromWindow() || v.Reference() != (repocatalog.Reference{}) || v.Expected() != "" {
		t.Error(v)
	}
	if _, stage := told(v.Target()); stage.Phase != "prepared" || stage.Operation != AddCommand {
		t.Error(stage)
	}
	w := h.save(t, v, found("/new"))
	entry := h.entry(v.Reference().EntryID)
	if kinds(w.Effects) != "catalog.entry.registered catalog.panel.changed " || !w.Wrote || entry.Name != "found" || entry.Sources[v.Reference().SourceID].Local.Path != "/new" || entry.Sources[v.Reference().SourceID].ExecutionID != repocatalog.LocalDefaultExecution || !entry.Sources[v.Reference().SourceID].TargetObserved {
		t.Error(kinds(w.Effects), entry)
	}
	before, stage := told(w.Effects[0].Before)
	after, reached := told(w.Effects[0].After)
	if before.EntryID != "" || stage.Phase != "registered" || stage.Location != "/new" || after.EntryID != v.Reference().EntryID || after.EntryName != "found" || reached.Phase != "saved" || reached.Repository != "/new/.git" || before.Revision+1 != after.Revision {
		t.Error(before, stage, after, reached)
	}
	if h.engine.State.Shown().Selected != v.Reference().SourceID || len(h.engine.State.drafts) != 0 {
		t.Error("the window does not show what it has added", h.engine.State.Shown())
	}
}

func TestAddingNamesARepositoryOnce(t *testing.T) {
	for name, c := range map[string]struct {
		path  string
		typed *string
		want  string
	}{
		"new":              {"/new", nil, "found"},
		"named":            {"/new", ptr("typed"), "typed"},
		"no name":          {"/new", ptr(""), "found"},
		"known":            {"/beta", nil, "beta"},
		"known, named":     {"/beta", ptr("typed"), "typed"},
		"known, no name":   {"/beta", ptr(""), "found"},
		"archived":         {"/old", nil, "Old"},
		"known elsewhere":  {"/link", nil, "beta"},
		"another worktree": {"/link", ptr("typed"), "typed"},
	} {
		h := newHost(t)
		h.read(t, "beta", "b-main")
		v, err := PrepareAdding(h, Fields{Kind: ptr("local-git"), Path: &c.path, Name: c.typed, Favorite: ptr(true), Group: ptr("mine")}, "")
		if err != nil {
			t.Fatal(name, err)
		}
		r := found(c.path)
		if c.path == "/link" {
			r.Identity = "/beta/.git"
		}
		h.save(t, v, r)
		if e := h.entry(v.Reference().EntryID); e.Name != c.want || e.Archived || !e.Favorite || e.Group != "mine" {
			t.Error(name, e)
		}
	}
}

func TestAddingAgainKeepsTheProgram(t *testing.T) {
	prepare := func(fields Fields) (*fakeHost, *Saving) {
		h := newHost(t)
		h.read(t, "beta", "b-main")
		h.change(t, func(c *repocatalog.Catalog) {
			s := c.Entries["beta"].Sources["b-main"]
			s.ExecutionID = "local"
			c.Entries["beta"].Sources["b-main"] = s
		})
		fields.Kind = ptr("local-git")
		v, err := PrepareAdding(h, fields, "")
		if err != nil {
			t.Fatal(err)
		}
		return h, v
	}
	execution := func(h *fakeHost) string { return h.entry("beta").Sources["b-main"].ExecutionID }
	h, v := prepare(Fields{Path: ptr("/beta")})
	if h.save(t, v, found("/beta")); execution(h) != "local" || v.Executor() != (gitread.Executor{}) || v.Expected() != "/beta/.git" {
		t.Error("a known place", execution(h), v.Executor())
	}
	h, v = prepare(Fields{Path: ptr("/link")})
	r := found("/link")
	r.Identity = "/beta/.git"
	if h.save(t, v, r); execution(h) != "local" {
		t.Error("a known repository", execution(h))
	}
	for name, fields := range map[string]Fields{"git": {Git: ptr("/own/git")}, "execution": {Execution: ptr(repocatalog.LocalDefaultExecution)}, "python": {Python: ptr("p")}, "adapter": {Adapter: ptr("local")}} {
		for _, path := range []string{"/beta", "/link"} {
			fields.Path = &path
			h, v = prepare(fields)
			r := found(path)
			r.Identity = "/beta/.git"
			if h.save(t, v, r); execution(h) == "local" {
				t.Error("kept, though the user chose", name, path)
			}
		}
	}
}

func TestAddingRefusesAnotherSourceOfAnEntry(t *testing.T) {
	h := newHost(t)
	v, err := PrepareAdding(h, Fields{Kind: ptr("local-git"), Path: ptr("/alpha-2")}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Reach(gitread.Executor{}); err == nil || err.Error() != "来源已登记，请在访问来源中切换" {
		t.Error(err)
	}
	v, _ = PrepareAdding(h, Fields{Kind: ptr("local-git")}, "")
	if v.Reach(gitread.Executor{}) == nil {
		t.Error("reads nowhere")
	}
}

func TestChangingProperties(t *testing.T) {
	h := newHost(t)
	v, err := PrepareProperties(h, Properties{Repository: "alpha", Fields: Fields{Group: ptr("other"), Path: ptr("/elsewhere"), Execution: ptr("gone")}})
	if err != nil {
		t.Fatal(err)
	}
	if v.Verifies() || v.Command() != EditCommand || v.Location() != "/alpha" || v.Reference() != (repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}) || v.FromWindow() {
		t.Error(v)
	}
	if !errors.Is(v.Observed(found("/alpha")), errUnread) {
		t.Error("goes on with a repository that nobody asked for")
	}
	w := h.save(t, v, Found{})
	if e := h.entry("alpha"); kinds(w.Effects) != "catalog.entry.configured " || e.Group != "other" || e.Name != "Alpha" || !e.Favorite || e.Sources["a-main"].Local.Path != "/alpha" || e.Sources["a-main"].ExecutionID != repocatalog.LocalDefaultExecution {
		t.Error(kinds(w.Effects), e)
	}
	if after, _ := told(w.Effects[0].After); after.EntryGroup != "other" {
		t.Error(after)
	}
	v, _ = PrepareProperties(h, Properties{Repository: "alpha", Fields: Fields{Group: ptr("other")}})
	if w := h.save(t, v, Found{}); w.Wrote || len(w.Effects) != 0 {
		t.Error("nothing has changed", w)
	}
	v, _ = PrepareProperties(h, Properties{Repository: "alpha", Fields: Fields{Name: ptr("n"), Favorite: ptr(false)}})
	if h.save(t, v, Found{}); h.entry("alpha").Name != "n" || h.entry("alpha").Favorite {
		t.Error(h.entry("alpha"))
	}
	v, err = PrepareProperties(h, Properties{Repository: "alpha", Alias: ptr("short")})
	if err != nil {
		t.Fatal(err)
	}
	if h.save(t, v, Found{}); h.engine.Snapshot().CLINames()["alpha"] != "short" {
		t.Error(h.engine.Snapshot().CLINames())
	}
}

func TestChangingTheProgram(t *testing.T) {
	h := newHost(t)
	h.change(t, func(c *repocatalog.Catalog) {
		e := c.Entries["beta"]
		s := e.Sources["b-main"]
		s.ExecutionID = "local"
		e.Sources["b-main"] = s
	})
	d := newDraft(h.engine.Snapshot(), "beta")
	d.Git = "/own/git"
	h.show(SavedWindow{Window: Window{Open: true, Selected: "b-main"}, Drafts: drafts(d, "b-main")})
	v, err := PrepareProperties(h, Properties{Repository: "beta", Fields: Fields{Git: ptr("/own/git")}})
	if err != nil {
		t.Fatal(err)
	}
	w := h.save(t, v, found("/beta"))
	source := h.entry("beta").Sources["b-main"]
	if v.Executor().Executable != "/own/git" || h.engine.Snapshot().Executions[source.ExecutionID].Git != "/own/git" || h.entry("beta").Name != "beta" || kinds(w.Effects) != "catalog.entry.configured catalog.panel.changed " || len(h.engine.State.drafts) != 0 {
		t.Error(v.Executor(), source, kinds(w.Effects), h.engine.State.drafts)
	}
	v, err = PrepareProperties(h, Properties{Repository: "gamma", Fields: Fields{Python: ptr("/p")}})
	if err != nil || !v.Verifies() {
		t.Fatal(err)
	}
	if err := v.Reach(gitread.Executor{}); err != nil || v.Executor().SSH.Python != "/p" || v.Executor().SSH.Git != "/far/git" {
		t.Error(v.Executor(), err)
	}
}

func TestMovingAnEntry(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Selected: "alpha"}, Drafts: drafts(newDraft(example(), "alpha"), "a-main")})
	if _, err := PrepareProperties(h, Properties{Repository: "alpha", Direction: "up"}); err == nil {
		t.Error("moves in an order of names")
	}
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "custom" })
	v, err := PrepareProperties(h, Properties{Repository: "alpha", Direction: "up"})
	if err != nil {
		t.Fatal(err)
	}
	kept := h.engine.State
	h.run(t, "catalog.draft", `{"repository":"a-main","name":"typed since"}`)
	if v.Valid(h) == nil {
		t.Error("moves in a window that has changed")
	}
	h.engine.State = kept
	w := h.save(t, v, Found{})
	if kinds(w.Effects) != "catalog.order.applied " || h.entry("alpha").Order >= h.entry("beta").Order || len(h.engine.State.drafts) != 1 {
		t.Error(kinds(w.Effects), h.entry("alpha").Order, h.entry("beta").Order, "or used up a draft", h.engine.State.drafts)
	}
	h.run(t, "catalog.filter", `{"query":"beta"}`)
	if _, err := PrepareProperties(h, Properties{Repository: "beta", Direction: "up"}); err == nil {
		t.Error("moves past an entry that is not listed")
	}
}

func TestPropertiesThatDoNotGoTogether(t *testing.T) {
	h := newHost(t)
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "custom" })
	for want, cases := range map[string][]Properties{
		"请单独设置 CLI 别名":    {{Alias: ptr("a"), Direction: "up"}, {Alias: ptr("a"), Fields: Fields{Git: ptr("git")}}},
		"排序与属性编辑请分开提交":    {{Direction: "up", Fields: Fields{Name: ptr("n")}}, {Direction: "up", Fields: Fields{Group: ptr("n")}}, {Direction: "up", Fields: Fields{Favorite: ptr(true)}}, {Direction: "up", Fields: Fields{Git: ptr("git")}}, {Direction: "up", Fields: Fields{Python: ptr("p")}}},
		"未知仓库移动方向":        {{Direction: "left"}},
		"无效仓库名称":          {{Fields: Fields{Name: ptr("a\nb")}}},
		"仓库管理状态已变化，请重新查询": {{Token: "stale"}},
	} {
		for _, args := range cases {
			args.Repository = "alpha"
			if _, err := PrepareProperties(h, args); err == nil || err.Error() != want {
				t.Error(want, args, err)
			}
		}
	}
	if _, err := PrepareProperties(h, Properties{Repository: "gone"}); err == nil {
		t.Error("no such entry")
	}
	if _, err := PrepareProperties(h, Properties{Repository: "alpha", Alias: ptr("../x")}); err == nil {
		t.Error("no name for the command line")
	}
	if _, err := PrepareAdding(h, Fields{}, "stale"); err == nil {
		t.Error("added from another window")
	}
	h.opening = true
	if _, err := PrepareAdding(h, Fields{}, ""); err == nil || err.Error() != opening {
		t.Error(err)
	}
}

func TestSavingEndsWithWhatItWasPreparedFor(t *testing.T) {
	prepare := func() (*fakeHost, *Saving) {
		h := newHost(t)
		h.show(SavedWindow{Window: Window{Open: true, Selected: "a-main"}})
		v, err := PrepareProperties(h, Properties{Repository: "alpha", Fields: Fields{Name: ptr("n")}})
		if err != nil || v.Valid(h) != nil {
			t.Fatal(err)
		}
		return h, v
	}
	for want, change := range map[string]func(*fakeHost){
		"仓库目录或保存目标已变化":   func(h *fakeHost) { h.engine.Use(nil, nil) },
		"仓库目录已变化，请重新查询":  func(h *fakeHost) { h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" }) },
		"原仓库草稿已变化，请重新提交": func(h *fakeHost) { h.run(t, "catalog.draft", `{"name":"typed"}`) },
	} {
		h, v := prepare()
		if change(h); v.Valid(h) == nil || v.Valid(h).Error() != want {
			t.Error(want, v.Valid(h))
		}
	}
	h, v := prepare()
	if h.Closes = true; v.Valid(h) == nil {
		t.Error("saves while the application closes")
	}
	h, v = prepare()
	guard := v.Guard(3)
	if !guard.Matches(v.Guard(3)) || guard.Matches(v.Guard(4)) {
		t.Error("does not tell its work apart")
	}
	_, other := prepare()
	if other.submission.key = "another draft"; guard.Matches(other.Guard(3)) {
		t.Error("the draft does not matter")
	}
}

func TestSavingTellsThatTheCatalogCannotBeWritten(t *testing.T) {
	h := newHost(t)
	v, err := PrepareProperties(h, Properties{Repository: "alpha", Fields: Fields{Name: ptr("n")}})
	if err != nil {
		t.Fatal(err)
	}
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" })
	was := h.engine.State
	_, err = v.Save(h)
	var write *WriteError
	if !errors.As(err, &write) || errors.Unwrap(err) == nil || err.Error() != errors.Unwrap(err).Error() || v.Saved() || h.entry("alpha").Name != "Alpha" || h.engine.State.Session() != was.Session() {
		t.Error(err, v.Saved(), h.entry("alpha"))
	}
}

func TestAnotherRepositoryIsNotSaved(t *testing.T) {
	h := newHost(t)
	h.read(t, "beta", "b-main")
	observe := func(repository string, r Found) error {
		v, err := PrepareProperties(h, Properties{Repository: repository, Fields: Fields{Git: ptr("git")}})
		if err != nil {
			t.Fatal(err)
		}
		if err := v.Reach(gitread.Executor{}); err != nil {
			t.Fatal(err)
		}
		return v.Observed(r)
	}
	if err := observe("beta", found("/other")); !errors.Is(err, ErrMoved) {
		t.Error("another repository is there", err)
	}
	// Nobody has read alpha before, so only the result tells whose it is.
	if err := observe("alpha", Found{Identity: "/beta/.git", Path: "/alpha", Location: "/alpha"}); err == nil {
		t.Error("alpha became beta")
	}
	if err := observe("alpha", found("/alpha")); err != nil {
		t.Error(err)
	}
}

// broken makes the catalog of a test impossible to write.
func broken(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "catalog.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestWritePlanBindsObservedSourceAndActualActivation(t *testing.T) {
	h := newHost(t)
	change, err := PrepareAdding(h, Fields{Kind: ptr("local-git"), Path: ptr("/new")}, h.token())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := change.Plan(0, false, nil); err == nil {
		t.Fatal("window required")
	}
	def := gitread.Executor{Executable: "/app/git"}
	plan, err := change.Plan(0, true, func() gitread.Executor { return def })
	if err != nil || !plan.Verify || plan.Default.Executable != def.Executable || plan.State.Operation != AddCommand || plan.State.Phase != "prepared" {
		t.Fatal(plan, err)
	}
	if err := CheckWrite(change, h, []int{1, 2}, func(i int) bool { return i == 2 }); err == nil {
		t.Fatal("undo busy")
	}
	if err := CheckWrite(change, h, []int{1}, func(int) bool { return false }); err != nil {
		t.Fatal(err)
	}
	discovery := Discovery(&gitread.Repo{Path: "/new", Common: "/new/.git"})
	if err := change.Observed(discovery); err != nil {
		t.Fatal(err)
	}
	w, err := change.Save(h)
	if err != nil {
		t.Fatal(err)
	}
	w.Install(h)
	if err := CheckWrite[int](change, h, []int{1}, nil); err != nil {
		t.Fatal(err)
	}
	action, err := change.AfterWrite(h, true, 2, def)
	if err != nil || action.Open == nil || action.Open.Repository != change.Reference().SourceID || action.Reload {
		t.Fatal(action, err)
	}
	action, err = change.AfterWrite(h, false, 0, def)
	if err != nil || action.Reload || action.Open != nil {
		t.Fatal(action, err)
	}
	action, err = change.AfterWrite(h, false, 1, def)
	if err != nil || !action.Reload || !action.Reuses(def) || action.Reuses(gitread.Executor{Executable: "/other"}) {
		t.Fatal(action, err)
	}
	result := plan.Result.WithActivation(true, false, nil)
	if !result.Opened || result.ReadingReady || result.Activated {
		t.Fatal(result)
	}
	result = result.WithActivation(true, true, []cmdkernel.Receipt{{Effects: []cmdkernel.Effect{{Kind: "repository.installed"}, {Kind: "repository.activated"}}}})
	if !result.Activated || !result.ReadingReady {
		t.Fatal(result)
	}
}
