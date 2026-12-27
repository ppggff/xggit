package catalog

import (
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/connectionview"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/repocatalog"
	"xggit/internal/stdwidgets"
)

func TestOpeningStartsADraftAndClosingKeepsIt(t *testing.T) {
	h := newHost(t)
	e := h.run(t, "catalog.open", `{}`)
	w := h.engine.State.Shown()
	if !w.Open || w.Selected != NewEntry || len(h.engine.State.drafts) != 1 || !h.inFront || h.closedOthers != 1 {
		t.Fatal(w, h.engine.State.drafts, h.inFront, h.closedOthers)
	}
	featuretest.ExpectKinds(t, e, "panel.opened")
	if !feature.PanelFact.In(featuretest.Effects(e)[0].After).FocusRequested {
		t.Error("nothing asks for the front")
	}
	session := h.engine.State.Session()
	e = h.run(t, "catalog.open", `{"visible":true}`)
	featuretest.ExpectKinds(t, e)
	if h.closedOthers != 2 || h.engine.State.Session() != session {
		t.Error("an open window that is opened again covers no others")
	}
	h.inFront = false
	e = h.run(t, "catalog.open", `{}`)
	featuretest.ExpectKinds(t, e, "catalog.panel.changed")
	if !h.inFront || h.engine.State.Session() != session {
		t.Error("the window did not come to the front as it was")
	}
	h.run(t, "catalog.draft", `{"repository":"new","name":"typed"}`)
	e = h.run(t, "catalog.open", `{"visible":false}`)
	featuretest.ExpectKinds(t, e, "panel.closed")
	if h.engine.State.Shown().Open || h.engine.State.drafts[NewEntry].Name != "typed" || h.closedOthers != 3 {
		t.Error("closing lost the draft", h.engine.State.drafts, h.closedOthers)
	}
}

func TestOpeningStartsTheDraftOfTheProfileOnScreen(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Section: Executions, ProfileSelected: "connection/server"}})
	h.run(t, "catalog.open", `{}`)
	if _, ok := h.engine.State.profiles["execution/new"]; !ok || len(h.engine.State.profiles) != 1 {
		t.Error(h.engine.State.profiles)
	}
	h.run(t, "catalog.section", `{"mode":"connections"}`)
	if d := h.engine.State.profiles["connection/server"]; d.Host != "host" || h.engine.State.Shown().ProfileSelected != "connection/server" {
		t.Error("the chosen profile is not shown", h.engine.State.profiles)
	}
}

func TestCommandsOfTheWindowTellWhyTheyCannotRun(t *testing.T) {
	h := newHost(t)
	all := map[string]string{"catalog.open": `{}`, "catalog.filter": `{"query":"x"}`, "catalog.select": `{"repository":"new"}`, "catalog.section": `{"mode":"connections"}`, "catalog.profile.select": `{"kind":"connection","target":"new"}`}
	refused := func(reason string, ids ...string) {
		t.Helper()
		for id, arguments := range all {
			want := ""
			for _, refuses := range ids {
				if id == refuses {
					want = reason
				}
			}
			if got := windowUnavailable(h, id); got != want {
				t.Errorf("%s: %q, want %q", id, got, want)
			}
			if want != "" {
				h.commands().Refuses(t, id, arguments, want)
			} else if _, err := h.commands().Prepare(id, arguments); err != nil {
				t.Error(id, err)
			}
		}
	}
	refused("")
	h.covered = true
	refused("请先关闭当前面板", "catalog.open")
	h.engine.State.window.Open = true
	refused("")
	h.opening = true
	refused(opening, "catalog.select", "catalog.section", "catalog.profile.select")
	h.work(false)
	refused(verifies, "catalog.select", "catalog.section", "catalog.profile.select")
	h.engine.MarkBroken("damaged")
	refused(missing, "catalog.filter", "catalog.select", "catalog.section", "catalog.profile.select")
	h.engine.Recovered()
	h.engine.Use(nil, nil)
	refused(missing, "catalog.filter", "catalog.select", "catalog.section", "catalog.profile.select")
	h.commands().Refuses(t, "catalog.draft", `{"name":"x"}`, "仓库配置当前不可编辑")
	h.commands().Refuses(t, "catalog.profile.draft", `{"kind":"connection","name":"x"}`, "仓库配置当前不可编辑")
}

