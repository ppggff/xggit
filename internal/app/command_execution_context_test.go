package app

import (
	"encoding/json"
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
	// The command explicitly addresses the other page. Both this subject
	// and the foreground that supplied the gesture must still match.
	a.commandPanel.State = a.commandPanel.WithForm("files.filter", map[string]string{"page": other.ID()})
	before := a.commandPanelObservation().panel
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
	if now := a.commandPanelObservation().panel; now.ChoiceToken != before.ChoiceToken || now.Token == before.Token {
		t.Fatal("the addressed page should guard this form while allowing a different command to be chosen")
	}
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

func TestCommandPageDependenciesUseLiveInputsAndOnlyTheirOwnJobs(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := stateScaleFixture("history", 1)
	s := a.current()
	front := s.current()
	other := newPage(s.repo, "other", "history")
	s.pages.Append(other)
	s.pages.Select(front)
	schema := json.RawMessage(`{
		"id":"user.bound","version":1,"revision":1,"name":"bound","kind":"composite",
		"parameters":[{"name":"tab","required":true,"type":"string"}],
		"steps":[
			{"id":"apply","command":"files.filter","version":1,"arguments":{"query":"picked"},"bindings":[{"source":"input","input":"tab","argument":"page"}]},
			{"id":"again","command":"files.filter","version":1,"arguments":{"query":"next"},"bindings":[{"source":"input","input":"tab","argument":"page"}]}
		]
	}`)
	// A missing user command must not inherit a builtin's availability.
	// Installing its definition must change both direct and catalog answers.
	summary := commandSummary{ID: "user.bound"}
	if a.summaryDisabled(summary, commandInput{}) == "" {
		t.Fatal("uninstalled command was offered")
	}
	a.commandBook.Book = a.commandBook.Load([]json.RawMessage{schema}, "scope", commandSchemas())
	if _, reason, ok := a.commandObservationSpecs().Find(summary.ID); !ok || reason != "" || a.summaryDisabled(summary, commandInput{}) != reason {
		t.Fatalf("installed command availability differs: found %t, reason %q", ok, reason)
	}
	a.commandPanel.State = a.commandPanel.WithForm("user.bound", map[string]string{"tab": other.ID()})
	initial := a.commandPanelObservation().panel
	other.timeline = other.timeline.WithQuery(gitread.Query{Exact: []string{"one"}})
	updated := a.commandPanelObservation().panel
	if initial.ChoiceToken != updated.ChoiceToken || initial.Token == updated.Token || initial.ExecuteToken == updated.ExecuteToken {
		t.Fatal("bound form lost its page or also invalidated the command chooser")
	}
	a.commandPanel.State = a.commandPanel.WithForm("user.bound", map[string]string{"tab": front.ID()})
	prior := a.commandPanelObservation()
	other.timeline = other.timeline.WithQuery(gitread.Query{Exact: []string{"two"}})
	current := a.commandPanelObservation()
	if prior.revision == current.revision || prior.panel.ExecuteToken != current.panel.ExecuteToken {
		t.Fatal("changing an input must release the old page without weakening public revisions")
	}
	// Jobs have their own owners. A job on a named tab cannot invalidate
	// the chooser, and a job elsewhere cannot invalidate the bound form.
	scope := func(owner string) (string, []UIJobState) {
		o := a.observeState(observeForPanel)
		o.State.Jobs = []UIJobState{{Owner: front.ID()}, {Owner: owner}, {Name: "global"}}
		p := a.commandPanel.WithForm("user.bound", map[string]string{"tab": other.ID()})
		targets := a.operationTargets(p, &o.State, "", commandObservation{})
		if len(targets.pages) != 1 || targets.pages[0].ID != other.ID() {
			t.Fatal("two bindings to the same page must use a single observation")
		}
		return targets.scope(&o), o.State.Jobs
	}
	related, kept := scope(other.ID())
	unrelated, same := scope("unrelated")
	if related == "" || related == unrelated || len(kept) != 2 || kept[0].Owner != front.ID() || kept[1].Name != "global" || !reflect.DeepEqual(kept, same) {
		t.Fatal("jobs escaped their owner", kept, same)
	}
}

func TestCommandExecutionGestureRejectsPageChanges(t *testing.T) {
	for _, change := range []string{"stable", "background", "addressed", "addressed-changed", "activate", "leave-and-return"} {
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
			form := formExample{Target: "commands.library.open"}
			if change == "addressed" || change == "addressed-changed" {
				form = formExample{Target: "files.filter", Fields: []cmdexec.FormField{{Name: "page", Value: other.ID()}, {Name: "query", Value: "picked"}}}
			}
			auxiliaryRun(t, a, "commands.open", form)
			tt := ui.NewTester(a.commandPanelView, 1000, 700)
			bounds, ok := tt.Find("执行命令")
			if !ok || a.commandLibrary.Open() {
				t.Fatal("execution fixture")
			}
			tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			switch change {
			case "background", "addressed-changed":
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
			if change == "addressed" {
				if other.files.Options().Filter() != "picked" || p.files.Options().Filter() != "" || a.commands.Len() != roots+1 {
					t.Fatal("missed explicit background command")
				}
			} else if change == "stable" || change == "background" {
				if !a.commandLibrary.Open() || a.commands.Len() != roots+1 {
					t.Fatal("stable execute lost", a.commands.Len()-roots, a.error)
				}
			} else if a.commandLibrary.Open() || a.commands.Len() != roots || other.files.Options().Filter() != "" {
				t.Fatal("stale gesture retargeted", change)
			}
		})
	}
}

