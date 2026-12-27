package catalog

import (
	"reflect"
	"strings"
	"testing"

	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func TestDraftOfASource(t *testing.T) {
	c := example()
	entry := c.Entries["beta"]
	s := entry.Sources["b-main"]
	s.ExecutionID = "local"
	entry.Sources["b-main"] = s
	for key, want := range map[string]Draft{
		NewEntry: {Kind: "local-git", Python: "python3", Adapter: "ssh-native"},
		"gone":   {Kind: "local-git", Python: "python3", Adapter: "ssh-native"},
		"alpha":  {Kind: "local-git", Path: "/alpha", Name: "Alpha", Group: "g", Favorite: true, Execution: repocatalog.LocalDefaultExecution, Adapter: "local"},
		"b-main": {Kind: "local-git", Path: "/beta", Name: "beta", Group: "g", Execution: "local", Git: "git", Adapter: "local"},
		"gamma":  {Kind: "ssh-git", Path: "/gamma", Name: "文件", Connection: "server", Host: "host", User: "user", Port: "22", Execution: "remote", Git: "/far/git", Python: "/far/python", Adapter: "ssh-helper"},
	} {
		got := newDraft(c, key)
		if got.Baseline != got.Source() {
			t.Error(key, "begins as changed")
		}
		if got.Baseline = ""; got != want {
			t.Errorf("%s: %+v", key, got)
		}
	}
}

func TestSourceLeavesOutWhatAProfileStandsFor(t *testing.T) {
	base := Draft{Kind: "ssh-git", Path: "/r", Host: "h", User: "u", Port: "1", Git: "g", Python: "p", Adapter: "ssh-native"}
	for name, c := range map[string]struct {
		profile Draft
		change  func(*Draft)
		counts  bool
	}{
		"host":              {base, func(d *Draft) { d.Host = "x" }, true},
		"program":           {base, func(d *Draft) { d.Git = "x" }, true},
		"adapter":           {base, func(d *Draft) { d.Adapter = "ssh-helper" }, true},
		"name":              {base, func(d *Draft) { d.Name, d.Group, d.Favorite = "x", "x", true }, false},
		"host by profile":   {Draft{Kind: "ssh-git", Connection: "c"}, func(d *Draft) { d.Host, d.User, d.Port = "x", "x", "2" }, false},
		"git by profile":    {Draft{Kind: "ssh-git", Execution: "e"}, func(d *Draft) { d.Git, d.Python, d.Adapter = "x", "x", "ssh-helper" }, false},
		"adapter for local": {Draft{Kind: "local-git"}, func(d *Draft) { d.Adapter = "ssh-helper" }, false},
	} {
		d := c.profile
		c.change(&d)
		if (d.Source() != c.profile.Source()) != c.counts {
			t.Error(name)
		}
	}
}

func TestBaselineOfOlderFiles(t *testing.T) {
	c := example()
	for old, want := range map[string]string{
		`["ssh-git","/r","","h","","","","git","python3"]`:  `["ssh-git","/r","","h","","","","git","python3","ssh-helper"]`,
		`["ssh-git","/r","","h","","","e","git","python3"]`: `["ssh-git","/r","","h","","","e","git","python3",""]`,
		`["local-git","/r","","","","","","",""]`:           `["local-git","/r","","","","","","","",""]`,
		`["short"]`: `["short"]`, "text": "text", "": newDraft(c, "alpha").Baseline,
	} {
		if got := (Draft{Baseline: old}).begun(c, "alpha").Baseline; got != want {
			t.Error(old, got)
		}
	}
	if got := (Draft{}).begun(c, NewEntry).Baseline; got != "" {
		t.Error("a new repository began with a source", got)
	}
}

func TestSameLeavesOutWhatIsNotSaved(t *testing.T) {
	local := Draft{Kind: "local-git", Path: "/r", Adapter: "ssh-native", Baseline: "b"}
	other := local
	other.Baseline, other.Adapter = "", "local"
	if !local.same(other) {
		t.Error("told apart by the adapter of a local source")
	}
	if other.Name = "n"; local.same(other) {
		t.Error("another name is the same")
	}
	remote, helper := Draft{Kind: "ssh-git", Adapter: "ssh-native"}, Draft{Kind: "ssh-git", Adapter: "ssh-helper"}
	if remote.same(helper) {
		t.Error("another way to run Git is the same")
	}
	if remote.arguments()["adapter"] != "ssh-native" || local.arguments()["adapter"] != "local" {
		t.Error(remote.arguments(), local.arguments())
	}
}

func TestCandidate(t *testing.T) {
	c, application := example(), gitread.Executor{Executable: "/app/git"}
	server := gitread.SSHConfig{Host: "host", User: "user", Port: 22, Git: "/far/git", Python: "/far/python", Adapter: "ssh-helper"}
	for name, x := range map[string]struct {
		d        Draft
		location string
		executor gitread.Executor
		reason   string
	}{
		"local":              {Draft{Kind: "local-git", Path: "/r"}, "/r", application, ""},
		"own program":        {Draft{Kind: "local-git", Path: "/r", Git: "git"}, "/r", gitread.Executor{}, ""},
		"bad program":        {Draft{Kind: "local-git", Path: "/r", Git: "not/absolute"}, "", application, "Git"},
		"default profile":    {Draft{Kind: "local-git", Path: "/r", Execution: repocatalog.LocalDefaultExecution, Git: "typed"}, "/r", application, ""},
		"local profile":      {Draft{Kind: "local-git", Path: "/r", Execution: "local"}, "/r", gitread.Executor{}, ""},
		"no path":            {Draft{Kind: "local-git", Path: " "}, "", gitread.Executor{}, "请输入仓库路径"},
		"remote":             {Draft{Kind: "ssh-git", Path: "/r", Connection: "server", Execution: "remote", Host: "typed"}, server.Location("/r"), gitread.Executor{SSH: server}, ""},
		"no remote path":     {Draft{Kind: "ssh-git", Host: "h", Adapter: "ssh-native"}, "", gitread.Executor{}, "请输入远程仓库路径"},
		"no host":            {Draft{Kind: "ssh-git", Path: "/r", Adapter: "ssh-native"}, "", gitread.Executor{}, "主机"},
		"unknown kind":       {Draft{Kind: "other", Path: "/r"}, "", gitread.Executor{}, "无效仓库来源类型"},
		"connection gone":    {Draft{Kind: "ssh-git", Path: "/r", Connection: "gone"}, "", gitread.Executor{}, "连接配置不适用于此来源"},
		"connection unused":  {Draft{Kind: "local-git", Path: "/r", Connection: "server"}, "", gitread.Executor{}, "连接配置不适用于此来源"},
		"execution gone":     {Draft{Kind: "local-git", Path: "/r", Execution: "gone"}, "", gitread.Executor{}, "执行配置不适用于此来源"},
		"execution elsewhen": {Draft{Kind: "local-git", Path: "/r", Execution: "remote"}, "", gitread.Executor{}, "执行配置不适用于此来源"},
	} {
		location, executor, err := x.d.Candidate(c, application)
		if x.reason != "" {
			if err == nil || !strings.Contains(err.Error(), x.reason) {
				t.Error(name, err)
			}
			continue
		}
		if err != nil || location != x.location || executor != x.executor {
			t.Error(name, location, executor, err)
		}
	}
}

func TestProfilesOfAVerifiedDraft(t *testing.T) {
	server := gitread.Executor{SSH: gitread.SSHConfig{Host: "new-host", User: "me", Port: 7, Git: "/g", Adapter: "ssh-native"}}
	c := example()
	execution, connection, err := Draft{Kind: "ssh-git"}.Profiles(&c, server)
	if err != nil || connection == "" || c.Connections[connection].Host != "new-host" || c.Connections[connection].User != "me" || c.Connections[connection].Port != 7 || c.Executions[execution].Git != "/g" || c.Executions[execution].Backend != repocatalog.SSHGit || c.Executions[execution].Adapter != "ssh-native" {
		t.Fatal(c.Connections[connection], c.Executions[execution], err)
	}
	renamed := c.Connections[connection]
	renamed.Name = "kept"
	c.Connections[connection] = renamed
	again, same, err := Draft{Kind: "ssh-git"}.Profiles(&c, server)
	if err != nil || again != execution || same != connection || c.Connections[connection].Name != "kept" || len(c.Connections) != 2 {
		t.Error("the profiles were added twice", len(c.Connections), len(c.Executions))
	}
	if execution, connection, err = (Draft{Kind: "ssh-git", Execution: "remote", Connection: "server"}).Profiles(&c, server); execution != "remote" || connection != "server" || err != nil {
		t.Error(execution, connection, err)
	}
	if execution, connection, err = (Draft{Kind: "local-git"}).Profiles(&c, gitread.Executor{Executable: "/app/git"}); execution != repocatalog.LocalDefaultExecution || connection != "" || err != nil {
		t.Error(execution, connection, err)
	}
	if execution, _, err = (Draft{Kind: "local-git", Git: "/own"}).Profiles(&c, gitread.Executor{Executable: "/own"}); c.Executions[execution].Git != "/own" || c.Executions[execution].Backend != repocatalog.LocalGit || err != nil {
		t.Error(c.Executions[execution], err)
	}
	for _, wrong := range []string{"gone", "remote"} {
		if execution, connection, err = (Draft{Kind: "local-git", Execution: wrong}).Profiles(&c, gitread.Executor{}); err == nil || execution != "" || connection != "" {
			t.Error("used", wrong)
		}
	}
}

func TestEditingADraft(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Selected: "c-main"}})
	e := h.run(t, "catalog.draft", `{"host":"typed","port":"2e"}`)
	featuretest.ExpectKinds(t, e, "catalog.draft.applied")
	d := h.engine.State.drafts["c-main"]
	if d.Host != "typed" || d.Port != "2e" || d.Path != "/gamma" || d.Execution != "remote" {
		t.Fatal(d)
	}
	if p := panel(e); p.Panel != "catalog" || p.Selected != "c-main" || !p.Visible || p.Key == feature.PanelFact.In(featuretest.Effects(e)[0].Before).Key {
		t.Error(p)
	}
	epoch := h.engine.State.Summary().Session
	e = h.run(t, "catalog.draft", `{"host":"typed"}`)
	featuretest.ExpectKinds(t, e)
	if h.engine.State.Summary().Session != epoch {
		t.Error("an edit that changes nothing counts")
	}
	// Without its profile the draft goes on with the programs.
	h.run(t, "catalog.draft", `{"execution":"","git":""}`)
	if d = h.engine.State.drafts["c-main"]; d.Execution != "" || d.Git != "" || d.Python != "/far/python" || d.Adapter != "ssh-helper" {
		t.Error(d)
	}
	h.run(t, "catalog.draft", `{"user":"me","python":"/own/python"}`)
	if d = h.engine.State.drafts["c-main"]; d.User != "me" || d.Python != "/own/python" {
		t.Error(d)
	}
	h.run(t, "catalog.draft", `{"kind":"local-git","favorite":true}`)
	if d = h.engine.State.drafts["c-main"]; d.Connection != "" || d.Execution != "" || d.Adapter != "local" || d.Host != "typed" || !d.Favorite {
		t.Error(d)
	}
	h.run(t, "catalog.draft", `{"kind":"ssh-git","adapter":"ssh-helper"}`)
	if d = h.engine.State.drafts["c-main"]; d.Adapter != "ssh-helper" {
		t.Error(d)
	}
	h.commands().Refuses(t, "catalog.draft", `{"repository":"gone","name":"x"}`, "不存在")
}

