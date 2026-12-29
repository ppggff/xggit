package activity

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature"
	"xggit/internal/pagekind"

	"github.com/egoist/mygo/ui"

	"xggit/internal/activityui"
	"xggit/internal/activityview"
	"xggit/internal/cmdexec"
	"xggit/internal/featuretest"
)

type fakeHost struct {
	featuretest.Host
	engine        Engine
	tasks         []Task
	recents       []Recent
	offered, busy bool
	still         bool
	front         string
	raised        int
	refuses       error
}

func (h *fakeHost) Activity() *Engine              { return &h.engine }
func (h *fakeHost) Tasks() []Task                  { return h.tasks }
func (h *fakeHost) Recents() []Recent              { return h.recents }
func (h *fakeHost) Updating() (offered, busy bool) { return h.offered, h.busy }
func (h *fakeHost) Animated() bool                 { return !h.still }
func (h *fakeHost) Front() string                  { return h.front }
func (h *fakeHost) Raise(*cmdexec.Execution) error { h.raised++; return h.refuses }
func (h *fakeHost) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func (h *fakeHost) panel() Panel {
	return h.engine.Panel(h, Frame{Text: h.Text, Recents: h.recents, Icon: func(string) (*ui.SVG, ui.Color, ui.Color) { return nil, ui.Hex("#000001"), ui.Hex("#000002") }}, Jobs(h))
}

func TestSavedActivityOpensWithoutAUse(t *testing.T) {
	raw, err := json.Marshal(State{open: true}.Save())
	if err != nil || string(raw) != `{"Activity":true}` {
		t.Error(string(raw), err)
	}
	s := State{session: 4}.Restored(SavedPanel{Activity: true})
	if !s.Open() || s.Session() != 4 {
		t.Error("restored", s)
	}
	if s = Restore(SavedPanel{}); s != (State{}) {
		t.Error("restored a closed one", s)
	}
}

func TestPanelIsOpenedAndClosed(t *testing.T) {
	h := &fakeHost{}
	e := h.commands().Run(t, panelCommand, `{"visible":true}`)
	featuretest.ExpectKinds(t, e, "panel.changed")
	if s := h.engine.State; !s.Open() || s.Session() != 1 || h.raised != 1 {
		t.Error("opened", s, h.raised)
	}
	// Asking again changes nothing, but it still brings the panel up.
	featuretest.ExpectKinds(t, h.commands().Run(t, panelCommand, `{"visible":true}`))
	if s := h.engine.State; s.Session() != 1 || h.raised != 2 {
		t.Error("opened again", s, h.raised)
	}
	featuretest.ExpectKinds(t, h.commands().Run(t, panelCommand, `{"visible":false}`), "panel.changed")
	if s := h.engine.State; s.Open() || s.Session() != 2 || h.raised != 2 {
		t.Error("closed", s, h.raised)
	}
	h.commands().Refuses(t, panelCommand, `{}`, "请指定显示状态")
	v := State{open: true, session: 3}.PanelSummary()
	if v.Panel != "activity" || !v.Visible || v.Session != 3 {
		t.Error(v)
	}
}

func TestPanelCommandBelongsToItsPanel(t *testing.T) {
	for name, change := range map[string]func(*fakeHost){
		"quit":    func(h *fakeHost) { h.Closes = true },
		"another": func(h *fakeHost) { h.engine.State = h.engine.State.WithOpen(false, 9) },
	} {
		h := &fakeHost{}
		v, err := h.commands().Prepare(panelCommand, `{"visible":true}`)
		if err != nil {
			t.Fatal(err)
		}
		e := h.commands().Start(t, panelCommand, v)
		change(h)
		if v.Apply(h, e) == nil || h.engine.State.Open() || h.raised != 0 {
			t.Error("accepted", name)
		}
	}
	h := &fakeHost{refuses: errors.New("refused")}
	v, _ := h.commands().Prepare(panelCommand, `{"visible":true}`)
	if err := v.Apply(h, h.commands().Start(t, panelCommand, v)); !errors.Is(err, h.refuses) || !h.engine.State.Open() {
		t.Error("the failure to raise it is lost", err)
	}
}

