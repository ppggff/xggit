package catalog

import (
	"fmt"
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func plainText(key string) string { return key }

func newBuilder() *connectionform.Builder { return connectionform.NewBuilder(plainText, plainText) }

func (h *fakeHost) draw(in WindowInput) (Drawing, connectionview.Snapshot) {
	b, v := newBuilder(), connectionview.Values{PanelToken: "panel"}
	h.engine.Describe(&v, h.Run())
	return h.engine.Editor(b, &v, h.Run(), in).Frame(b, v, nil)
}

func button(s connectionview.Snapshot, kind connectionview.ActionKind) *connectionview.Button {
	for _, b := range s.Buttons() {
		if b.Kind == kind {
			return &b
		}
	}
	return nil
}

// offered names the buttons, with "-" for one that cannot be used.
func offered(s connectionview.Snapshot) string {
	out := ""
	for _, b := range s.Buttons() {
		if b.Disabled {
			out += "-"
		}
		out += b.Label + " "
	}
	return out
}

// primary names the buttons that stand out.
func primary(s connectionview.Snapshot) string {
	out := ""
	for _, b := range s.Buttons() {
		if b.Primary {
			out += b.Label + " "
		}
	}
	return out
}

func field(s connectionview.Snapshot, name string) connectionview.Field {
	return s.Fields()[slices.IndexFunc(s.Fields(), func(f connectionview.Field) bool { return f.Name == name })]
}

func fields(s connectionview.Snapshot) string {
	out := ""
	for _, f := range s.Fields() {
		out += f.Name + " "
	}
	return out
}

func rowIDs(rows []connectionview.Row) string {
	out := ""
	for _, r := range rows {
		out += r.ID + " "
	}
	return out
}

func TestWindowDescribesTheState(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Section: Executions, Query: "q", Mode: "all"}})
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" })
	describe := func() (v connectionview.Values) {
		h.engine.Describe(&v, h.Run())
		return v
	}
	v := describe()
	if !v.Open || v.Section != Executions || v.Query != "q" || v.Mode != "all" || v.Order != "name" || v.Busy || v.EditorDisabled || v.Error != "" {
		t.Error(v)
	}
	rows := v.RowsToken
	h.run(t, "catalog.section", `{"mode":"connections"}`)
	if w := describe(); w.RowsToken == rows || w.Scene == v.Scene {
		t.Error("another section shows the same list", w.RowsToken, w.Scene)
	}
	rows = describe().RowsToken
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "custom" })
	if describe().RowsToken == rows {
		t.Error("a new order shows the same list")
	}
	h.work(true)
	if v = describe(); !v.Busy || !v.EditorDisabled {
		t.Error("the form is open while its work runs")
	}
	h.engine.job.Busy = false
	h.engine.MarkBroken("damaged")
	if v = describe(); v.Error != "damaged" || !v.EditorDisabled {
		t.Error(v.Error, v.EditorDisabled)
	}
	scene := v.Scene
	h.engine.Use(nil, nil)
	if describe().Scene == scene {
		t.Error("another catalog is drawn in the same place")
	}
	if !(Window{Section: Connections}).ListsProfiles() || (Window{Section: Repositories}).ListsProfiles() || (Window{}).ListsProfiles() {
		t.Error("lists of profiles")
	}
}

func TestADrawingIsOfOneState(t *testing.T) {
	h := newHost(t)
	for name, change := range map[string]func(){
		"inputs":  func() { h.run(t, "catalog.section", `{"mode":"connections"}`) },
		"reading": func() { h.engine.State.reading.Version++ },
		"closed":  func() { h.engine.State.window.Open = false },
		"catalog": func() { h.engine.Use(nil, nil) },
	} {
		h.show(SavedWindow{Window: Window{Open: true}})
		s := h.engine.State
		current := func() bool { return h.engine.Current(s.session, h.engine.store, s.reading.Version) }
		store := h.engine.store
		if !current() {
			t.Error("not current before", name)
		}
		if change(); h.engine.Current(s.session, store, s.reading.Version) {
			t.Error("still current after", name)
		}
		h.engine.Use(store, nil)
	}
}