func TestADraftTakesTheProgramsOfAProfileThatItLeaves(t *testing.T) {
	h := newHost(t)
	h.run(t, "catalog.draft", `{"kind":"ssh-git","execution":"remote"}`)
	h.run(t, "catalog.draft", `{"execution":"another"}`)
	if d := h.engine.State.drafts[NewEntry]; d.Git != "" || d.Python != "python3" || d.Adapter != "ssh-native" {
		t.Error("another profile does not give up the first one", d)
	}
	h.run(t, "catalog.draft", `{"execution":"remote"}`)
	h.run(t, "catalog.draft", `{"execution":""}`)
	if d := h.engine.State.drafts[NewEntry]; d.Git != "/far/git" || d.Python != "/far/python" || d.Adapter != "ssh-helper" {
		t.Error(d)
	}
}

func TestEditingSelectsTheDraft(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Selected: "a-main"}})
	session := h.engine.State.Session()
	e := h.run(t, "catalog.draft", `{"repository":"beta"}`)
	featuretest.ExpectKinds(t, e, "catalog.draft.applied")
	if h.engine.State.Shown().Selected != "b-main" || h.engine.State.Session() == session {
		t.Error(h.engine.State.Shown())
	}
	h.show(SavedWindow{})
	h.run(t, "catalog.draft", `{"path":"/r"}`)
	if h.engine.State.Shown().Selected != NewEntry || h.engine.State.drafts[NewEntry].Path != "/r" {
		t.Error("not a new repository", h.engine.State.Shown())
	}
}

