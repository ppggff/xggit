package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
)

func TestCommandExecutionObservationIncludesPublicTargetInputs(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	for _, kind := range []string{"history", "exact", "search", "diff"} {
		a := stateScaleFixture(kind, 5)
		a.commands.definitions = commandObservationFixture().commands.definitions
		a.commands.panel.State = a.commands.panel.WithForm("commands.open", a.commands.panel.Values())
		a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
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
	a.commands.panel.State, _ = a.commands.panel.WithResult([]byte("output only"))
	if before := a.commandPanelProjectionToken(); before != key {
		t.Fatal("panel output retargeted execute")
	}
}

func TestCommandExecutionGestureRejectsPageChanges(t *testing.T) {
	for _, change := range []string{"stable", "background", "activate"} {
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
			auxiliaryRun(t, a, "commands.open", cmdexec.Args{Target: "commands.library.open"})
			tt := ui.NewTester(a.commandPanelView, 1000, 700)
			bounds, ok := tt.Find("执行命令")
			if !ok || a.commands.library.Open() {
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
				readRun(t, a, wait, "page.activate", cmdexec.Args{Page: other.id})
			}
			roots := len(a.commands.order)
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			settleKeyboard(tt)
			if change == "stable" {
				if !a.commands.library.Open() || len(a.commands.order) != roots+1 {
					t.Fatal("stable execute lost", len(a.commands.order)-roots, a.error)
				}
			} else if a.commands.library.Open() || len(a.commands.order) != roots {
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
	readRun(t, a, wait, "workspace.open", cmdexec.Args{})
	w := a.current().current()
	if result := wait(collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "toggle"})); result.Status != "completed" {
		t.Fatal(result.Error)
	}
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
	full := a.UIState()
	got := a.observeState(observeForPanel).State
	for ri, repo := range full.Repositories {
		for pi, page := range repo.Pages {
			if page.ID != w.id {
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