func TestEditorOfANewRepository(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Selected: NewEntry}})
	d, s := h.draw(WindowInput{})
	v := s.Values()
	if v.EditorTitle != "新增仓库" || v.Target != NewEntry || v.DraftToken != h.engine.DraftToken(h.Run(), "") || v.Outside || v.Dirty || offered(s) != "添加并打开 添加 " || fields(s) != "kind path name group favorite execution git " || rowIDs(d.rows) != "beta gamma alpha " {
		t.Error(v, offered(s), fields(s), d.rows)
	}
	if primary(s) != "添加 " || v.Selected != NewEntry {
		t.Error("adding is not the main thing to do", primary(s), v.Selected)
	}
	if path, favorite, git := field(s, "path"), field(s, "favorite"), field(s, "git"); !path.Browse || !favorite.Standalone || git.Placeholder != "留空使用应用默认，git 使用 PATH" {
		t.Error(path, favorite, git)
	}
	h.run(t, "catalog.draft", `{"kind":"ssh-git"}`)
	server := gitread.SSHConfig{Host: "seen", User: "me", Port: 9}
	d, s = h.draw(WindowInput{Servers: []gitread.SSHConfig{server}})
	if fields(s) != "kind path connection host user port name group favorite execution git adapter python " && fields(s) != "kind path connection host user port name group favorite execution git adapter " {
		t.Error(fields(s))
	}
	if menus := s.Menus(); len(d.servers) != 1 || len(menus) != 1 || menus[0].AfterField != "connection" || menus[0].AfterFields {
		t.Error("servers", d.servers, menus)
	}
	if git := field(s, "git"); git.Placeholder != "git 或远端绝对路径" {
		t.Error(git)
	}
	h.run(t, "catalog.draft", `{"connection":"server","execution":"remote"}`)
	if d, s = h.draw(WindowInput{Servers: []gitread.SSHConfig{server}}); fields(s) != "kind path connection name group favorite execution " || len(d.servers) != 0 {
		t.Error("fields that a profile stands for", fields(s), d.servers)
	}
}

func TestEditorOffersProfilesOfTheKindOfSource(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true}})
	execution := func() connectionview.Field {
		_, s := h.draw(WindowInput{})
		return s.Fields()[slices.IndexFunc(s.Fields(), func(f connectionview.Field) bool { return f.Name == "execution" })]
	}
	if f := execution(); f.Caption != "自定义程序" || len(f.Choices) != 3 || f.Choices[0].Value != "" || f.Choices[1].Value != repocatalog.LocalDefaultExecution || f.Choices[2].Label != "Local · " {
		t.Error(text(f))
	}
	h.run(t, "catalog.draft", `{"kind":"ssh-git","execution":"remote"}`)
	if f := execution(); f.Caption != "Remote" || f.Value != "remote" || len(f.Choices) != 2 || f.Choices[1].Label != "Remote · /far/git" {
		t.Error(text(f))
	}
}