func TestATokenOfADraft(t *testing.T) {
	h := newHost(t)
	token := h.engine.DraftToken(h.Run(), "alpha")
	h.run(t, "catalog.draft", `{"repository":"a-main","name":"x","projectionToken":"`+token+`"}`)
	h.commands().Refuses(t, "catalog.draft", `{"repository":"a-main","name":"y","projectionToken":"`+token+`"}`, "草稿已变化")
	token = feature.DraftToken(h.Run(), "profile", "connection/new", h.engine.Profile("connection", ""))
	h.run(t, "catalog.profile.draft", `{"kind":"connection","name":"x","projectionToken":"`+token+`"}`)
	h.commands().Refuses(t, "catalog.profile.draft", `{"kind":"connection","name":"y","projectionToken":"`+token+`"}`, "草稿已变化")
}

func TestEditingAProfile(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Section: Connections}})
	e := h.run(t, "catalog.profile.draft", `{"kind":"connection","target":"server","name":"","port":"-","user":"typed","host":"other"}`)
	featuretest.ExpectKinds(t, e, "profile.draft.applied")
	if d := h.engine.Profile("connection", "server"); d.Name != "" || d.Port != "-" || d.User != "typed" || d.Host != "other" || h.engine.State.Shown().ProfileSelected != "connection/server" {
		t.Error(d)
	}
	h.run(t, "catalog.profile.draft", `{"kind":"execution","mode":"ssh-git","git":"g","python":"p","connection":"server"}`)
	d := h.engine.Profile("execution", "new")
	if d.Backend != "ssh-git" || d.Adapter != "ssh-native" || d.Git != "g" || d.Python != "p" || d.Connection != "server" {
		t.Error(d)
	}
	h.run(t, "catalog.profile.draft", `{"kind":"execution","adapter":"ssh-helper"}`)
	h.run(t, "catalog.profile.draft", `{"kind":"execution","mode":"ssh-git"}`)
	if d = h.engine.Profile("execution", "new"); d.Adapter != "ssh-helper" {
		t.Error("the same kind of program chose another way to run", d)
	}
	if h.engine.Profile("execution", "") != d {
		t.Error("a new profile has two drafts")
	}
	h.commands().Refuses(t, "catalog.profile.draft", `{"kind":"execution","mode":"other"}`, "执行后端无效")
	h.commands().Refuses(t, "catalog.profile.draft", `{"kind":"execution","adapter":"other"}`, "执行策略无效")
	h.commands().Refuses(t, "catalog.profile.draft", `{"kind":"execution","target":"gone"}`, "执行配置不存在")
}