func TestUnavailableNamesWhatMustEndFirst(t *testing.T) {
	h := newHost(t)
	if got := Unavailable(h); got != "" {
		t.Error(got)
	}
	h.opening = true
	if got := Unavailable(h); got != opening {
		t.Error(got)
	}
	h.Closes = true
	if got := Unavailable(h); got != "应用正在关闭" {
		t.Error(got)
	}
}

func TestATokenIsForOneState(t *testing.T) {
	h := newHost(t)
	h.run(t, "catalog.open", `{}`)
	for name, change := range map[string]func(){
		"the window":   func() { h.run(t, "catalog.filter", `{"query":"x"}`) },
		"a draft":      func() { h.run(t, "catalog.draft", `{"name":"x"}`) },
		"a profile":    func() { h.run(t, "catalog.profile.draft", `{"kind":"connection","name":"x"}`) },
		"the catalog":  func() { h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" }) },
		"another time": func() { h.show(h.engine.Saved(h).Catalog) },
	} {
		token := h.token()
		arguments := `{"projectionToken":"` + token + `"`
		if _, err := h.commands().Prepare("catalog.filter", arguments+`}`); err != nil {
			t.Error("before", name, err)
		}
		change()
		for id, more := range map[string]string{"catalog.open": ``, "catalog.filter": ``, "catalog.select": `,"repository":"new"`, "catalog.section": `,"mode":"connections"`, "catalog.profile.select": `,"kind":"connection","target":"new"`} {
			h.commands().Refuses(t, id, arguments+more+`}`, "仓库管理状态已变化")
		}
		h.commands().Refuses(t, "catalog.open", arguments+`,"visible":false}`, "仓库管理状态已变化")
	}
	if h.engine.Token("run") == h.engine.Token("another run") {
		t.Error("a token outlives the application")
	}
}

func TestFilterChangesOnlyWhatItNames(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Query: "raw", Mode: "all", Selected: "a-main"}})
	e := h.run(t, "catalog.filter", `{"mode":"favorites"}`)
	featuretest.ExpectKinds(t, e, "catalog.panel.changed")
	if w := h.engine.State.Shown(); w.Query != "raw" || w.Mode != "favorites" || w.Selected != "a-main" {
		t.Error(w)
	}
	h.run(t, "catalog.filter", `{"query":""}`)
	if w := h.engine.State.Shown(); w.Query != "" || w.Mode != "favorites" {
		t.Error("an empty search is a search", w)
	}
	e = h.run(t, "catalog.filter", `{}`)
	featuretest.ExpectKinds(t, e)
	h.commands().Refuses(t, "catalog.filter", `{"mode":"other"}`, "未知仓库范围")
	h.commands().Refuses(t, "catalog.filter", `{"sort":"other"}`, "未知仓库排序")
}

func TestOrderIsSavedInTheCatalog(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true}})
	before := h.engine.Snapshot()
	e := h.run(t, "catalog.filter", `{"sort":"name","query":"x"}`)
	featuretest.ExpectKinds(t, e, "catalog.sorted", "catalog.panel.changed")
	after := h.engine.Snapshot()
	if after.Sort != "name" || after.Revision != before.Revision+1 || h.engine.State.Shown().Query != "x" {
		t.Fatal(after.Sort, after.Revision, h.engine.State.Shown())
	}
	sorted := featuretest.Effects(e)[0]
	if was, now := feature.CatalogFact.In(sorted.Before), feature.CatalogFact.In(sorted.After); was.Sort != "" || now.Sort != "name" || now.Key != cmdkernel.Key(after) {
		t.Error(was, now)
	}
	if planned := feature.CatalogFact.In(e.Kernel.Snapshot().Target); planned == nil || planned.Key != cmdkernel.Key(after) {
		t.Error("announced another catalog", planned)
	}
	e = h.run(t, "catalog.filter", `{"sort":"name"}`)
	featuretest.ExpectKinds(t, e)
	if h.engine.Snapshot().Revision != after.Revision {
		t.Error("saved the same order")
	}
	if feature.CatalogFact.In(e.Kernel.Snapshot().Target).Key != cmdkernel.Key(after) {
		t.Error("the target is not the catalog as it is")
	}
	h.work(false)
	h.commands().Refuses(t, "catalog.filter", `{"sort":"custom"}`, "请等待仓库验证结束")
	if _, err := h.commands().Prepare("catalog.filter", `{"query":"y"}`); err != nil {
		t.Error("a search need not wait", err)
	}
}