func TestEditorOfAnEntry(t *testing.T) {
	h := newHost(t)
	alpha, beta := repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}, repocatalog.Reference{EntryID: "beta", SourceID: "b-main"}
	show := func(selected, query, mode string) {
		h.show(SavedWindow{Window: Window{Open: true, Selected: selected, Query: query, Mode: mode}})
	}
	show("alpha", "", "")
	d, s := h.draw(WindowInput{})
	v := s.Values()
	if v.EditorTitle != "编辑仓库 · Alpha" || v.EditorStatus != "" || v.Target != "a-main" || v.Selected != "alpha" || v.SavedSource != "/alpha" || v.Dirty || v.Outside || v.MoveHint != "" || v.DraftPath != "" || offered(s) != "打开 保存 归档条目 " || primary(s) != "保存 " {
		t.Error(v, offered(s))
	}
	row := d.rows[2]
	if row.Name != "Alpha" || row.Detail != "/alpha" || row.Group != "g" || !row.Favorite || row.Archived || row.Active {
		t.Error(row)
	}
	if menus := s.Menus(); len(menus) != 1 || menus[0].Kind != connectionview.SelectSource || len(menus[0].Choices) != 2 || menus[0].Choices[1] != (connectionview.Choice{Value: "a-other", Label: "/alpha-2"}) || !d.sources["a-main"] || !d.sources["a-other"] {
		t.Error(menus, d.sources)
	}
	archive := button(s, connectionview.ArchiveRepository)
	if archive.Description != "Alpha · /alpha" || archive.Confirm != "确认归档此仓库" || archive.Reason != "" {
		t.Error(archive)
	}

	// While its source is open it can be closed, and archiving closes it.
	d, s = h.draw(WindowInput{Opened: []repocatalog.Reference{alpha, beta, {EntryID: "alpha", SourceID: "a-other"}}})
	if s.Values().EditorStatus != "已打开" || offered(s) != "打开 保存 关闭仓库 归档条目 " || primary(s) != "保存 " || button(s, connectionview.ArchiveRepository).Confirm != "归档并关闭 2 个已打开的来源" || !d.rows[2].Active || !d.rows[0].Active || d.rows[1].Active {
		t.Error(s.Values().EditorStatus, offered(s), button(s, connectionview.ArchiveRepository), d.rows)
	}
	// Another source of it is open.
	if _, s = h.draw(WindowInput{Opened: []repocatalog.Reference{{EntryID: "alpha", SourceID: "a-other"}}}); s.Values().EditorStatus != "已打开" || button(s, connectionview.CloseRepository) != nil {
		t.Error("closes another source", offered(s))
	}

	h.run(t, "catalog.draft", `{"name":"typed"}`)
	if _, s = h.draw(WindowInput{}); !s.Values().Dirty || s.Values().DraftPath != "" || offered(s) != "打开已保存版本 保存 归档条目 " {
		t.Error("typed a name", s.Values().Dirty, offered(s))
	}
	h.run(t, "catalog.draft", `{"path":"/typed"}`)
	if _, s = h.draw(WindowInput{}); s.Values().DraftPath != "/typed" || s.Values().SavedSource != "/alpha" {
		t.Error("typed a path", s.Values())
	}
	h.run(t, "catalog.draft", `{"path":""}`)
	if _, s = h.draw(WindowInput{}); s.Values().DraftPath != "" {
		t.Error("told an empty path")
	}

	show("a-other", "", "")
	if d, s = h.draw(WindowInput{}); button(s, connectionview.UseSource) == nil || button(s, connectionview.UseSource).Value != "a-other" || button(s, connectionview.UseSource).Disabled || primary(s) != "保存 " || s.Values().SavedSource != "/alpha-2" {
		t.Error("another source", offered(s))
	}
	show("beta", "", "")
	if d, s = h.draw(WindowInput{}); len(s.Menus()) != 0 || len(d.sources) != 0 {
		t.Error("one source is no choice", s.Menus())
	}
	show("old", "", "archived")
	if _, s = h.draw(WindowInput{}); s.Values().EditorStatus != "已归档" || offered(s) != "恢复条目 保存 " || primary(s) != "恢复条目 " {
		t.Error("archived", s.Values().EditorStatus, offered(s))
	}
}

func TestEditorOfAnEntryThatTheListHides(t *testing.T) {
	h := newHost(t)
	for _, c := range []struct {
		selected, query, mode string
		outside, all          bool
	}{
		{"alpha", "", "", false, false}, {"alpha", "beta", "", true, false}, {"old", "", "", true, true}, {"alpha", "", "archived", true, true}, {"old", "x", "archived", true, false},
		{"beta", "", "favorites", true, true}, {"alpha", "x", "favorites", true, false}, {"alpha", "x", "all", true, false}, {"old", "x", "all", true, false},
	} {
		h.show(SavedWindow{Window: Window{Open: true, Selected: c.selected, Query: c.query, Mode: c.mode}})
		_, s := h.draw(WindowInput{Opened: []repocatalog.Reference{{EntryID: "alpha", SourceID: "a-main"}}})
		v := s.Values()
		if v.Outside != c.outside || v.Outside && v.RevealAll != c.all {
			t.Error(c, v.Outside, v.RevealAll)
		}
		for _, b := range s.Buttons() {
			if b.Kind != connectionview.SaveRepository && b.Disabled != c.outside {
				t.Error(c, b)
			}
			if b.Kind == connectionview.ArchiveRepository && (b.Reason == "请先显示此项") != c.outside {
				t.Error(c, b.Reason)
			}
		}
	}
}