func TestTasksAreNamedForTheUser(t *testing.T) {
	stop := &Request{ID: "page.cancel"}
	h := &fakeHost{tasks: []Task{
		{Identity: "1", Name: "history", Owner: "p", Context: "xggit · main", Generation: 5, Cancel: stop},
		{Identity: "2", Name: "logs"},
		{Identity: "3", Name: "search-context"},
		{Identity: "4", Name: "history-enrich", Title: "3 / 5", Icon: "refresh", Action: "retry"},
		{Identity: "5", Name: "page-location"},
	}}
	got := Jobs(h)
	want := []Job{
		{Identity: "1", Name: "history", Title: "读取历史", Icon: "branch", Owner: "p", Context: "xggit · main", Generation: 5, Cancel: stop},
		{Identity: "3", Name: "search-result", Title: "读取搜索结果", Icon: "search"},
		{Identity: "4", Name: "history-enrich", Title: "3 / 5", Icon: "refresh", Action: "retry"},
		{Identity: "5", Name: "page-location", Title: "定位提交", Icon: "recent"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
	for name, icon := range icons {
		if Icon(name) != icon {
			t.Error("icon", name)
		}
	}
}

type component struct{ metrics activityui.Metrics }

func (c component) Metrics() activityui.Metrics { return c.metrics }

func TestSummarySaysWhatIsGoingOn(t *testing.T) {
	h := &fakeHost{}
	raw, err := json.Marshal(h.engine.Summary(h))
	if want := `{"nameVisible":false,"width":0,"open":false,"animationEnabled":true,"mode":"idle","updateAvailable":false,"jobs":[],"recent":[]}`; err != nil || string(raw) != want {
		t.Error(string(raw), err)
	}
	h.engine.Mount(component{activityui.Metrics{NameVisible: true, Width: 80, Phase: 3}})
	h.offered, h.still, h.engine.State.open = true, true, true
	h.recents = []Recent{{ID: "r"}}
	v := h.engine.Summary(h)
	if !v.NameVisible || v.Width != 80 || !v.Open || v.AnimationEnabled || v.Mode != "idle" || !v.UpdateAvailable || len(v.Recent) != 1 {
		t.Error(v)
	}
	v.Recent[0].ID = "changed"
	if h.recents[0].ID != "r" {
		t.Error("the summary shares the list")
	}
	h.busy = true
	if v = h.engine.Summary(h); v.Mode != "tasks" {
		t.Error("an update is no work", v)
	}
	h.busy, h.tasks = false, []Task{{Name: "history"}}
	if v = h.engine.Summary(h); v.Mode != "tasks" {
		t.Error("a task is no work", v)
	}
	h.tasks[0].Name = "logs"
	if v = h.engine.Summary(h); v.Mode != "idle" {
		t.Error("counts a task that is not listed", v)
	}
}

func shown() *fakeHost {
	return &fakeHost{front: "repo",
		tasks:   []Task{{Identity: "job", Name: "history", Context: "xggit", Cancel: &Request{ID: "page.cancel", Arguments: json.RawMessage(`{"page":"p"}`)}}, {Identity: "fixed", Name: "file"}},
		recents: []Recent{{ID: "place", Title: "main", Icon: "branch", Command: "navigator.open", Arguments: feature.Destination{Target: "t"}}, {ID: "gone", Icon: "commit", Command: "navigator.open", Disabled: "why"}},
	}
}

func TestPanelShowsTasksAndPlaces(t *testing.T) {
	h := shown()
	h.engine.State.open = true
	m := h.panel().Model
	v := m.Values()
	if !v.Open || !v.Active || v.HasUpdate || !v.Motion {
		t.Error(v)
	}
	jobs, places := m.Jobs(), m.Recents()
	if len(jobs) != 2 || jobs[0] != (activityview.Job{Key: "job", Icon: "branch", Title: "读取历史", Context: "xggit", Cancel: true}) || jobs[1].Cancel {
		t.Error(jobs)
	}
	if len(places) != 2 || places[0].Title != "main" || places[1].Disabled != "why" {
		t.Error(places)
	}
	for name, color := range map[string]ui.Color{"branch": ui.Hex("#000001"), "commit": ui.Hex("#000001"), "file": ui.Hex("#000001"), "button:branch": ui.Hex("#000002"), "close": ui.Hex("#000001")} {
		if m.Icon(name).Color != color {
			t.Error("icon", name, m.Icon(name))
		}
	}
	for _, name := range []string{"diagnostics", "close", "check", "recent", "stop", "update", "update-arrow", "refresh"} {
		if m.Icon(name).Color != ui.Hex("#000001") || m.Icon("button:"+name).Color != ui.Hex("#000002") {
			t.Error("no picture of", name)
		}
	}
	h.tasks = nil
	if h.panel().Model.Values().Active {
		t.Error("works without a task")
	}
	h.busy = true
	if !h.panel().Model.Values().Active {
		t.Error("an update does not count as work")
	}
	// Each panel has an identity of its own, so that no control outlives it.
	h = shown()
	seen := map[string]bool{h.panel().Model.Values().Identity: true}
	for name, change := range map[string]func(){"open": func() { h.engine.State.open = true }, "session": func() { h.engine.State.session++ }, "front": func() { h.front = "other" }} {
		change()
		identity := h.panel().Model.Values().Identity
		if seen[identity] {
			t.Error("the same identity with another", name)
		}
		seen[identity] = true
	}
}

func TestControlsOfThePanelResolveToCommands(t *testing.T) {
	h := shown()
	p := h.panel()
	// What the panel offers stays what it was when it was drawn.
	h.tasks[0].Cancel.Arguments[0] = '['
	for _, tc := range []struct {
		used      activityui.Action
		command   string
		arguments string
		recent    string
	}{
		{activityui.Action{Kind: activityui.PanelVisibility, Visible: true}, panelCommand, `{"visible":true}`, ""},
		{activityui.Action{Kind: activityui.PanelVisibility}, panelCommand, `{"visible":false}`, ""},
		{activityui.Action{Kind: activityui.OpenDiagnostics}, "diagnostics.open", `{}`, ""},
		{activityui.Action{Kind: activityui.ActivateUpdate}, "app.updates", `{}`, ""},
		{activityui.Action{Kind: activityui.CancelJob, Key: "job"}, "page.cancel", `{"page":"p"}`, ""},
		{activityui.Action{Kind: activityui.OpenRecent, Key: "place"}, "navigator.open", string(cmdexec.EncodeArgs(feature.Destination{Target: "t"})), "place"},
	} {
		got, err := h.engine.Resolve(h, p, tc.used)
		if err != nil || got.Command != tc.command || string(got.Arguments) != tc.arguments || got.Recent != tc.recent {
			t.Error(tc.command, got.Command, string(got.Arguments), got.Recent, err)
		}
	}
	for _, tc := range []struct {
		used   activityui.Action
		reason string
	}{
		{activityui.Action{Kind: activityui.CancelJob, Key: "fixed"}, "活动任务已变化"},
		{activityui.Action{Kind: activityui.CancelJob, Key: "other"}, "活动任务已变化"},
		{activityui.Action{Kind: activityui.OpenRecent, Key: "gone"}, "最近浏览目标已变化"},
		{activityui.Action{Kind: activityui.OpenRecent, Key: "other"}, "最近浏览目标已变化"},
		{activityui.Action{}, "未知活动面板语义事件"},
	} {
		if _, err := h.engine.Resolve(h, p, tc.used); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Error(tc.used, err)
		}
	}
	h.tasks = h.tasks[1:]
	if _, err := h.engine.Resolve(h, p, activityui.Action{Kind: activityui.CancelJob, Key: "job"}); err == nil {
		t.Error("canceled a task that has ended")
	}
}

func TestControlsBelongToTheDrawnPanel(t *testing.T) {
	for name, change := range map[string]func(*fakeHost, *Panel){
		"quit":    func(h *fakeHost, _ *Panel) { h.Closes = true },
		"run":     func(_ *fakeHost, p *Panel) { p.run = "older" },
		"open":    func(h *fakeHost, _ *Panel) { h.engine.State.open = true },
		"session": func(h *fakeHost, _ *Panel) { h.engine.State.session++ },
		"front":   func(h *fakeHost, _ *Panel) { h.front = "other" },
	} {
		h := shown()
		p := h.panel()
		change(h, &p)
		if _, err := h.engine.Resolve(h, p, activityui.Action{Kind: activityui.OpenDiagnostics}); err == nil || err.Error() != "活动面板目标已变化，请重新选择" {
			t.Error(name, err)
		}
	}
}

func TestTasksNameTheFileOnceAndPreserveTheRequest(t *testing.T) {
	task := Task{Name: "file", Owner: "repo", Context: "project"}
	file := func() FileTask { return FileTask{Current: "main.go", Status: "running", Requested: "obsolete.go"} }
	got := task.OnPage("id", "files", file)
	if got.Owner != "id" || got.Context != "project · files · main.go" || task.Owner != "repo" || (Task{Name: "file"}).OnPage("id", "main.go", file).Context != "main.go" {
		t.Fatal(got)
	}
	got = task.OnPage("id", "files", func() FileTask { return FileTask{Current: "old", Status: "accepted", Requested: "new"} })
	if got.Context != "project · files · new" || (Task{Name: "detail"}).OnPage("id", "detail", nil).Context != "detail" {
		t.Fatal(got)
	}
	yes := func() bool { return true }
	no := func() bool { return false }
	if ShowEnrichment("", nil, nil) || ShowEnrichment("label", no, nil) || ShowEnrichment("label", yes, yes) || !ShowEnrichment("label", yes, no) {
		t.Fatal("wrong activity readiness")
	}
	cancel := &Request{ID: "cancel"}
	bg := Enrichment("id", 7, "mode", "one", "page", "issue", "label", "action", cancel)
	if bg.Identity == "" || bg.Owner != "id" || bg.Generation != 7 || bg.Context != "one · page issue" || bg.Cancel != cancel || bg.Title != "label" || bg.Name != "history-enrich" || bg.Identity == Enrichment("id", 8, "mode", "one", "page", "issue", "label", "action", cancel).Identity {
		t.Fatal(bg)
	}
}

func TestPageTitleResolvesOnlyWorkingScope(t *testing.T) {
	if title := PageTitle(pagekind.Working, "raw", func() string { return "translated" }); title != "translated" {
		t.Fatal(title)
	}
	if title := PageTitle(pagekind.Artifact, "raw", nil); title != "raw" {
		t.Fatal(title)
	}
}