func TestAnEditCanBePartOfAnotherCommand(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Selected: NewEntry}})
	path := "/chosen"
	v, err := Fill(h, NewEntry, "", Fields{Path: &path})
	if err != nil || len(v.Effects()) != 1 || feature.PanelFact.In(v.Target()).Selected != NewEntry || h.engine.State.drafts[NewEntry].Path != "" {
		t.Fatal(v, err)
	}
	feature.PanelFact.In(v.Target()).Selected = "foreign"
	if feature.PanelFact.In(v.Effects()[0].After).Selected != NewEntry {
		t.Error("target shared with effect")
	}
	feature.PanelFact.In(v.Effects()[0].After).Selected = "another"
	if feature.PanelFact.In(v.Target()).Selected != NewEntry {
		t.Error("effect shared with target")
	}
	v.Install(h)
	if h.engine.State.drafts[NewEntry].Path != path {
		t.Error("not installed")
	}
}

// submitted is a window whose draft a command has begun to save.
func submitted(t *testing.T, w Window, key string, saves bool) (*fakeHost, submission) {
	h := newHost(t)
	d := newDraft(example(), key)
	d.Name = "typed"
	h.show(SavedWindow{Window: w, Drafts: drafts(d, key)})
	if !saves {
		d.Name = "from elsewhere"
	}
	return h, h.engine.submitting(key, &d)
}