func TestMovingWithinAGroup(t *testing.T) {
	h := newHost(t)
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "custom" })
	for _, c := range []struct{ selected, query, want, hint string }{
		{"beta", "", "-↑ ↓ ", "组内排序"}, {"alpha", "", "↑ -↓ ", "组内排序"}, {"gamma", "", "-↑ -↓ ", "组内没有其他可见条目"}, {"alpha", "alpha", "-↑ -↓ ", "组内没有其他可见条目"}, {"alpha", "beta", "", ""},
	} {
		h.show(SavedWindow{Window: Window{Open: true, Selected: c.selected, Query: c.query}})
		_, s := h.draw(WindowInput{})
		got := ""
		for _, b := range s.Buttons() {
			if b.Kind != connectionview.MoveRepository {
				continue
			}
			if b.Disabled {
				got += "-"
			}
			got += b.Label + " "
			if want := map[string]string{"up": "上移仓库", "down": "下移仓库"}[b.Value]; b.Accessible != want {
				t.Error(b)
			}
		}
		if primary(s) != "保存 " || got != c.want || s.Values().MoveHint != c.hint {
			t.Error(c, got, s.Values().MoveHint)
		}
	}
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" })
	h.show(SavedWindow{Window: Window{Open: true, Selected: "beta"}})
	if _, s := h.draw(WindowInput{}); button(s, connectionview.MoveRepository) != nil {
		t.Error("moves in an order of names")
	}
}

func TestWindowWithoutACatalog(t *testing.T) {
	h := &fakeHost{}
	h.show(SavedWindow{Window: Window{Open: true}})
	d, s := h.draw(WindowInput{})
	if len(d.rows) != 0 || !s.Values().EditorDisabled {
		t.Error(d.rows, s.Values())
	}
}

func TestWindowOrders(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Selected: "alpha", Query: "alpha"}})
	d, _ := h.draw(WindowInput{})
	tokens := connectionform.Tokens{Panel: "panel", Draft: "draft"}
	order := func(command string, arguments ...any) string {
		args := map[string]any{"projectionToken": "panel"}
		for i := 0; i < len(arguments); i += 2 {
			args[arguments[i].(string)] = arguments[i+1]
		}
		return fmt.Sprint(connectionform.Order{Command: command, Arguments: args})
	}
	continues := func(command string, arguments ...any) string {
		args := map[string]any{"projectionToken": "panel"}
		for i := 0; i < len(arguments); i += 2 {
			args[arguments[i].(string)] = arguments[i+1]
		}
		return fmt.Sprint(connectionform.Order{Command: command, Arguments: args, Continues: true})
	}
	about := func(command string, arguments ...any) string {
		return order(command, append(arguments, "repository", "a-main")...)
	}
	type step struct {
		action connectionui.Action
		want   string
	}
	check := func(d Drawing, tokens connectionform.Tokens, steps ...step) {
		t.Helper()
		for _, c := range steps {
			got, err := h.engine.Order(d, tokens, c.action)
			if (err != nil) != (c.want == "") || err == nil && fmt.Sprint(got) != c.want {
				t.Error(c.action, got, err)
			}
		}
	}
	act := func(kind connectionview.ActionKind, value ...string) connectionui.Action {
		a := connectionui.Action{Kind: kind}
		if len(value) > 0 {
			a.Value = value[0]
		}
		return a
	}
	archive := connectionui.Action{Kind: connectionview.ArchiveRepository, Source: "menu"}
	check(d, connectionform.Tokens{Panel: "panel", Draft: d.values.DraftToken},
		step{archive, about("catalog.remove")}, step{act(connectionview.ArchiveRepository), ""})
	check(d, tokens, step{archive, ""}, // the draft has changed
		step{connectionui.Action{Kind: connectionview.EditField, Name: "name", Value: "x"}, continues("catalog.draft", "repository", "a-main", "name", "x", "projectionToken", "draft")},
		step{connectionui.Action{Kind: connectionview.EditField, Name: "favorite", Value: "true"}, continues("catalog.draft", "repository", "a-main", "favorite", true, "projectionToken", "draft")},
		step{connectionui.Action{Kind: connectionview.EditField, Name: "favorite", Value: "x"}, ""}, step{connectionui.Action{Kind: connectionview.EditField, Name: "secret"}, ""}, step{act(connectionview.ChooseSavedSSH, "gone"), ""},
		step{act(connectionview.CloseCatalog), order("catalog.open", "visible", false)}, step{act(connectionview.RevealSelection), ""},
		step{act(connectionview.ChangeSection, Connections), order("catalog.section", "mode", Connections)},
		step{act(connectionview.FilterQuery, "q"), order("catalog.filter", "query", "q")}, step{act(connectionview.FilterMode, "all"), order("catalog.filter", "mode", "all")}, step{act(connectionview.FilterOrder, "name"), order("catalog.filter", "sort", "name")},
		step{act(connectionview.NewEntry), order("catalog.select", "repository", "new")}, step{act(connectionview.SelectRow, "alpha"), continues("catalog.select", "repository", "alpha")}, step{act(connectionview.SelectRow, "beta"), ""},
		step{act(connectionview.SelectSource, "a-other"), order("catalog.select", "repository", "a-other")}, step{act(connectionview.SelectSource, "b-main"), ""},
		step{act(connectionview.ActivateRow, "alpha"), order("catalog.activate", "repository", "alpha")}, step{act(connectionview.ActivateRow, "beta"), ""},
		step{act(connectionview.BrowseCatalogPath), about("repo.browse", "mode", "catalog")},
		step{act(connectionview.UseSource, "a-other"), order("repo.source.select", "repository", "alpha", "target", "a-other")}, step{act(connectionview.UseSource, "gone"), ""},
		step{act(connectionview.ActivateRepository), about("catalog.activate")}, step{act(connectionview.MoveRepository, "up"), about("catalog.edit", "direction", "up")}, step{act(connectionview.CloseRepository), about("catalog.close")}, step{act(connectionview.RestoreRepository), about("catalog.restore")},
		step{act(connectionview.OpenSSH), ""},
	)

	outside := d
	outside.values.Outside = true
	check(outside, connectionform.Tokens{Panel: "panel", Draft: d.values.DraftToken}, step{archive, ""}, step{act(connectionview.RevealSelection), order("catalog.filter", "query", "")})
	outside.values.RevealAll = true
	check(outside, tokens, step{act(connectionview.RevealSelection), order("catalog.filter", "query", "", "mode", "all")})
	untargeted := d
	untargeted.values.Target = ""
	check(untargeted, tokens, step{act(connectionview.BrowseCatalogPath), ""})
	untargeted.values.Target = "gone"
	check(untargeted, tokens, step{act(connectionview.UseSource, "a-other"), ""})

	servers := d
	servers.servers = map[string][]connectionform.Value{"seen": {{Name: "host", Value: "h"}, {Name: "port", Value: "9"}}}
	check(servers, tokens, step{act(connectionview.ChooseSavedSSH, "seen"), continues("catalog.draft", "repository", "a-main", "host", "h", "port", "9", "projectionToken", "draft")})

	profiles := Profiles([]connectionview.Row{{ID: "server"}}, map[string]bool{"c-main": true})
	profiles.values = connectionview.Values{ProfileKind: "connection", Target: "server", PanelToken: "panel"}
	profiles.fields = []connectionview.Field{{Name: "host"}}
	check(profiles, tokens,
		step{connectionui.Action{Kind: connectionview.EditField, Name: "host", Value: "x"}, continues("catalog.profile.draft", "kind", "connection", "target", "server", "host", "x", "projectionToken", "draft")},
		step{act(connectionview.SelectRow, "server"), continues("catalog.profile.select", "kind", "connection", "target", "server")}, step{act(connectionview.NewEntry), order("catalog.profile.select", "kind", "connection", "target", "new")},
		step{act(connectionview.FollowReference, "c-main"), order("catalog.select", "repository", "c-main", "mode", Repositories)}, step{act(connectionview.FollowReference, "a-main"), ""},
		step{act(connectionview.ActivateRow, "server"), ""}, step{act(connectionview.SaveRepository), ""}, step{act(connectionview.ActivateRepository), ""},
	)
}