func TestOrderThatCannotBeSavedChangesNothing(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true}})
	intent, err := h.commands().Prepare("catalog.filter", `{"sort":"name","query":"x"}`)
	if err != nil {
		t.Fatal(err)
	}
	e := h.commands().Start(t, "catalog.filter", intent)
	h.engine.Store().Close()
	if err := intent.Apply(h, e); err == nil || h.engine.State.Shown().Query != "" || len(featuretest.Effects(e)) != 0 {
		t.Error(err, h.engine.State.Shown())
	}
}

func TestAChangeIsForTheStateItWasPreparedFor(t *testing.T) {
	for name, change := range map[string]func(*fakeHost){
		"window":  func(h *fakeHost) { h.run(t, "catalog.section", `{"mode":"executions"}`) },
		"work":    func(h *fakeHost) { h.engine.job.Seq++ },
		"closing": func(h *fakeHost) { h.Closes = true },
	} {
		h := newHost(t)
		h.show(SavedWindow{Window: Window{Open: true}})
		intent, err := h.commands().Prepare("catalog.filter", `{"query":"`+name+`"}`)
		if err != nil {
			t.Fatal(err)
		}
		change(h)
		if err := intent.Apply(h, h.commands().Start(t, "catalog.filter", intent)); err == nil || !strings.Contains(err.Error(), "仓库管理状态已变化") || h.engine.State.Shown().Query != "" {
			t.Error(name, err)
		}
	}
}

func TestSelectingShowsTheSourceOfAnEntry(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Section: Connections, Selected: NewEntry, Query: "raw filter", ProfileSelected: "connection/server"}})
	session := h.engine.State.Session()
	h.run(t, "catalog.select", `{"repository":"alpha","mode":"repositories"}`)
	w := h.engine.State.Shown()
	if w.Query != "raw filter" || w.ProfileSelected != "connection/server" {
		t.Error("choosing a repository replaced a filter or profile", w)
	}
	if w.Selected != "a-main" || w.Section != Repositories || h.engine.State.drafts["a-main"].Path != "/alpha" || h.engine.State.Session() == session {
		t.Fatal(w, h.engine.State.drafts)
	}
	h.run(t, "catalog.select", `{"repository":"new"}`)
	if w = h.engine.State.Shown(); w.Selected != NewEntry || w.Section != Repositories {
		t.Error(w)
	}
	h.commands().Refuses(t, "catalog.select", `{"repository":"gone"}`, "不存在")
	h.commands().Refuses(t, "catalog.select", `{"repository":"alpha","mode":"connections"}`, "选择仓库时管理区域无效")
	h.commands().Refuses(t, "catalog.section", `{"mode":"other"}`, "未知管理区域")
}

func TestADraftUnderAnOlderNameIsTakenOver(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Selected: NewEntry}, Drafts: drafts(Draft{Name: "typed"}, "/alpha", "beta")})
	h.inputs = []string{"catalog//alpha/name", "catalog//alpha/deep/name", "catalog/beta/path"}
	h.run(t, "catalog.select", `{"repository":"/alpha"}`)
	d, old := h.engine.State.drafts["a-main"], h.engine.State.drafts["/alpha"]
	if d.Name != "typed" || old != (Draft{}) || text(h.inputs) != "[catalog/a-main/name catalog//alpha/deep/name catalog/beta/path]" {
		t.Error(h.engine.State.drafts, h.inputs)
	}
	h.run(t, "catalog.draft", `{"repository":"beta","group":"g"}`)
	if d = h.engine.State.drafts["b-main"]; d.Name != "typed" || d.Group != "g" || h.inputs[2] != "catalog/b-main/path" {
		t.Error(h.engine.State.drafts, h.inputs)
	}
}