func TestSavingUsesUpTheDraftOnScreen(t *testing.T) {
	open := Window{Open: true, Selected: "a-main"}
	for name, c := range map[string]struct {
		w     Window
		saves bool
		used  bool
	}{
		"on screen":       {open, true, true},
		"named section":   {Window{Open: true, Section: Repositories, Selected: "a-main"}, true, true},
		"another section": {Window{Open: true, Section: Connections, Selected: "a-main"}, true, false},
		"closed":          {Window{Selected: "a-main"}, true, false},
		"another entry":   {Window{Open: true, Selected: "b-main"}, true, false},
		"other values":    {open, false, false},
	} {
		h, s := submitted(t, c.w, "a-main", c.saves)
		session := h.engine.State.Session()
		settled := h.engine.afterSave(s, "a-main")
		if (len(settled.Effects()) == 1) != c.used {
			t.Error(name, settled.Effects())
		}
		settled.Install(h)
		if _, kept := h.engine.State.drafts["a-main"]; kept == c.used || (h.engine.State.Session() != session) != c.used || h.engine.State.Shown().Selected != c.w.Selected {
			t.Error(name, kept, h.engine.State.Shown())
		}
	}
	h, _ := submitted(t, open, "a-main", true)
	if s := h.engine.submitting("a-main", nil); len(h.engine.afterSave(s, "a-main").Effects()) != 0 {
		t.Error("used up by a command that saves no draft")
	}
}

func TestADraftTypedOnIsKept(t *testing.T) {
	h, s := submitted(t, Window{Open: true, Selected: "a-main"}, "a-main", true)
	if !h.engine.holds(s) || !s.fromWindow || s.key == "" {
		t.Error("another window than the one that submitted")
	}
	h.run(t, "catalog.filter", `{"query":"x"}`)
	h.run(t, "catalog.profile.draft", `{"kind":"connection","name":"x"}`)
	if !h.engine.holds(s) {
		t.Error("the search and other drafts do not matter")
	}
	h.run(t, "catalog.draft", `{"name":"typed on"}`)
	if h.engine.holds(s) || len(h.engine.afterSave(s, "a-main").Effects()) != 0 || len(h.engine.afterMove(s, "alpha", "a-other").Effects()) != 0 {
		t.Error("dropped what was typed on")
	}
	closed, elsewhere := submitted(t, Window{Selected: "a-main"}, "a-main", true)
	closed.run(t, "catalog.draft", `{"name":"typed on"}`)
	if !closed.engine.holds(elsewhere) || elsewhere.fromWindow {
		t.Error("a command from elsewhere depends on the window")
	}
}

func TestAnAddedRepositoryIsSelected(t *testing.T) {
	h, s := submitted(t, Window{Open: true, Selected: NewEntry}, NewEntry, true)
	h.inputs = []string{"catalog/new/name"}
	settled := h.engine.afterSave(s, "added")
	w := SavedWindow{Drafts: drafts(Draft{}, "x")}
	if renames := settled.Save(&w); w.Selected != "added" || len(w.Drafts) != 0 || len(renames) != 1 || renames[0].Apply("catalog/new/path") != "catalog/added/path" {
		t.Error(w, renames)
	}
	// Editing the detached checkpoint must not change the pending installation.
	settled.Save(&w)[0] = Rename{}
	was := h.engine.State.Summary().Session
	settled.Install(h)
	if told := settled.Effects()[0].After; *feature.PanelFact.In(told) != h.engine.State.Summary() || h.engine.State.Summary().Session == was {
		t.Error("the receipt tells of another window", told)
	}
	returned := settled.Effects()
	returned[0].Kind = ""
	feature.PanelFact.In(returned[0].After).Selected = "foreign"
	if again := settled.Effects()[0]; again.Kind == "" || feature.PanelFact.In(again.After).Selected != "added" {
		t.Error("published effect shared storage")
	}
	if h.engine.State.Shown().Selected != "added" || len(h.engine.State.drafts) != 0 || h.inputs[0] != "catalog/added/name" {
		t.Error(h.engine.State.Shown(), h.inputs)
	}
}