func TestSavingChoosesTheCommandByWhatWasTyped(t *testing.T) {
	h := newHost(t)
	save, open := connectionui.Action{Kind: connectionview.SaveRepository}, connectionui.Action{Kind: connectionview.SaveAndOpenRepository}
	order := func(action connectionui.Action) connectionform.Order {
		t.Helper()
		d, _ := h.draw(WindowInput{})
		got, err := h.engine.Order(d, connectionform.Tokens{Panel: "panel"}, action)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	h.show(SavedWindow{Window: Window{Open: true}})
	h.run(t, "catalog.draft", `{"path":"/r"}`)
	for action, want := range map[connectionui.Action]bool{save: false, open: true} {
		if got := order(action); got.Command != "catalog.add" || got.Arguments["open"] != want || got.Arguments["path"] != "/r" || got.Arguments["adapter"] != "local" || got.Arguments["projectionToken"] != "panel" || got.Arguments["repository"] != nil {
			t.Error(got)
		}
	}
	h.run(t, "catalog.draft", `{"repository":"alpha","name":"typed"}`)
	if got := order(save); fmt.Sprint(got) != fmt.Sprint(connectionform.Order{Command: "catalog.edit", Arguments: map[string]any{"repository": "a-main", "name": "typed", "group": "g", "favorite": true, "projectionToken": "panel"}}) {
		t.Error(got)
	}
	h.run(t, "catalog.draft", `{"repository":"alpha","path":"/moved"}`)
	if got := order(save); got.Command != "repo.source.configure" || got.Arguments["repository"] != "a-main" || got.Arguments["path"] != "/moved" || got.Arguments["name"] != "typed" || got.Arguments["projectionToken"] != "panel" {
		t.Error(got)
	}
}

func TestWelcome(t *testing.T) {
	h := newHost(t)
	h.engine.State = h.engine.State.WithPath("/typed")
	page, s := h.engine.Welcome(newBuilder(), connectionview.Values{Available: true}, h.Run(), []string{"/recent"}, nil)
	if rowIDs(s.Rows()) != "beta gamma alpha " || s.Rows()[2].Detail != "/alpha" || s.Rows()[2].Name != "Alpha" || s.Rows()[1].Detail == "" || s.Fields()[0].Value != "/typed" || s.Values().DraftToken != feature.DraftToken(h.Run(), "repository", "local", "/typed") || s.Values().Scene != "run:welcome" || s.Values().RowsToken != h.engine.RowsToken(h.Run()) {
		t.Error(s.Rows(), s.Values())
	}
	tokens := connectionform.Tokens{Panel: "panel", Draft: "draft"}
	recent := connectionui.Action{Kind: connectionview.OpenRecentLocal, Value: "/recent"}
	for _, c := range []struct {
		action connectionui.Action
		want   connectionform.Order
	}{
		{connectionui.Action{Kind: connectionview.EditField, Name: "path", Value: "x"}, connectionform.Order{Command: "repo.draft", Continues: true, Arguments: map[string]any{"target": "local", "fields": []cmdexec.FormField{{Name: "path", Value: "x"}}, "projectionToken": "draft"}}},
		{connectionui.Action{Kind: connectionview.EditField, Name: "other"}, connectionform.Order{}},
		{connectionui.Action{Kind: connectionview.OpenLocal}, connectionform.Order{Command: "repo.open", Arguments: map[string]any{"path": "/typed"}}},
		{connectionui.Action{Kind: connectionview.OpenCatalog}, connectionform.Order{Command: "catalog.open", Arguments: map[string]any{}}},
		{connectionui.Action{Kind: connectionview.ActivateRow, Value: "alpha"}, connectionform.Order{Command: "catalog.activate", Arguments: map[string]any{"repository": "alpha", "projectionToken": "panel"}}},
		{connectionui.Action{Kind: connectionview.ActivateRow, Value: "old"}, connectionform.Order{}},
		{recent, connectionform.Order{}}, {connectionui.Action{Kind: connectionview.OpenRecentLocal, Value: "alpha"}, connectionform.Order{}}, {connectionui.Action{Kind: connectionview.OpenSSH}, connectionform.Order{}},
	} {
		got, err := page.Order(tokens, c.action)
		if (err != nil) != (c.want.Command == "") || err == nil && fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Error(c.action, got, err)
		}
	}
	h.engine.Use(nil, nil)
	page, s = h.engine.Welcome(newBuilder(), connectionview.Values{}, h.Run(), []string{"/recent"}, nil)
	if len(s.Rows()) != 1 || s.Rows()[0].Name != "/recent" {
		t.Error(s.Rows())
	}
	if got, err := page.Order(tokens, recent); err != nil || got.Command != "repo.open" || got.Arguments["path"] != "/recent" {
		t.Error(got, err)
	}
	recent.Value = "/gone"
	if _, err := page.Order(tokens, recent); err == nil {
		t.Error("a path that is not listed")
	}
}

func TestProfileTargetAndFrameGuardMatchOriginalWindow(t *testing.T) {
	h := newHost(t)
	engine := &h.engine
	engine.State.window = Window{Open: true, Section: Connections, ProfileSelected: "connection/server", Query: "q"}
	target, ok := engine.State.Shown().ProfileTarget()
	if !ok || !target.Selected || target.Target != "server" || target.Query != "q" {
		t.Fatal(target)
	}
	if _, ok := (Window{}).ProfileTarget(); ok {
		t.Fatal("non-profile")
	}
	check := engine.WindowGuard(engine.State.reading.Version)
	if err := check(); err != nil {
		t.Fatal(err)
	}
	engine.State.reading.Version++
	if check() == nil {
		t.Fatal("stale frame")
	}
}
