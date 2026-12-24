package keyboard

import (
	"encoding/json"
	"errors"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
)

type fakeHost struct {
	featuretest.Host
	page    Page
	place   Place
	layout  Layout
	state   State
	showErr error
	effects []cmdkernel.Effect
	shows   int
	content string
}

func (h *fakeHost) Page() Page     { return h.page }
func (h *fakeHost) Place() Place   { return h.place }
func (h *fakeHost) State() State   { return h.state }
func (h *fakeHost) Layout() Layout { return h.layout }
func (h *fakeHost) Identity(target, key string) string {
	return target + " " + key + " " + h.content
}
func (h *fakeHost) Show(_ *cmdexec.Execution, l Layout, s State, effects []cmdkernel.Effect) error {
	h.shows++
	if h.showErr != nil {
		return h.showErr
	}
	h.layout, h.state, h.effects = l, s, effects
	return nil
}

func guard(page string) cmdkernel.Guard {
	return cmdkernel.Guard{Owner: cmdkernel.Owner{RepoIdentity: "repo", PageID: page}, SourceEpoch: 1, PageIncarnation: 1}
}

func host() (*fakeHost, featuretest.Commands[Host]) {
	h := &fakeHost{place: history(), page: Page{Front: true, Location: "/repo", Guard: guard("p")}, layout: Layout{Sidebar: true, SidebarVisible: true, Details: true, Files: true}, state: State{serial: 4, failure: "earlier"}}
	return h, featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func TestFocusIsAskedForInOneReceipt(t *testing.T) {
	h, commands := host()
	h.layout = Layout{DetailOnly: true}
	v, err := commands.Prepare("ui.focus", `{"target":"sidebar","repository":"repo","page":"p"}`)
	if err != nil {
		t.Fatal(err)
	}
	if h.state.Serial() != 4 {
		t.Fatal("preparing asks already")
	}
	e := commands.Start(t, "ui.focus", v)
	if err := v.Apply(h, e); err != nil {
		t.Fatal(err)
	}
	if h.state != (State{serial: 5, waiting: Request{Target: "sidebar", Key: "repo/repo/list", Identity: "sidebar repo/repo/list "}}) || h.layout != (Layout{Sidebar: true, SidebarVisible: true}) {
		t.Fatalf("%+v %+v", h.state, h.layout)
	}
	raw, err := json.Marshal([]any{e.Result.Target, h.effects})
	if err != nil {
		t.Fatal(err)
	}
	const plain = `"onlyFile":false,"follow":false,"regexp":false,"kind":"focus-request",`
	const rest = `"wrap":false,"sourceWrap":false,"whitespace":false,"target":0}`
	const owner = `"selectionCount":0,"owner":{"repository":"repo","pageId":"p"}}`
	after := `{"presentation":{"requestSerial":5,` + plain + `"field":"repo/repo/list","value":"sidebar","visible":true,"detailsVisible":false,"filesVisible":false,"focused":false,` + rest
	want := `[` + after + `,"lifecycle":{"operation":"ui.focus","phase":"requested","location":"/repo","referenceCount":0,"worktreeCount":0,"stashCount":0},` + owner +
		`,[{"kind":"focus.requested","before":{"presentation":{"requestSerial":4,` + plain + `"visible":false,"detailsVisible":false,"filesVisible":false,"focused":true,` + rest + `,` + owner + `,"after":` + after + `,` + owner + `}]]`
	if string(raw) != want {
		t.Fatalf("got  %s\nwant %s", raw, want)
	}
	if e.Kernel.Guard.Owner != guard("p").Owner {
		t.Error("begun without the page", e.Kernel.Guard)
	}
}

func TestLayoutThatShowsATarget(t *testing.T) {
	hidden := Layout{DetailOnly: true}
	kept := Layout{Sidebar: true, DetailOnly: true}
	for _, tc := range []struct {
		target       string
		hidden, kept Layout
	}{
		{"sidebar", Layout{Sidebar: true, SidebarVisible: true}, Layout{Sidebar: true, SidebarVisible: true}},
		{"sidebar-filter", Layout{Sidebar: true, SidebarVisible: true}, Layout{Sidebar: true, SidebarVisible: true}},
		{"history", Layout{}, Layout{Sidebar: true, SidebarVisible: true}},
		{"history-search", Layout{}, Layout{Sidebar: true, SidebarVisible: true}},
		{"files", Layout{DetailOnly: true, Details: true, Files: true}, Layout{Sidebar: true, DetailOnly: true, Details: true, Files: true}},
		{"file-filter", Layout{DetailOnly: true, Details: true, Files: true}, Layout{Sidebar: true, DetailOnly: true, Details: true, Files: true}},
		{"content", Layout{DetailOnly: true, Details: true}, Layout{Sidebar: true, DetailOnly: true, Details: true}},
		{"blame", hidden, kept},
		{"search-results", hidden, kept},
	} {
		if got := hidden.revealing(tc.target); got != tc.hidden {
			t.Errorf("%s: %+v", tc.target, got)
		}
		if got := kept.revealing(tc.target); got != tc.kept {
			t.Errorf("%s with a sidebar: %+v", tc.target, got)
		}
	}
}

func TestFocusIsRefused(t *testing.T) {
	for reason, change := range map[string]func(*fakeHost){
		"请先关闭当前面板":     func(h *fakeHost) { h.place.Covered, h.page.Front = true, false },
		"仓库暂不可用，请重试":   func(h *fakeHost) { h.page.Unavailable, h.page.Front = true, false },
		"焦点目标不是当前可见页面": func(h *fakeHost) { h.page.Front, h.place.Commits = false, false },
		"当前页面没有历史列表":   func(h *fakeHost) { h.place.Commits = false },
	} {
		h, commands := host()
		change(h)
		if _, err := commands.Prepare("ui.focus", `{"target":"history"}`); err == nil || err.Error() != reason {
			t.Errorf("%v, want %s", err, reason)
		}
	}
}

func TestPreparedFocusNeedsTheSameTarget(t *testing.T) {
	for name, change := range map[string]func(*fakeHost, *cmdexec.Execution){
		"closing":       func(h *fakeHost, _ *cmdexec.Execution) { h.Closes = true },
		"canceled":      func(_ *fakeHost, e *cmdexec.Execution) { e.Kernel.Cancel("canceled", "test") },
		"background":    func(h *fakeHost, _ *cmdexec.Execution) { h.page.Front = false },
		"closed page":   func(h *fakeHost, _ *cmdexec.Execution) { h.page.Guard = cmdkernel.Guard{} },
		"other content": func(h *fakeHost, _ *cmdexec.Execution) { h.content = "other" },
		"other key":     func(h *fakeHost, _ *cmdexec.Execution) { h.place.Text = Source },
		"no target":     func(h *fakeHost, _ *cmdexec.Execution) { h.place.Text = "" },
	} {
		h, commands := host()
		v, err := commands.Prepare("ui.focus", `{"target":"content"}`)
		if err != nil {
			t.Fatal(err)
		}
		e := commands.Start(t, "ui.focus", v)
		change(h, e)
		if err := v.Apply(h, e); !errors.Is(err, errMoved) || h.shows != 0 {
			t.Errorf("%s: %v %d", name, err, h.shows)
		}
	}
	h, commands := host()
	h.showErr = errors.New("disk full")
	v, _ := commands.Prepare("ui.focus", `{"target":"content"}`)
	if err := v.Apply(h, commands.Start(t, "ui.focus", v)); err != h.showErr {
		t.Error(err)
	}
}

// A page that waits for another working tree has no owner to name yet.
func TestFocusOnAPageThatReopens(t *testing.T) {
	h, commands := host()
	h.page.Reopening = true
	v, err := commands.Prepare("ui.focus", `{"target":"sidebar"}`)
	if err != nil {
		t.Fatal(err)
	}
	e := commands.Start(t, "ui.focus", v)
	if e.Result.Target.Owner != (cmdkernel.Owner{}) {
		t.Error(e.Result.Target.Owner)
	}
	if err := v.Apply(h, e); !errors.Is(err, errMoved) {
		t.Error(err)
	}
}

func TestDefinition(t *testing.T) {
	d := Feature().Commands[0].Definition()
	if Feature().Name != "keyboard" || d.Action != "focus" || d.Needs != feature.NeedsPage || !d.ApplicationControl || d.Async || len(d.Parameters[0].Enum) != 11 || !d.Parameters[2].Required {
		t.Errorf("%+v", d)
	}
}