func TestCommandMenuAndExecuteIgnoreUnrelatedGitCompletion(t *testing.T) {
	a, home, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	readRun(t, a, wait, "file.history", tabExample{Path: "README.md"})
	file := a.current().current()
	if file == home {
		t.Fatal("missing second tab")
	}
	q := fileSelectionQueue(a)
	wait = func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
	for i, path := range []string{"other.txt", "README.md", "other.txt"} {
		readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
		pending := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(fileSelectionInput{Path: path}))))
		if pending.Status != "accepted" {
			t.Fatal("missing read", pending.Status)
		}
		r := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: file.ID()}))))
		if r.Status != "completed" || a.current().current() != file {
			t.Fatal("lost foreground")
		}
		form := formExample{Target: "commands.library.open"}
		if i == 2 {
			form = formExample{Target: "files.filter", Fields: []cmdexec.FormField{{Name: "page", Value: home.ID()}, {Name: "query", Value: "unsafe"}}}
		}
		openTestPanel(t, a, "commands.open", form)
		tt := ui.NewTester(a.view, 1260, 930)
		settleKeyboard(tt)
		button, ok := tt.Find("执行命令")
		if !ok {
			t.Fatal("execute missing")
		}
		x, y := button.X+button.W/2, button.Y+button.H/2
		if i == 0 {
			if err := tt.Click("选择命令"); err != nil {
				t.Fatal(err)
			}
		} else {
			tt.Press(x, y)
		}
		issued := projectedCommandFrame(a, false).execute
		fileSelectionApply(t, q)
		done, _ := a.UICommandResult(pending.RequestID)
		if done.Status != "completed" || home.CurrentPath() != path {
			t.Fatal("no delivery to original page", done.Status)
		}
		n := a.commands.Len()
		if stale := a.ExecuteUICommand(issued); stale.Error == nil || stale.Error.Code != "stale_state" || a.commands.Len() != n {
			t.Fatal("explicit precondition was relaxed")
		}
		if i == 0 {
			d, _ := a.formDefinition("panel.close")
			if err := tt.ChooseMenuItem(d.Title + " · panel.close"); err != nil {
				t.Fatal(err)
			}
		} else {
			tt.Release(x, y)
		}
		settleKeyboard(tt)
		switch i {
		case 0:
			if a.commandPanel.ID() != "panel.close" || a.commands.Len() != n+1 {
				t.Fatal("lost unrelated menu choice")
			}
			auxiliaryRun(t, a, "panel.close", panelExample{Panel: "commands"})
		case 1:
			if !a.commandLibrary.Open() || a.commands.Len() != n+1 {
				t.Fatal("lost unrelated execution")
			}
			auxiliaryRun(t, a, "panel.close", panelExample{Panel: "command-library"})
		case 2:
			if a.commands.Len() != n || home.files.Options().Filter() != "" {
				t.Fatal("old click modified a changed target")
			}
		}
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