func TestSelectingAProfile(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Section: Connections}})
	h.run(t, "catalog.profile.select", `{"kind":"connection","target":"server"}`)
	if h.engine.State.Shown().ProfileSelected != "connection/server" || h.engine.State.profiles["connection/server"].Host != "host" {
		t.Error(h.engine.State.Shown(), h.engine.State.profiles)
	}
	h.run(t, "catalog.profile.select", `{"kind":"execution","target":"new"}`)
	h.commands().Refuses(t, "catalog.profile.select", `{"kind":"connection","target":"remote"}`, "连接配置不存在")
	h.commands().Refuses(t, "catalog.profile.select", `{"kind":"execution","target":"server"}`, "执行配置不存在")
	h.commands().Refuses(t, "catalog.profile.select", `{"kind":"other","target":"new"}`, "未知配置类型")
}

func TestClosingEndsOnlyTheWorkOfTheWindow(t *testing.T) {
	for _, fromWindow := range []bool{true, false} {
		h := newHost(t)
		h.show(SavedWindow{Window: Window{Open: true}})
		stopped := h.work(fromWindow)
		e := h.run(t, "catalog.open", `{"visible":false}`)
		if fromWindow {
			featuretest.ExpectKinds(t, e, "panel.closed", "task.cancel.requested")
			stop := featuretest.Effects(e)[1]
			if was, now := feature.TaskFact.In(stop.Before), feature.TaskFact.In(stop.After); was.Requested || !now.Requested || now.Name != "catalog" || now.Generation != 1 {
				t.Error(was, now)
			}
		} else {
			featuretest.ExpectKinds(t, e, "panel.closed")
		}
		if (*stopped == 1) != fromWindow || h.engine.job.Busy == fromWindow {
			t.Error(fromWindow, *stopped, h.engine.job.Busy)
		}
	}
}

func TestClosingForAnotherCommand(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Query: "kept"}})
	stopped := h.work(true)
	if _, err := Close(h, "old"); err == nil {
		t.Error("closed another state")
	}
	v, err := Close(h, h.token())
	if err != nil || !v.Stops() || v.Result().Visible || !v.Valid(h) {
		t.Fatal(v, err)
	}
	h.engine.State.problem = "told"
	v.Install(h)
	if w := h.engine.State.Shown(); w.Open || w.Query != "kept" || v.Valid(h) || h.engine.State.Problem(nil) != "" {
		t.Error(w)
	}
	// The slot has been given to other work in the meantime.
	h.engine.job.Seq++
	if v.Settle(h); *stopped != 0 {
		t.Error("stopped other work")
	}
	h.engine.job.Seq--
	if v.Settle(h); *stopped != 1 {
		t.Error("the work goes on")
	}
}

func TestSavedWindowComesBackWithoutCommands(t *testing.T) {
	h := newHost(t)
	stopped := h.work(true)
	h.inputs = []string{"catalog/alpha/name"}
	reading := connectionview.Reading{Position: stdwidgets.ListPosition{Row: 3, Offset: 2}, X: 1, Y: 5}
	v := SavedCatalog{PathInput: "/typed", Catalog: SavedWindow{
		Window: Window{Open: true, Selected: "alpha", Query: "raw"}, Position: reading.Position, ScrollX: 1, ScrollY: 5,
		Drafts:        map[string]*Draft{"alpha": {Name: "typed", Port: "2e"}, "beta": {Name: "hidden"}, "gone": nil},
		ProfileDrafts: map[string]*connectionform.Draft{"connection/new": {Host: "raw"}},
	}}
	version := h.engine.State.reading.Version
	h.engine.Restore(h, v)
	s := h.engine.State
	if *stopped != 1 || s.Path() != "/typed" || s.Shown().Selected != "a-main" || s.drafts["a-main"].Name != "typed" || s.drafts["a-main"].Baseline != newDraft(example(), "alpha").Baseline || s.drafts["beta"].Name != "hidden" || len(s.drafts) != 2 || s.profiles["connection/new"].Host != "raw" || h.inputs[0] != "catalog/a-main/name" {
		t.Error(text(s), h.inputs)
	}
	reading.Version = version + 1
	if h.engine.Reading(h) != reading {
		t.Error(h.engine.Reading(h))
	}
	v.Catalog.Drafts["alpha"].Name = "changed by the caller"
	saved := s.Save()
	if saved.PathInput != "/typed" || saved.Catalog.Drafts["a-main"].Name != "typed" || saved.Catalog.ScrollY != 5 || saved.Catalog.Position.Row != 3 || saved.Catalog.ProfileDrafts["connection/new"].Host != "raw" {
		t.Error(text(saved))
	}
	saved.Catalog.Drafts["a-main"].Name = "changed by the caller"
	if h.engine.State.drafts["a-main"].Name != "typed" {
		t.Error("the state was handed out")
	}
	other := h.work(false)
	h.engine.Restore(h, saved)
	if *other != 0 {
		t.Error("ended work that is not of the window")
	}
}

