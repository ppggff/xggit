package app

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/commandview"
	"xggit/internal/feature/external"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func (a *App) commandPanelProjectionToken() string {
	seen := a.commandPanelObservation()
	return seen.panel.Gesture(commandview.Execute)
}

func TestCommandExecutionObservationIncludesPublicTargetInputs(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	for _, kind := range []string{"history", "exact", "search", "diff"} {
		a := stateScaleFixture(kind, 5)
		a.commandBook = commandObservationFixture().commandBook
		a.commandPanel.State = a.commandPanel.WithForm("commands.open", a.commandPanel.Values())
		a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
		s := a.current()
		background := newPage(s.repo, "other", "history")
		{
			nextQuery := background.timeline.Query()
			nextQuery.Tips = []string{"main"}
			background.timeline = background.timeline.WithQuery(nextQuery)
		}
		{
			nextQuery := background.timeline.Query()
			nextQuery.Exact = []string{}
			background.timeline = background.timeline.WithQuery(nextQuery)
		}
		s.pages.Append(background)
		for _, language := range []string{"en", "zh-Hans"} {
			a.prefs.Language = language
			full := a.UIState()
			got := a.observeState(observeForPanel)
			if len(full.Commands) == 0 || len(got.Builtins) != commandObservationCount() {
				t.Fatal("empty builtin catalog")
			}
			for i, cmd := range full.Commands[:len(got.Builtins)] {
				if got.Builtins[i] != [4]string{cmd.ID, cmd.Title, cmd.Definition.Kind, cmd.Disabled} {
					t.Fatal("lost dynamic command fields", i)
				}
			}
			full.Commands = full.Commands[len(got.Builtins):]
			var keys []pageCollections
			for ri := range full.Repositories {
				for pi := range full.Repositories[ri].Pages {
					p := &full.Repositories[ri].Pages[pi]
					keys = append(keys, pageCollections{Query: cmdkernel.Key(p.Applied), Selected: cmdkernel.Key(p.Selected)})
					p.Applied = gitread.Query{}
					p.Selected = nil
				}
			}
			if !reflect.DeepEqual(keys, got.Collections) || !reflect.DeepEqual(full, got.State) || full.Token != a.uiStateToken() {
				t.Fatal("target inputs differ from public state", kind, language)
			}
		}
	}
}

func TestCommandExecutionContextTracksUnfocusedPagesAndSelection(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := stateScaleFixture("exact", 300)
	p := a.current().current()
	other := newPage(p.repo, "background", "history")
	{
		nextQuery := other.timeline.Query()
		nextQuery.Exact = []string{"one", "two"}
		other.timeline = other.timeline.WithQuery(nextQuery)
	}
	a.current().pages.Append(other)
	key := a.commandPanelProjectionToken()
	assertChanged := func(name string) {
		t.Helper()
		next := a.commandPanelProjectionToken()
		if key == next || next != a.commandPanelProjectionToken() {
			t.Fatal("missed target change or unstable context", name)
		}
		key = next
	}
	{
		nextQuery := other.timeline.Query()
		nextQuery.Exact[1] = "different"
		other.timeline = other.timeline.WithQuery(nextQuery)
	}
	assertChanged("background query tail")
	{
		nextQuery := p.timeline.Query()
		nextQuery.Exact[299] = "new"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	assertChanged("active query tail")
	p.timeline = p.timeline.Removing(p.timeline.ID(7))
	p.timeline = p.timeline.Adding("replacement")
	assertChanged("same-sized selection")
	{
		nextQuery := other.timeline.Query()
		nextQuery.Exact = nil
		other.timeline = other.timeline.WithQuery(nextQuery)
	}
	assertChanged("nil query")
	{
		nextQuery := other.timeline.Query()
		nextQuery.Exact = []string{}
		other.timeline = other.timeline.WithQuery(nextQuery)
	}
	assertChanged("empty query")
	a.prefs.Language = "en"
	assertChanged("language")
	a.commandPanel.State, _ = a.commandPanel.WithResult([]byte("output only"))
	if before := a.commandPanelProjectionToken(); before != key {
		t.Fatal("panel output retargeted execute")
	}
}

func TestCommandExecutionGestureRejectsPageChanges(t *testing.T) {
	for _, change := range []string{"stable", "background", "activate", "leave-and-return"} {
		t.Run(change, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			other := newPage(p.repo, "other", "history")
			other.timeline = other.timeline.WithCommits(p.timeline.Commits())
			{
				nextQuery := other.timeline.Query()
				nextQuery.Exact = []string{"one", "two"}
				other.timeline = other.timeline.WithQuery(nextQuery)
			}
			s.pages.Append(other)
			s.pages.Select(p)
			auxiliaryRun(t, a, "commands.open", formExample{Target: "commands.library.open"})
			tt := ui.NewTester(a.commandPanelView, 1000, 700)
			bounds, ok := tt.Find("执行命令")
			if !ok || a.commandLibrary.Open() {
				t.Fatal("execution fixture")
			}
			tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			switch change {
			case "background":
				{
					nextQuery := other.timeline.Query()
					nextQuery.Exact[1] = "changed"
					other.timeline = other.timeline.WithQuery(nextQuery)
				}
			case "activate":
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: other.ID()})
			case "leave-and-return":
				// With no intervening frame the public page and query can
				// look identical. The selection lifetime must still change.
				s.pages.Select(other)
				s.pages.Select(p)
			}
			roots := a.commands.Len()
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			settleKeyboard(tt)
			if change == "stable" {
				if !a.commandLibrary.Open() || a.commands.Len() != roots+1 {
					t.Fatal("stable execute lost", a.commands.Len()-roots, a.error)
				}
			} else if a.commandLibrary.Open() || a.commands.Len() != roots {
				t.Fatal("stale gesture retargeted", change)
			}
		})
	}
}