func TestAnotherSourceOfAnEntryIsShown(t *testing.T) {
	open := func(selected string) Window { return Window{Open: true, Selected: selected} }
	for name, c := range map[string]struct {
		selected string
		drafted  bool
		saves    bool
		want     string
		renames  int
		dropped  bool
	}{
		"its draft":              {"a-main", true, true, "a-other", 1, true},
		"another draft":          {"a-main", true, false, "a-main", 0, false},
		"no draft":               {"a-main", false, false, "a-other", 0, false},
		"by its entry":           {"alpha", false, false, "a-other", 0, false},
		"nothing selected":       {"", false, false, "a-other", 0, false},
		"another one is shown":   {"b-main", false, false, "b-main", 0, false},
		"a draft, not on screen": {"b-main", true, false, "b-main", 0, false},
	} {
		h := newHost(t)
		h.engine.State.content = content{window: open(c.selected)}
		d := Draft{Name: "typed"}
		if c.drafted {
			h.engine.State.content = h.engine.State.withDraft("a-main", d)
		}
		var saves *Draft
		if c.saves {
			saves = &d
		}
		settled := h.engine.afterMove(h.engine.submitting("a-main", saves), "alpha", "a-other")
		var w SavedWindow
		w.Drafts = map[string]*Draft{"previous": {}}
		renames := settled.Save(&w)
		if (w.Drafts != nil) != c.drafted || w.Drafts["previous"] != nil {
			t.Error(name, "saved source change lost the distinction between absent and empty drafts", w.Drafts)
		}
		if w.Selected != c.want || len(renames) != c.renames || (w.Drafts["a-main"] == nil) != (c.dropped || !c.drafted) || (len(settled.Effects()) == 1) != (c.want != c.selected) {
			t.Error(name, w, renames, settled.Effects())
		}
	}
	// What was typed about the other source stays under its own name.
	h, s := submitted(t, open("a-main"), "a-main", true)
	h.engine.State.content = h.engine.State.withDraft("a-other", Draft{Name: "other"})
	var w SavedWindow
	if renames := h.engine.afterMove(s, "alpha", "a-other").Save(&w); len(renames) != 0 || w.Selected != "a-other" || w.Drafts["a-other"].Name != "other" || w.Drafts["a-main"] != nil {
		t.Error(w, renames)
	}
}

func TestShowingLastsUntilTheWindowChanges(t *testing.T) {
	h := newHost(t)
	if h.engine.Untouched(h.engine.Showing()) {
		t.Error("a closed window is shown")
	}
	h.run(t, "catalog.open", `{}`)
	v := h.engine.Showing()
	h.run(t, "catalog.filter", `{}`)
	if !h.engine.Untouched(v) {
		t.Error("nothing has changed")
	}
	h.run(t, "catalog.filter", `{"query":"x"}`)
	if h.engine.Untouched(v) {
		t.Error("the search has changed")
	}
}

func TestSettlingAProfile(t *testing.T) {
	key, other := connectionform.Key("execution", "used"), connectionform.Key("execution", "other")
	for name, c := range map[string]struct {
		selected string
		v        Settlement
		want     string
	}{
		"saved":           {key, Settlement{Saved: "stored", Owned: true}, "execution/stored"},
		"removed":         {key, Settlement{Owned: true}, "execution/new"},
		"another removed": {other, Settlement{Owned: true}, other},
		"typed on":        {key, Settlement{Saved: "stored"}, key},
	} {
		h := newHost(t)
		h.show(SavedWindow{Window: Window{Open: true, ProfileSelected: c.selected}, ProfileDrafts: map[string]*connectionform.Draft{key: {Name: "typed"}, other: {Name: "kept"}}})
		c.v.Kind, c.v.Target = "execution", "used"
		before := h.engine.State
		effects, install := h.engine.Settle(c.v)
		if !reflect.DeepEqual(h.engine.State, before) || (len(effects) == 1) != c.v.Owned {
			t.Error(name, "changed before the commit", effects)
		}
		install()
		_, kept := h.engine.State.profiles[key]
		if h.engine.State.Shown().ProfileSelected != c.want || kept == c.v.Owned || h.engine.State.profiles[other].Name != "kept" || (h.engine.State.Session() != before.Session()) != c.v.Owned {
			t.Error(name, h.engine.State.Shown(), h.engine.State.profiles)
		}
	}
}

func TestEditingKeyIsAboutOneProfile(t *testing.T) {
	h := newHost(t)
	h.show(SavedWindow{Window: Window{Open: true, Section: Connections, ProfileSelected: "connection/server"}})
	key := func() string { return h.engine.EditingKey("connection", "server") }
	if !h.engine.ShowsProfile("connection", "server") || h.engine.ShowsProfile("connection", "new") || h.engine.ShowsProfile("execution", "new") {
		t.Error("shows another profile")
	}
	was := key()
	h.run(t, "catalog.filter", `{"query":"x"}`)
	if key() != was {
		t.Error("the search matters")
	}
	h.run(t, "catalog.profile.draft", `{"kind":"connection","target":"server","name":"x"}`)
	if key() == was {
		t.Error("the draft does not matter")
	}
	was = key()
	h.run(t, "catalog.open", `{"visible":false}`)
	if key() == was || h.engine.ShowsProfile("connection", "server") {
		t.Error("the window does not matter")
	}
}