func TestReadingOfTheComponentIsUsedWhileItShowsThisState(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true}, ScrollY: 5})
	version := h.engine.State.reading.Version
	h.engine.Drawn("scene")
	h.scene, h.live = "scene", connectionview.Reading{Y: 9, Version: version}
	if h.engine.Reading(h).Y != 9 || h.engine.Saved(h).Catalog.ScrollY != 9 || h.engine.State.reading.Y != 5 {
		t.Error(h.engine.Reading(h))
	}
	h.live.Version++
	if h.engine.Reading(h).Y != 5 {
		t.Error("read from another state")
	}
	h.scene, h.live.Version = "other", version
	if h.engine.Reading(h).Y != 5 {
		t.Error("read from another drawing")
	}
	err := h.engine.KeepReading(version, connectionview.Reading{X: 1, Y: 2, Version: version})
	if s := h.engine.State; err != nil || s.reading != (connectionview.Reading{X: 1, Y: 2, Version: version}) {
		t.Error(h.engine.State.reading, err)
	}
	if err := h.engine.KeepReading(version, connectionview.Reading{Version: version}); err != nil {
		t.Error("the beginning is refused", err)
	}
	nan := float32(math.NaN())
	for name, r := range map[string]connectionview.Reading{
		"another version": {Version: version + 1}, "left": {X: -1, Version: version}, "above": {Y: -1, Version: version}, "no number": {X: nan, Version: version}, "nor here": {Y: nan, Version: version},
		"row": {Position: stdwidgets.ListPosition{Row: -1}, Version: version}, "offset": {Position: stdwidgets.ListPosition{Offset: -1}, Version: version}, "endless": {Position: stdwidgets.ListPosition{Offset: math.Inf(1)}, Version: version},
	} {
		if h.engine.KeepReading(version, r) == nil {
			t.Error("accepted", name)
		}
	}
}

func TestTheWindowTellsOfItsLastCommandOnly(t *testing.T) {
	var s State
	ended := func(request string) string { return "ended " + request }
	refused := &cmdkernel.Error{Message: "refused"}
	for _, c := range []struct {
		result cmdexec.Result
		want   string
	}{
		{cmdexec.Result{Status: "failed", RequestID: "a", Error: refused}, "refused"},
		{cmdexec.Result{Status: "accepted", RequestID: "b"}, "ended b"},
		{cmdexec.Result{Status: "canceled", RequestID: "c", Error: refused}, ""},
		{cmdexec.Result{Status: "completed", RequestID: "d"}, ""},
	} {
		if s = s.WithResult(c.result); s.Problem(ended) != c.want {
			t.Error(c.result.Status, s.Problem(ended))
		}
	}
}

func TestInputsStartAgainWhenTheyAreAboutSomethingElse(t *testing.T) {
	base := content{window: Window{Open: true, Section: Connections, Selected: "a", ProfileSelected: "p"}}
	s := State{content: base}
	for name, c := range map[string]struct {
		change func(*content)
		again  bool
	}{
		"open": {func(v *content) { v.window.Open = false }, true}, "section": {func(v *content) { v.window.Section = "" }, true}, "selected": {func(v *content) { v.window.Selected = "b" }, true}, "profile": {func(v *content) { v.window.ProfileSelected = "q" }, true},
		"query": {func(v *content) { v.window.Query = "q" }, false}, "mode": {func(v *content) { v.window.Mode = "all" }, false}, "draft": {func(v *content) { *v = v.withDraft("a", Draft{}) }, false},
	} {
		next := base
		c.change(&next)
		if after := s.showing(next); (after.Lifetime("run") != s.Lifetime("run")) != c.again || (after.Session() != s.Session()) != c.again {
			t.Error(name)
		}
	}
}

