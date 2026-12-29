package browse

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

type fakeHost struct {
	busyOpening bool
	featuretest.Host
	engine     Engine
	slot       cmdexec.Slot
	exporting  bool
	settings   fakeSettings
	catalog    fakeCatalog
	bindError  error
	archived   string
	discovered *Discovery
}

func (h *fakeHost) Browser() *Engine    { return &h.engine }
func (h *fakeHost) Slot() *cmdexec.Slot { return &h.slot }
func (h *fakeHost) Exporting() bool     { return h.exporting }
func (h *fakeHost) Settings() Settings  { return &h.settings }
func (h *fakeHost) Catalog() Catalog    { return &h.catalog }
func (h *fakeHost) Bind(e gitread.Executor) (*gitread.Binding, error) {
	return gitread.NewBinding(e), h.bindError
}

type fakeSettings struct {
	servers []gitread.SSHConfig
	visits  []Visit
	refuses error
	writes  int
}

func (s *fakeSettings) Servers() []gitread.SSHConfig { return s.servers }
func (s *fakeSettings) Visits() []Visit              { return s.visits }
func (s *fakeSettings) SaveVisits(v []Visit) (func(), error) {
	if s.refuses != nil {
		return nil, s.refuses
	}
	s.writes++
	return func() { s.visits = v }, nil
}

type fakeCatalog struct {
	profiles map[string]repocatalog.ConnectionProfile
	editing  bool
	draft    Draft
	location Location
	filled   *Choice
	refuses  error
	same     bool // the draft already says so
}

func (c *fakeCatalog) Connections() map[string]repocatalog.ConnectionProfile { return c.profiles }
func (c *fakeCatalog) Draft() (Draft, bool)                                  { return c.draft, c.editing }
func (c *fakeCatalog) Resolve(repository string) string {
	return strings.TrimPrefix(repository, "alias-")
}
func (c *fakeCatalog) Location(Draft) Location { return c.location }
func (c *fakeCatalog) Fill(d Draft, choice Choice) (Filling, error) {
	if c.refuses != nil {
		return Filling{}, c.refuses
	}
	v := Filling{Target: cmdkernel.Target{Path: d.Key}, Install: func() { c.filled = &choice }}
	if !c.same {
		v.Effects = []cmdkernel.Effect{{Kind: "catalog.draft.applied"}}
	}
	return v, nil
}

func (h *fakeHost) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func (h *fakeHost) ask(t *testing.T, mode, arguments string) *cmdexec.Execution {
	t.Helper()
	return h.commands().Run(t, "repo.browse", request(mode, arguments))
}

func (h *fakeHost) refuses(t *testing.T, mode, arguments, reason string) {
	t.Helper()
	h.commands().Refuses(t, "repo.browse", request(mode, arguments), reason)
}

func request(mode, arguments string) string {
	if arguments != "" {
		arguments = "," + arguments
	}
	return fmt.Sprintf(`{"mode":%q%s}`, mode, arguments)
}

// opening is a command of the application that asks for a repository.
func (h *fakeHost) opening(t *testing.T) *cmdexec.Execution {
	t.Helper()
	e := h.Begin(t, "repo.open", feature.Start{}, nil)
	return e
}

func (h *fakeHost) open(t *testing.T, folder string) *cmdexec.Execution {
	t.Helper()
	e := h.opening(t)
	h.engine.Open(h, e, folder)
	e.Kernel.FinishBody(nil)
	return e
}