func TestCommandExecutionObservationIncludesWorkingDetails(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("line\n"), 0600); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	w := a.current().current()
	if result := wait(collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "toggle"})); result.Status != "completed" {
		t.Fatal(result.Error)
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	full := a.UIState()
	got := a.observeState(observeForPanel).State
	for ri, repo := range full.Repositories {
		for pi, page := range repo.Pages {
			if page.ID != w.ID() {
				continue
			}
			observed := got.Repositories[ri].Pages[pi]
			if len(page.CopyTargets) == 0 || page.WorkingComments == nil || page.WorkingComments.Locations == nil || !reflect.DeepEqual(page.CopyTargets, observed.CopyTargets) || !reflect.DeepEqual(page.WorkingComments, observed.WorkingComments) || !reflect.DeepEqual(repo.Freshness, got.Repositories[ri].Freshness) {
				t.Fatal("pending execute lost working details", len(page.CopyTargets), page.WorkingComments)
			}
			return
		}
	}
	t.Fatal("working page missing")
}

// A native menu opens in one frame and delivers its choice in another.
// Cross those frames with each phase of a repository check. The public
// status must still change, even when the command target stays the same.
func TestCommandMenuSurvivesRepositoryCheckProgress(t *testing.T) {
	a, s, _, _ := keyboardFixture(t)
	openTestPanel(t, a, "commands.open", formExample{Target: "ui.state"})
	menu := ui.NewTester(a.commandPanelView, 1100, 760)
	now := time.Unix(1400000000, 0)
	choose := func(id string, update func()) {
		t.Helper()
		spec, ok := a.formDefinition(id)
		if !ok || a.commandPanel.ID() == id {
			t.Fatal("invalid command selection fixture", id)
		}
		if err := menu.Click("选择命令"); err != nil {
			t.Fatal(err)
		}
		before, key := a.UIState(), a.commandPanelProjectionToken()
		count := a.commands.Len()
		update()
		same := key == a.commandPanelProjectionToken()
		after := a.UIState()
		if before.Token != after.Token || before.Repositories[0].Freshness == after.Repositories[0].Freshness {
			t.Fatal("check progress must be visible without changing the model revision", id)
		}
		if err := menu.ChooseMenuItem(spec.Title + " · " + id); err != nil {
			t.Fatal(err)
		}
		menu.Frame()
		if !same || !a.commandPanel.Open() || a.commandPanel.ID() != id || a.commands.Len() != count+1 {
			t.Errorf("check progress interrupted %s: stable=%v selected=%s commands=%d", id, same, a.commandPanel.ID(), a.commands.Len()-count)
		}
	}
	choose("panel.close", func() { s.externalJob.Busy = true })
	choose("interface.zoom", func() {
		s.externalJob.Busy = false
		s.external, _ = s.external.Observed(now, s.external.Check(s.repo, false, "", false), external.Found{}, nil, nil)
	})
	choose("history.find", func() { s.external = s.external.CheckAt(now.Add(time.Minute)) })
}

// Keep the selection bound to its original target. Changing the actual
// data or authorization while the menu is up must not select a new form.
func TestCommandMenuRejectsChangedTargets(t *testing.T) {
	a, s, p, _ := keyboardFixture(t)
	p.installPageState(p.WithPreview(1))
	openTestPanel(t, a, "commands.open", formExample{Target: "interface.zoom"})
	menu := ui.NewTester(a.commandPanelView, 1100, 760)
	spec, _ := a.formDefinition("panel.close")
	reject := func(name string, change func()) {
		t.Helper()
		if err := menu.Click("选择命令"); err != nil {
			t.Fatal(name, err)
		}
		key, count := a.commandPanelProjectionToken(), a.commands.Len()
		change()
		if key == a.commandPanelProjectionToken() {
			t.Fatal(name, "command target did not change")
		}
		if err := menu.ChooseMenuItem(spec.Title + " · panel.close"); err != nil {
			t.Fatal(name, err)
		}
		menu.Frame()
		if a.commandPanel.ID() != "interface.zoom" || a.commands.Len() != count {
			t.Fatal(name, "stale selection was applied")
		}
	}
	reject("content permission", func() { a.prefs.AutomationContentRead = !a.prefs.AutomationContentRead })
	reject("same-sized replacement", func() {
		setBodySourceFixture(p, textCode("test.go", []byte("package test\n")))
		installFileBodyFixture(p)
	})
	reject("selection", func() { p.timeline = p.timeline.Adding("new") })
	reject("pending refresh", func() { p.refreshPending = true })
	reject("changed contents", func() { p.externalDirty = true })
	reject("failed check", func() { s.external = s.external.Failed(time.Unix(1400000000, 0), time.Minute, errors.New("offline")) })
	reject("window paused", func() { a.externalWindow = a.externalWindow.WithForeground(false) })
	reject("page instance", func() { p.commandInstance++ })
	reject("repository source", func() { s.commandEpoch++ })
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	s.pages.Select(p)
	menu.Frame()
	reject("leave and return", func() { s.pages.Select(other); s.pages.Select(p) })
}