func TestCatalogFailureIsToldOnce(t *testing.T) {
	var c Engine
	if c.Available() || c.Broken() != "" || c.Home() != nil || len(c.Snapshot().Entries) != 0 {
		t.Error("a catalog that is not there")
	}
	old, notice := c.Failed(filepath.ErrBadPattern)
	if old != "" || !strings.HasSuffix(notice, filepath.ErrBadPattern.Error()) || c.Broken() != filepath.ErrBadPattern.Error() {
		t.Error(old, notice, c.Broken())
	}
	if old, _ = c.Failed(filepath.ErrBadPattern); old != notice {
		t.Error("the notice cannot be replaced", old)
	}
	if c.Recovered() != notice || c.Broken() != "" || c.Recovered() != "" {
		t.Error("the notice stays")
	}
	files := map[string][]byte{"a": []byte("old")}
	c.Use(nil, files)
	files["a"][0] = 'x'
	if string(c.Legacy()["a"]) != "old" {
		t.Error("backup retained caller's bytes")
	}
	external := c.Legacy()
	external["a"][1] = 'y'
	delete(external, "a")
	if string(c.Legacy()["a"]) != "old" {
		t.Error("caller changed backup bytes")
	}
	c.Use(nil, map[string][]byte{"a": nil})
	if len(c.Legacy()) != 1 {
		t.Error("no backup")
	}
	if c.Migrated(); c.Legacy() != nil {
		t.Error("backed up again")
	}
}

func TestTheProgramOfTheApplicationIsKeptInTheCatalog(t *testing.T) {
	h := newHost(t)
	before, after, err := h.engine.SyncGit("/app/git")
	if err != nil || before.Revision != after.Revision {
		t.Error("saved the same program", err)
	}
	before, after, err = h.engine.SyncGit("/new/git")
	if err != nil || after.Revision != before.Revision+1 || after.Executions[repocatalog.LocalDefaultExecution].Git != "/new/git" || before.Executions[repocatalog.LocalDefaultExecution].Git != "/app/git" {
		t.Error(before.Revision, after.Revision, err)
	}
	h.engine.Store().Close()
	if before, after, err = h.engine.SyncGit("/other/git"); err == nil || !reflect.DeepEqual(before, after) {
		t.Error("told of a change that failed")
	}
}

func TestEntriesInTheOrderOfTheCatalog(t *testing.T) {
	c := example()
	for _, x := range []struct{ query, mode, order, want string }{
		{"", "normal", "", "beta gamma alpha "}, {"", "", "recent", "beta gamma alpha "}, {"", "favorites", "name", "alpha "}, {"", "archived", "name", "old "}, {"", "all", "name", "alpha beta old gamma "},
		{"", "normal", "custom", "gamma beta alpha "}, {"文件", "normal", "custom", "gamma "}, {"HOST", "normal", "name", "gamma "}, {"G\n/ALPHA", "normal", "name", "alpha "}, {"alpha-2", "all", "name", ""},
	} {
		c.Sort = x.order
		before := c.Clone()
		rows := Entries(c, x.query, x.mode)
		if got := names(rows); got != x.want {
			t.Errorf("%+v: %s", x, got)
		}
		if len(rows) > 0 {
			rows[0].Name = "changed"
		}
		if !reflect.DeepEqual(c, before) {
			t.Fatal("read-only sort/filter mutated input")
		}
	}
	for id, e := range c.Entries {
		e.Name, e.LastOpened, e.Group, e.Order = "same", 0, "", 0
		c.Entries[id] = e
	}
	if got := names(Entries(c, "", "all")); got != "alpha beta gamma old " {
		t.Error("no fixed order", got)
	}
}

func TestARenameIsOfTheFieldsOfADraft(t *testing.T) {
	r := renameDraft("a", "b")
	for key, want := range map[string]string{
		"catalog/a/name": "catalog/b/name", "catalog/a/": "catalog/a/", "catalog/a/b/name": "catalog/a/b/name", "catalog/c/name": "catalog/c/name", "name": "name", "": "",
	} {
		if got := r.Apply(key); got != want {
			t.Errorf("%q became %q", key, got)
		}
	}
}