// tree has two visible folders, a hidden one, a link and a file.
func tree(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"beta/inner", "Alpha", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "beta"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for name, stamp := range map[string]int64{"beta": 1600000000, "Alpha": 1560000000} {
		if err := os.Chtimes(filepath.Join(root, name), time.Unix(stamp, 0), time.Unix(stamp, 0)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func shown(t *testing.T) (*fakeHost, string) {
	t.Helper()
	h, root := &fakeHost{}, tree(t)
	h.open(t, root)
	h.Finish(t)
	h.Failed(t, "", false)
	return h, root
}

func (h *fakeHost) names() []string { return h.engine.Report(h).Names }

func TestAFolderIsShownAndRemembered(t *testing.T) {
	h, root := &fakeHost{}, tree(t)
	e := h.open(t, root)
	if r := h.engine.Report(h); !r.Open || !r.Busy || r.Ready || r.Path != "" || r.Source != "local" || r.Sort != "name-asc" || r.Token != "browse:run:1:1" {
		t.Errorf("while it is read: %+v", r)
	}
	if h.slot.Command.Kind != "browse-repository-directories" {
		t.Error(h.slot.Command.Kind)
	}
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "repository.browse.opened", "repository.browse.loaded", "repository.browse.visited")
	r := h.engine.Report(h)
	if !r.Ready || r.Target != root || r.Path != root || r.Address != root || !slices.Equal(r.Names, []string{"Alpha", "beta", "link"}) || !slices.Equal(r.History, []string{root}) {
		t.Errorf("%+v", r)
	}
	loaded := feature.PanelFact.In(featuretest.Effects(e)[1].After)
	if loaded.Panel != "repository-browser" || !loaded.Visible || loaded.Session != 1 || loaded.Selected != "local" || loaded.Count != 4 {
		t.Errorf("%+v", loaded)
	}
	h.ask(t, "refresh", "")
	h.Finish(t)
	if h.settings.writes != 1 {
		t.Error("the same folder is remembered again")
	}
}

func TestVisitsAreLimited(t *testing.T) {
	var prior []Visit
	for i := range 30 {
		prior = append(prior, Visit{"local", fmt.Sprint("/", i)})
	}
	got := visited(prior, Visit{"local", "/5"})
	if len(got) != 20 || got[0].Path != "/5" || got[1].Path != "/0" || got[6].Path != "/6" || got[19].Path != "/19" {
		t.Error(got)
	}
	prior = nil
	for i := range 200 {
		prior = append(prior, Visit{fmt.Sprint(i / 10), fmt.Sprint("/", i)})
	}
	if got := visited(prior, Visit{"local", "/"}); len(got) != 160 || got[159] != prior[158] {
		t.Error(len(got), got[159])
	}
}

func TestAFolderThatCannotBeReadLeavesTheLastOne(t *testing.T) {
	h, root := shown(t)
	h.ask(t, "go", `"path":"`+root+`/missing"`)
	h.Finish(t)
	h.Failed(t, "task_failed", false)
	if r := h.engine.Report(h); r.Path != root || len(r.Names) != 3 || !strings.Contains(r.Error, "no such file") || !r.Ready {
		t.Errorf("%+v", r)
	}
	h.ask(t, "address", `"value":"`+root+`"`)
	if h.slot.Err == "" {
		t.Error("an address that has not changed settles the error")
	}
	h.ask(t, "address", `"value":"/elsewhere"`)
	if r := h.engine.Report(h); r.Error != "" || r.Ready || r.Path != root {
		t.Errorf("another address: %+v", r)
	}
	h.bindError = errors.New("no program")
	h.ask(t, "refresh", "")
	h.Finish(t)
	if h.slot.Err != "no program" {
		t.Error(h.slot.Err)
	}
}

func TestVisitsThatCannotBeSaved(t *testing.T) {
	h, root := &fakeHost{}, tree(t)
	h.settings.refuses = errors.New("disk is full")
	e := h.open(t, root)
	h.Finish(t)
	h.Failed(t, "repository_browser_history", false)
	featuretest.ExpectKinds(t, e, "repository.browse.opened", "repository.browse.loaded")
	if r := h.engine.Report(h); r.Path != root || r.Error != "保存路径历史失败: disk is full" || h.settings.visits != nil {
		t.Errorf("%+v", r)
	}
}

func TestVisitsNeedTheirEffect(t *testing.T) {
	h, root := &fakeHost{}, tree(t)
	e := h.opening(t)
	e.Kernel.EffectContract = &cmdkernel.ResultContract{ID: "test", Effects: []string{"repository.browse.opened", "repository.browse.loaded"}, TaskPolicies: []string{"read"}}
	h.engine.Open(h, e, root)
	h.Finish(t)
	if h.Failed(t, "repository_browser_history", false); h.settings.writes != 0 {
		t.Error("the settings are written first")
	}
}

func TestAReadingNeedsItsWindowAndSource(t *testing.T) {
	useFakeSSH(t)
	h, root := shown(t)
	arrive := func(meanwhile func()) *cmdexec.Execution {
		e := h.ask(t, "enter", `"target":"beta"`)
		install := h.Next(t)
		meanwhile()
		// The result has already left its task when the window decides about it.
		h.slot.Busy = true
		install()
		return e
	}
	e := arrive(func() { h.engine.State = h.engine.State.closed() })
	featuretest.ExpectKinds(t, e, "repository.browse.changed")

	for name, change := range map[string]func(*State){
		"session": func(s *State) { s.session++ },
		"source":  func(s *State) { s.source.id = "other" },
	} {
		h, root = shown(t)
		e = arrive(func() { change(&h.engine.State) })
		if featuretest.ExpectKinds(t, e, "repository.browse.changed"); h.engine.listing.path != root {
			t.Error(name)
		}
	}
	h, root = shown(t)
	arrive(func() { h.engine.State.address, h.engine.State.query = "/typed", "x" })
	if r := h.engine.Report(h); r.Path != root+"/beta" || r.Address != "/typed" || r.Query != "" {
		t.Errorf("what was typed meanwhile: %+v", r)
	}
}

func TestGoingToFolders(t *testing.T) {
	h, root := shown(t)
	for _, step := range []struct{ mode, arguments, path string }{
		{"enter", `"target":"beta"`, root + "/beta"},
		{"up", "", root},
		{"history", `"target":"` + root + `/beta"`, root + "/beta"},
		{"enter", `"target":".."`, root},
		{"go", `"path":"` + root + `/Alpha"`, root + "/Alpha"},
		{"refresh", "", root + "/Alpha"},
	} {
		h.ask(t, step.mode, step.arguments)
		h.Finish(t)
		if got := h.engine.listing.path; got != step.path {
			t.Fatalf("%s %s: %s", step.mode, step.arguments, got)
		}
	}
	h.ask(t, "address", `"value":"`+root+`"`)
	h.ask(t, "go", "")
	h.Finish(t)
	if h.engine.listing.path != root {
		t.Error("the typed address", h.engine.listing.path)
	}
	t.Setenv("HOME", root+"/beta")
	h.ask(t, "home", "")
	h.Finish(t)
	if h.engine.listing.path != root+"/beta" {
		t.Error("home", h.engine.listing.path)
	}
	h.refuses(t, "go", `"path":"relative"`, "绝对路径")
	h.refuses(t, "go", `"path":"/a\nb"`, "绝对路径")
	h.refuses(t, "history", `"target":"/never"`, "路径历史已变化")
	h.refuses(t, "enter", `"target":"nothing"`, "目录选项已变化")
	h.refuses(t, "enter", `"target":".hidden"`, "目录选项已变化")
	h.refuses(t, "sideways", "", "未知仓库浏览操作")
	h.slot.Busy = true
	h.refuses(t, "enter", `"target":"inner"`, "目录选项已变化")
	h.refuses(t, "select", `"target":"inner"`, "目录选项已变化")
	h.slot.Busy = false
	h.engine.listing = listing{}
	h.refuses(t, "up", "", "请先打开目录")
}

func TestFilterAndSelection(t *testing.T) {
	h, root := shown(t)
	state := func(want string, ready bool) {
		t.Helper()
		if r := h.engine.Report(h); r.Selected != want || r.Ready != ready || r.Ready != (r.Target != "") {
			t.Errorf("selected %q, target %q, lost %t", r.Selected, r.Target, r.MissingSelection)
		}
	}
	h.ask(t, "filter", `"value":" ALP "`)
	state("Alpha", true) // the only one is taken
	if !slices.Equal(h.names(), []string{"Alpha"}) {
		t.Error(h.names())
	}
	h.ask(t, "filter", `"value":""`)
	state("Alpha", true)
	h.ask(t, "filter", `"value":"e"`)
	state("beta", true)
	h.ask(t, "filter", `"value":"nothing"`)
	state("", false)
	if !h.engine.State.lost {
		t.Error("the lost selection is forgotten")
	}
	h.ask(t, "filter", `"value":""`)
	state("", true) // back to the folder itself
	h.ask(t, "filter", `"value":"l"`)
	state("", false) // several match
	h.ask(t, "filter", `"value":""`)
	h.ask(t, "select", `"target":".."`)
	state("..", false)
	h.ask(t, "select", `"target":"link"`)
	if got := h.engine.Report(h).Target; got != root+"/link" {
		t.Error(got)
	}

	h.ask(t, "hidden", `"enabled":true`)
	h.ask(t, "select", `"target":".hidden"`)
	h.ask(t, "hidden", `"enabled":false`)
	state("", false)
	h.ask(t, "filter", `"value":""`)
	state("", false) // there was no filter to clear
	h.ask(t, "select", `"target":""`)
	state("", true)
	h.ask(t, "filter", `"value":"hid"`)
	h.ask(t, "hidden", `"enabled":true`)
	state(".hidden", true)
	h.refuses(t, "hidden", "", "是否显示隐藏文件夹")
	h.refuses(t, "select", `"target":"nothing"`, "目录选项已变化")
}

func TestAFolderThatDisappearsLosesItsSelection(t *testing.T) {
	h, root := shown(t)
	h.ask(t, "select", `"target":"Alpha"`)
	h.ask(t, "refresh", "")
	h.Finish(t)
	if h.engine.State.selected != "Alpha" {
		t.Error("a reading gave up the selection")
	}
	if err := os.Remove(filepath.Join(root, "Alpha")); err != nil {
		t.Fatal(err)
	}
	h.ask(t, "refresh", "")
	h.Finish(t)
	if r := h.engine.Report(h); r.Selected != "" || !r.MissingSelection || r.Ready {
		t.Errorf("%+v", r)
	}
	h.ask(t, "enter", `"target":"beta"`)
	h.Finish(t)
	if r := h.engine.Report(h); r.MissingSelection || !r.Ready {
		t.Errorf("another folder: %+v", r)
	}
}

func TestOrder(t *testing.T) {
	h, _ := shown(t)
	choices := field(t, h.draw(), "sort").Choices
	expected := []string{"name-asc", "name-desc", "modified-desc", "modified-asc"}
	if len(choices) != len(expected) {
		t.Fatal("directory menu", choices)
	}
	for i, choice := range choices {
		if choice.Value != expected[i] || choice.Label == "" || choice.Disabled {
			t.Fatalf("order %d: %+v", i, choice)
		}
	}
	all := h.engine.listing.entries
	i := slices.IndexFunc(all, func(e gitread.RepositoryDirectory) bool { return e.Name == "link" })
	if i < 0 {
		t.Fatal("missing link in test listing")
	}
	all[i].Modified = 1700000000
	h.engine.listing.entries = append(all, gitread.RepositoryDirectory{Name: "ALPHA", Modified: 1560000000}, gitread.RepositoryDirectory{Name: "old"})
	before, was := h.engine.listing, slices.Clone(h.engine.listing.entries)
	// Start each time sort from a known order. An entry without a timestamp
	// must end up last whether it started at the end or at the front.
	for _, step := range []struct {
		order string
		want  []string
	}{
		{"name-asc", []string{"ALPHA", "Alpha", "beta", "link", "old"}},
		{"modified-asc", []string{"ALPHA", "Alpha", "beta", "link", "old"}},
		{"name-desc", []string{"old", "link", "beta", "Alpha", "ALPHA"}},
		{"modified-desc", []string{"link", "beta", "ALPHA", "Alpha", "old"}},
	} {
		h.ask(t, "sort", `"target":"`+step.order+`"`)
		if r := h.engine.Report(h); !slices.Equal(r.Names, step.want) || r.Sort != step.order {
			t.Errorf("%s: got %v, want %v", step.order, r.Names, step.want)
		}
	}
	if !slices.Equal(before.entries, was) {
		t.Error("another order has changed a listing in place")
	}
	h.ask(t, "sort", `"target":"name-desc"`)
	h.ask(t, "refresh", "")
	h.Finish(t)
	if !slices.Equal(h.names(), []string{"link", "beta", "Alpha"}) {
		t.Error("a reading ignores the order", h.names())
	}
	h.refuses(t, "sort", `"target":"size"`, "未知目录排序方式")
}

func servers() []gitread.SSHConfig {
	return []gitread.SSHConfig{{Host: "alone", Adapter: "ssh-native"}, {Host: "shared", User: "me", Git: "/opt/git", Adapter: "ssh-native"}}
}

func TestSources(t *testing.T) {
	useFakeSSH(t)
	h, root := shown(t)
	h.settings.servers = servers()
	h.catalog.profiles = map[string]repocatalog.ConnectionProfile{"p": {Name: "Mine", Host: "shared", User: "me"}, "q": {Host: "new", Port: 22}}
	var got []string
	for _, s := range h.engine.sources(h) {
		got = append(got, s.id+"="+s.label)
	}
	if want := []string{"local=本地", "saved:p=Mine · ssh://me@shared", "saved:q=ssh://new:22", "ssh://alone/=ssh://alone"}; !slices.Equal(got, want) {
		t.Error(got)
	}
	h.ask(t, "sort", `"target":"name-desc"`)
	h.ask(t, "hidden", `"enabled":true`)
	h.ask(t, "filter", `"value":"a"`)
	e := h.ask(t, "source", `"target":"saved:p"`)
	if r := h.engine.Report(h); r.Path != "" || r.Query != "" || r.Address != "" || !r.Busy || r.Sort != "name-desc" || !r.ShowHidden || len(r.History) != 0 {
		t.Errorf("another source: %+v", r)
	}
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "repository.browse.changed", "repository.browse.loaded", "repository.browse.visited")
	if v := h.settings.visits[0]; v.Source != "ssh://me@shared/" {
		t.Error("a visit names the profile instead of the server", v)
	}
	h.ask(t, "go", `"path":"`+root+`"`)
	h.Finish(t)
	v, ok := h.engine.Opening(h)
	if want := (Opening{Command: "repo.ssh.open", Path: root, Token: h.engine.token(h), Host: "shared", User: "me", Git: "/opt/git", Adapter: "ssh-native"}); !ok || v != want {
		t.Errorf("%+v", v)
	}
	h.ask(t, "source", `"target":"saved:p"`)
	if h.slot.Busy {
		t.Error("the same source is read again")
	}
	h.catalog.profiles["same"] = repocatalog.ConnectionProfile{Host: "shared", User: "me"}
	h.ask(t, "source", `"target":"saved:same"`)
	if h.engine.State.source.id != "saved:same" || !h.slot.Busy {
		t.Error("another profile of the same server")
	}
	h.Finish(t)
	h.ask(t, "source", `"target":"saved:p"`)
	h.Finish(t)
	h.catalog.profiles = map[string]repocatalog.ConnectionProfile{"p": {Host: "moved"}}
	h.ask(t, "source", `"target":"saved:p"`)
	if !h.slot.Busy {
		t.Error("a profile that names another server is not read again")
	}
	h.Finish(t)
	h.refuses(t, "source", `"target":"saved:gone"`, "仓库连接已变化")
}

func TestOpeningNeedsWhatTheWindowShows(t *testing.T) {
	h, root := shown(t)
	h.ask(t, "select", `"target":"beta"`)
	v, ok := h.engine.Opening(h)
	if !ok || v != (Opening{Command: "repo.open", Path: root + "/beta", Token: h.engine.token(h)}) {
		t.Fatalf("%+v", v)
	}
	for name, other := range map[string]func(*Opening){
		"command": func(v *Opening) { v.Command = "repo.ssh.open" }, "path": func(v *Opening) { v.Path = root }, "token": func(v *Opening) { v.Token = "old" }, "host": func(v *Opening) { v.Host = "h" },
	} {
		w := v
		other(&w)
		if h.engine.HandOver(h, h.opening(t), w) == nil || !h.engine.State.Open() {
			t.Error(name)
		}
	}
	h.slot.Busy = true
	if _, ok := h.engine.Opening(h); ok || h.engine.Validate(h, v) == nil {
		t.Error("while a folder is read")
	}
	h.slot.Busy = false
	e := h.opening(t)
	if err := h.engine.HandOver(h, e, v); err != nil {
		t.Fatal(err)
	}
	featuretest.ExpectKinds(t, e, "panel.closed")
	if h.engine.State != (State{session: 1}) || h.engine.listing.path != "" || h.engine.Report(h).Token != "" {
		t.Errorf("%+v", h.engine.State)
	}
	h.open(t, root)
	if h.engine.State.Session() != 2 {
		t.Error("the next window continues the session")
	}
}

func TestClosing(t *testing.T) {
	h, _ := shown(t)
	token := h.engine.token(h)
	h.ask(t, "enter", `"target":"beta"`)
	h.refuses(t, "filter", `"value":"","projectionToken":"`+token+`"`, "仓库浏览窗口已变化")
	e := h.ask(t, "close", "")
	if h.slot.Busy || h.engine.State.Open() || h.engine.listing.path != "" {
		t.Error("the reading or the window goes on")
	}
	featuretest.ExpectKinds(t, e, "repository.browse.changed")
	h.refuses(t, "refresh", "", "仓库浏览窗口已变化")
	if got := unavailable(h, feature.Question{}); got != "请先打开仓库浏览窗口" {
		t.Error(got)
	}
	h.Closes = true
	h.refuses(t, "refresh", "", "应用正在关闭")
}

func TestACommandNeedsTheWindowItWasPreparedFor(t *testing.T) {
	h, root := shown(t)
	v, err := h.commands().Prepare("repo.browse", request("filter", `"value":"a"`))
	if err != nil {
		t.Fatal(err)
	}
	e := h.commands().Start(t, "repo.browse", v)
	h.slot.Seq++
	if v.Apply(h, e) == nil || h.engine.State.query != "" {
		t.Error("applied to another window")
	}
	v, _ = h.commands().Prepare("repo.browse", request("filter", `"value":"a"`))
	e = h.commands().Start(t, "repo.browse", v)
	e.Kernel.Cancel("canceled", "")
	if v.Apply(h, e) == nil || h.engine.State.query != "" || h.engine.listing.path != root {
		t.Error("a canceled command goes on")
	}

	h, _ = editing(t, Location{})
	h.ask(t, "catalog", "")
	h.Finish(t)
	v, _ = h.commands().Prepare("repo.browse", request("choose", ""))
	e = h.commands().Start(t, "repo.browse", v)
	e.Kernel.Cancel("canceled", "")
	if v.Apply(h, e) == nil || h.catalog.filled != nil || !h.engine.State.Open() {
		t.Error("a canceled choice fills the draft")
	}
}

func editing(t *testing.T, at Location) (*fakeHost, string) {
	t.Helper()
	h, root := &fakeHost{}, tree(t)
	if at.Address.Path == "" {
		at.Address.Path = root
	}
	h.catalog = fakeCatalog{editing: true, draft: Draft{"new", "window", "token"}, location: at, profiles: map[string]repocatalog.ConnectionProfile{"p": {Host: "shared"}}}
	return h, root
}

func TestTheDraftDecidesWhereToLook(t *testing.T) {
	useFakeSSH(t)
	elsewhere := connectionform.Address{Host: "typed", Port: "23", Adapter: "ssh-native"}
	for _, tc := range []struct {
		name   string
		at     Location
		source string
		starts bool // where the draft says
	}{
		{"local", Location{}, "local", true},
		{"relative", Location{Address: connectionform.Address{Path: "relative"}}, "local", false},
		{"profile", Location{Remote: true, Connection: "p"}, "saved:p", true},
		{"no profile", Location{Remote: true, Connection: "gone"}, "local", false},
		{"typed", Location{Remote: true, Address: elsewhere}, "catalog-draft", true},
		{"typed, relative", Location{Remote: true, Address: connectionform.Address{Host: "typed", Port: "23", Path: "relative", Adapter: "ssh-native"}}, "catalog-draft", false},
		{"unfinished", Location{Remote: true, Address: connectionform.Address{Port: "x"}}, "local", false},
	} {
		h, root := editing(t, tc.at)
		t.Setenv("HOME", root+"/beta")
		if reason := unavailable(h, feature.Question{}); reason != "" {
			t.Error(tc.name, reason)
		}
		e := h.ask(t, "catalog", `"repository":"alias-new","projectionToken":"window"`)
		h.Finish(t)
		featuretest.ExpectKinds(t, e, "repository.browse.opened", "repository.browse.loaded", "repository.browse.visited")
		r := h.engine.Report(h)
		if r.Source != tc.source || r.Catalog != "new" || (r.Path == root) != tc.starts || r.Path != root && r.Path != root+"/beta" {
			t.Errorf("%s: %+v", tc.name, r)
		}
		if _, ok := h.engine.Opening(h); ok {
			t.Error(tc.name, "opens a repository instead")
		}
		if tc.source == "catalog-draft" {
			if s := h.engine.sources(h)[1]; s.id != tc.source || s.label != "自定义连接 · ssh://typed:23" {
				t.Error(s)
			}
			h.ask(t, "source", `"target":"local"`)
			h.Finish(t)
			if h.engine.sources(h)[1].id != tc.source || !h.engine.State.picking() {
				t.Error("another source forgets the draft")
			}
		}
	}
}

func TestADraftThatCannotTakeAFolder(t *testing.T) {
	h, root := editing(t, Location{})
	for name, change := range map[string]func(){
		"not edited":   func() { h.catalog.editing = false },
		"open":         func() { h.engine.State.open = true },
		"read":         func() { h.slot.Busy = true },
		"other dialog": func() { h.exporting = true },
	} {
		change()
		if v, err := h.commands().Prepare("repo.browse", request("catalog", "")); err == nil || err.Error() != "仓库配置当前不可编辑" {
			t.Error(name, v, err)
		}
		h.catalog.editing, h.engine.State.open, h.slot.Busy, h.exporting = true, false, false, false
	}
	h.refuses(t, "catalog", `"repository":"other"`, "仓库草稿已变化")
	h.refuses(t, "catalog", `"projectionToken":"old"`, "仓库草稿已变化")

	for name, change := range map[string]func(){
		"draft":  func() { h.catalog.draft.Token = "typed" },
		"closed": func() { h.catalog.editing = false },
		"open":   func() { h.engine.State.open = true },
	} {
		h.catalog.draft.Token, h.catalog.editing, h.engine.State.open = "token", true, false
		v, err := h.commands().Prepare("repo.browse", request("catalog", ""))
		if err != nil {
			t.Fatal(err)
		}
		e := h.commands().Start(t, "repo.browse", v)
		change()
		if v.Apply(h, e) == nil || h.Waiting() != 0 {
			t.Error(name, "changed meanwhile")
		}
	}
	h.catalog.draft.Token, h.catalog.editing, h.engine.State.open = "token", true, false
	h.ask(t, "catalog", "")
	h.Finish(t)
	h.catalog.draft.Token = "typed"
	if r := h.engine.Report(h); r.Ready || r.Target != "" || r.Path != root {
		t.Errorf("%+v", r)
	}
	h.refuses(t, "choose", "", "仓库草稿已变化")
	h.ask(t, "close", "")
	if h.catalog.filled != nil {
		t.Error("closing fills the draft")
	}
}

func TestAChosenFolderFillsTheDraft(t *testing.T) {
	useFakeSSH(t)
	h, root := editing(t, Location{Remote: true, Connection: "p"})
	h.ask(t, "catalog", "")
	h.refuses(t, "choose", "", "请先打开目录")
	h.Finish(t)
	h.ask(t, "select", `"target":"beta"`)
	h.catalog.refuses = errors.New("draft refuses")
	h.refuses(t, "choose", "", "draft refuses")
	h.catalog.refuses = nil
	e := h.ask(t, "choose", "")
	featuretest.ExpectKinds(t, e, "catalog.draft.applied", "panel.closed")
	if c := h.catalog.filled; c == nil || c.Path != root+"/beta" || c.Connection != "p" || c.Server.Host != "shared" || h.engine.State.Open() || e.Kernel.Snapshot().Target.Path != "new" {
		t.Error(c)
	}

	h, root = editing(t, Location{})
	h.ask(t, "catalog", "")
	h.Finish(t)
	h.ask(t, "choose", "")
	if c := h.catalog.filled; c == nil || *c != (Choice{Path: root}) {
		t.Error("a folder of this computer", c)
	}
	h.catalog.same, h.catalog.filled = true, nil
	h.ask(t, "catalog", "")
	h.Finish(t)
	e = h.ask(t, "choose", "")
	if featuretest.ExpectKinds(t, e, "panel.closed"); h.engine.State.Open() || h.catalog.filled != nil {
		t.Error("a draft that already says so", h.catalog.filled)
	}
	h, _ = shown(t)
	h.refuses(t, "choose", "", "仓库草稿已变化")
}

func word(key string) string { return "<" + key + ">" }

func (h *fakeHost) draw() connectionview.Snapshot {
	return h.engine.Window(h, word, connectionview.Values{}, nil)
}

func field(t *testing.T, w connectionview.Snapshot, name string) connectionview.Field {
	t.Helper()
	for _, f := range w.Fields() {
		if f.Name == name {
			return f
		}
	}
	t.Fatal("no field " + name)
	return connectionview.Field{}
}

func TestWindow(t *testing.T) {
	h, root := shown(t)
	h.settings.servers = servers()
	w := h.draw()
	v := w.Values()
	if !v.Open || v.Busy || v.OpenDisabled || v.BrowserPicking || v.AddressPending || v.FilterActive || v.Error != "<>" || v.BrowserHint != "" || v.Scene != "repository-browser:run:1" || v.DraftToken != "browse:run:1:1" || v.RowsToken != v.DraftToken ||
		v.BrowserCount != "<3 个文件夹>" || v.BrowserTarget != root || v.BrowserPath != root || v.BrowserOrder != "<名称升序>" {
		t.Errorf("%+v", v)
	}
	var rows []string
	for _, r := range w.Rows() {
		rows = append(rows, r.ID+r.Kind)
	}
	if !slices.Equal(rows, []string{"..", "Alpha<文件夹>", "beta<文件夹>", "link<符号链接>"}) || w.Rows()[2].Modified != time.Unix(1600000000, 0).Local().Format("2006-01-02 15:04") {
		t.Error(w.Rows())
	}
	if f := field(t, w, "source"); f.Caption != "<本地>" || len(f.Choices) != 3 || f.Choices[1].Label != "ssh://alone" {
		t.Error(f)
	}
	if f := field(t, w, "history"); len(f.Choices) != 1 || !f.Choices[0].Disabled {
		t.Error(f)
	}
	if f := field(t, w, "address"); f.Value != root || f.InputKey != Inputs()[0] || f.Lifetime != v.Scene {
		t.Error(f)
	}
	if w.Text("打开仓库") != "<打开仓库>" {
		t.Error("labels")
	}

	h.ask(t, "filter", `"value":"l"`)
	h.ask(t, "address", `"value":"/x"`)
	if v := h.draw().Values(); v.BrowserCount != "<匹配 2 个文件夹>" || !v.FilterActive || !v.AddressPending || v.AddressInvalid || v.BrowserHint != "<仍在浏览> · "+root || !v.OpenDisabled {
		t.Errorf("%+v", v)
	}
	h.ask(t, "address", `"value":"x"`)
	if v := h.draw().Values(); !v.AddressInvalid || v.Error != "<仓库目录须为绝对路径>" || v.BrowserErrorDetail != v.Error {
		t.Errorf("%+v", v)
	}
	h.ask(t, "address", `"value":"/x"`)
	for message, want := range map[string]string{
		"open /x: no such file or directory": "<目录不存在>", "open /x: permission denied": "<没有权限读取目录>", "/x: not a directory": "<此路径不是目录>", "timeout": "<timeout>",
	} {
		h.slot.Err = message
		if v := h.draw().Values(); v.Error != want || v.BrowserErrorDetail != message {
			t.Error(message, v.Error, v.BrowserErrorDetail)
		}
	}
	h.engine.State.source = source{id: "saved:gone", server: connectionform.ServerOf(gitread.SSHConfig{Host: "gone"})}
	if f := field(t, h.draw(), "source"); f.Caption != "ssh://gone/" {
		t.Error("a profile that has been removed", f.Caption)
	}
}

func TestWindowBeforeTheFirstFolder(t *testing.T) {
	h, root := &fakeHost{}, tree(t)
	h.open(t, root)
	if v := h.draw().Values(); !v.Busy || !v.OpenDisabled || v.AddressPending || v.AddressInvalid || v.Error != "<>" || len(h.draw().Rows()) != 0 {
		t.Errorf("%+v", v)
	}
	h.ask(t, "address", `"value":"/x"`)
	if v := h.draw().Values(); !v.AddressPending || v.BrowserHint != "" {
		t.Errorf("%+v", v)
	}
	h.engine.listing = listing{path: "/"}
	if h.engine.State.contains(h.engine.listing, "..") || len(h.draw().Rows()) != 0 {
		t.Error("the root has a parent")
	}
}

func TestWindowForAChangedDraft(t *testing.T) {
	h, _ := editing(t, Location{})
	h.ask(t, "catalog", "")
	h.Finish(t)
	if v := h.draw().Values(); !v.BrowserPicking || v.OpenDisabled {
		t.Errorf("%+v", v)
	}
	h.catalog.editing = false
	v := h.draw().Values()
	if !v.OpenDisabled || v.Error != "<仓库草稿已变化，请重新浏览>" {
		t.Errorf("%+v", v)
	}
	if order, ok, err := h.engine.Order(h, h.draw(), connectionui.Action{Kind: connectionview.OpenBrowsedRepository, DraftToken: v.DraftToken}); ok || err != nil {
		t.Error("a disabled button", order, err)
	}
}

func TestControls(t *testing.T) {
	h, root := shown(t)
	action := func(kind connectionview.ActionKind, name, value string) connectionui.Action {
		v := h.draw().Values()
		return connectionui.Action{Kind: kind, Scene: v.Scene, DraftToken: v.DraftToken, Name: name, Value: value, Source: "button"}
	}
	enabled := true
	for _, tc := range []struct {
		action connectionui.Action
		want   Request
	}{
		{action(connectionview.BrowseFolder, "enter", "beta"), Request{Mode: "enter", Target: "beta"}},
		{action(connectionview.EditField, "address", "/x"), Request{Mode: "address", Value: "/x"}},
		{action(connectionview.EditField, "filter", "x"), Request{Mode: "filter", Value: "x"}},
		{action(connectionview.EditField, "source", "local"), Request{Mode: "source", Target: "local"}},
		{action(connectionview.EditField, "hidden", "true"), Request{Mode: "hidden", Enabled: &enabled}},
	} {
		order, ok, err := h.engine.Order(h, h.draw(), tc.action)
		tc.want.Token = h.engine.token(h)
		if got, _ := order.Arguments.(Request); err != nil || !ok || order.Command != "repo.browse" || cmdkernel.Key(got) != cmdkernel.Key(tc.want) {
			t.Error(tc.action, order, ok, err)
		}
	}
	for _, bad := range []connectionui.Action{action(connectionview.EditField, "other", ""), action(connectionview.CloseSSH, "", "")} {
		if _, _, err := h.engine.Order(h, h.draw(), bad); err == nil {
			t.Error(bad)
		}
	}
	open := action(connectionview.OpenBrowsedRepository, "", "")
	if order, ok, err := h.engine.Order(h, h.draw(), open); err != nil || !ok || order.Command != "repo.open" || order.Arguments.(Opening).Path != root {
		t.Error(order, ok, err)
	}
	frame := h.draw()
	for name, change := range map[string]func(){
		"selection": func() { h.engine.State.selected = "beta" },
		"session":   func() { h.engine.State.session++ },
		"closed":    func() { h.engine.State.open = false },
		"reading":   func() { h.slot.Busy = true },
	} {
		state, listing := h.engine.State, h.engine.listing
		change()
		if order, ok, err := h.engine.Order(h, frame, open); ok || err != nil {
			t.Error(name, order, err)
		}
		h.engine.State, h.engine.listing, h.slot.Busy = state, listing, false
	}
	h.engine.State.selected = ".."
	if _, ok, _ := h.engine.Order(h, h.draw(), open); ok {
		t.Error("a disabled button")
	}

	h, _ = editing(t, Location{})
	h.ask(t, "catalog", "")
	h.Finish(t)
	if order, ok, err := h.engine.Order(h, h.draw(), action(connectionview.OpenBrowsedRepository, "", "")); err != nil || !ok || order.Arguments.(Request).Mode != "choose" {
		t.Error(order, ok, err)
	}
}

// useFakeSSH puts an ssh on PATH that runs its command on this computer.
func useFakeSSH(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nfor last do :; done\nexec /bin/sh -c \"$last\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}
