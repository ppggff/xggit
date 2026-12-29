package app

import (
	"encoding/json"
	"errors"
	"testing"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionview"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/workspacenav"
)

func TestTheFrontPageEndsWithWhatItShowed(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	sessions := a.sessions
	draw := func() (f connectionFrame) {
		_ = ui.NewTester(func(c *ui.Context) { f = a.welcomeFrame(c) }, 700, 600)
		return f
	}
	a.sessions = workspacenav.Tabs[*session]{}
	f := draw()
	if err := f.current(); err != nil {
		t.Fatal(err)
	}
	a.sessions = sessions
	if f.current() == nil {
		t.Error("goes on under an open repository")
	}
	a.sessions = workspacenav.Tabs[*session]{}
	store := a.catalog.Store()
	useCatalog(a, nil)
	if f.current() == nil {
		t.Error("goes on without its catalog")
	}
	useCatalog(a, store)
	for id, noted := range map[string]bool{catalog.OpenCommand: true, catalog.ActivateCommand: true, "repo.choose": false} {
		a.noteCatalogResult(cmdexec.Result{})
		f.ran(id, cmdexec.Result{CommandID: id, RequestID: "request", Status: "accepted"})
		if (waitingRequest(a) == "request") != noted {
			t.Error("a result for the window", id, waitingRequest(a))
		}
	}
}

func TestTheCatalogWindowDrawsItsTaskAndItsProfile(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	*a.catalog.Slot() = cmdexec.Slot{Busy: true, Seq: 1}
	f, _ := catalogReport(a, connectionview.EditField, "", "")
	if v := f.model.Values(); !v.Busy || !v.Job.Busy {
		t.Error("the task is not on screen", v.Job)
	}
	*a.catalog.Slot() = cmdexec.Slot{}
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "connections"})
	f, _ = catalogReport(a, connectionview.EditField, "", "")
	if v := f.model.Values(); v.DraftToken == "" || v.DraftToken != f.tokens().Draft || v.DraftToken != a.draftFormState("profile", v.ProfileKind+"/"+v.Target).Token {
		t.Error("edits another draft", v.DraftToken, f.tokens())
	}
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Empty{})
	_ = ui.NewTester(func(c *ui.Context) { f = a.sshFrame(c) }, 700, 600)
	if f.model.Values().RowsToken != a.catalog.RowsToken(f.run) {
		t.Error("the rows of another catalog")
	}
}

func TestTheCatalogKnowsWhatCoversItsWindow(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	h := a.catalogHost()
	if h.Covered() {
		t.Fatal("covered by nothing")
	}
	if a.navigator = a.navigator.WithOpen(true); !h.Covered() {
		t.Error("the command palette is over it")
	}
	a.navigator = a.navigator.WithOpen(false)
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Empty{})
	if !h.Covered() {
		t.Error("another window is over it")
	}
}

func TestShowingTheOpenCatalogClosesWhatIsOverIt(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	for _, name := range []string{"commands", "navigator"} {
		openCatalogWindow(t, a)
		if name == "navigator" {
			a.navigator = a.navigator.WithOpen(true)
		} else {
			a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
		}
		catalogRun(t, a, catalog.OpenCommand, map[string]any{})
		if name == "navigator" && a.navigator.Open() || name == "commands" && a.commandPanel.Open() || !shownCatalog(a).Open {
			t.Error("still open", name)
		}
	}
	showSSH(a, true)
	catalogRun(t, a, catalog.OpenCommand, map[string]any{})
	if a.connections.State.Open() {
		t.Error("the SSH window is still open")
	}
}

func TestOpeningAnotherWindowEndsTheWorkOfTheCatalog(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	stopped := 0
	catalogWork(a, cmdexec.Slot{Busy: true, Seq: 3, Cancel: func() { stopped++ }}, true)
	r := a.ExecuteUICommand(a.pageExportRequest("commands.open", cmdexec.Empty{}))
	closed := presentationFacts(r, "panel.closed")
	if after := feature.PanelFact.In(closed[0].After); after.Session != feature.PanelFact.In(closed[0].Before).Session+1 || after.Key == "" {
		t.Error("the window can be taken for the same one", after)
	}
	if r.Status != "completed" || len(presentationFacts(r, "panel.task.cancel.requested")) != 1 || len(closed) != 1 || feature.PanelFact.In(closed[0].After).Visible {
		t.Error("tells something else", r.Status, r.Receipts)
	}
	if shownCatalog(a).Open || stopped != 1 || a.catalog.Slot().Busy {
		t.Error("left the window open or its work running", shownCatalog(a).Open, stopped, a.catalog.Slot().Busy)
	}
}

func TestAProblemOfTheCatalogKeepsAnotherOne(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	a.error = "another"
	a.catalogFailure(errors.New("first"))
	if a.error != "another" {
		t.Error("hid another problem", a.error)
	}
	a.catalogRecovered()
	if a.error != "another" {
		t.Error("ended another problem", a.error)
	}
	a.error = ""
	a.catalogFailure(errors.New("first"))
	first := a.error
	a.catalogFailure(errors.New("second"))
	if first == "" || a.error == first || a.error == "" {
		t.Error("does not tell the newest reason", first, a.error)
	}
	if a.catalogRecovered(); a.error != "" {
		t.Error("tells a problem that is over", a.error)
	}
}

func TestTheWindowTellsOnlyWhatFailed(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	r := a.ExecuteUICommand(a.pageExportRequest("catalog.filter", browseExample{Query: cmdexec.Text("x")}))
	a.noteCatalogResult(cmdexec.Result{CommandID: r.CommandID, RequestID: r.RequestID, Status: "accepted"})
	if r.Status != "completed" || waitingRequest(a) != r.RequestID || a.catalogProblem() != "" {
		t.Error("a command that worked has no problem", r.Status, a.catalogProblem())
	}
}

func TestAReadingWithoutASourceIsFoundByItsPlace(t *testing.T) {
	a, _, source := draftCatalogFixture(t)
	s := a.current()
	at := s.repo.Location()
	for name, c := range map[string]struct {
		saved savedSession
		want  bool
	}{
		"place":          {savedSession{Path: at}, true},
		"source":         {savedSession{Path: at, SourceID: source}, true},
		"other place":    {savedSession{Path: at + "x", SourceID: source}, false},
		"unknown source": {savedSession{Path: at, SourceID: "gone"}, false},
	} {
		if a.catalogReadingMatches(c.saved, s) != c.want {
			t.Error(name)
		}
	}
	useCatalog(a, nil)
	if !a.catalogReadingMatches(savedSession{Path: at, SourceID: "gone"}, s) {
		t.Error("needs a catalog to know a place")
	}
}

func TestInputsMoveToTheirNewNames(t *testing.T) {
	a, entry, source := draftCatalogFixture(t)
	a.resume.input = workspace.NewInputs(map[string]inputPosition{"catalog/" + entry + "/name": {Caret: 1}, "other": {Caret: 2}}, a.resume.input.Focus(), a.resume.input.Pending(), a.resume.input.Restoring())
	restoreCatalog(a, catalog.SavedWindow{Window: catalog.Window{Open: true, Selected: entry}, Drafts: map[string]*catalog.Draft{entry: {Name: "typed"}}})
	if in := a.resume.input.Positions(); len(in) != 2 || in["catalog/"+source+"/name"].Caret != 1 || in["other"].Caret != 2 {
		t.Error(in)
	}
}

func TestCommandsThatSaveNameTheirFields(t *testing.T) {
	yes := true
	raw, err := json.Marshal(catalog.Addition{Fields: catalog.Fields{Kind: cmdexec.Text("k"), Path: cmdexec.Text("p"), Host: cmdexec.Text("h"), User: cmdexec.Text("u"), Port: cmdexec.Text("1"), Name: cmdexec.Text("n"), Group: cmdexec.Text("g"), Git: cmdexec.Text("gi"), Python: cmdexec.Text("py"), Connection: cmdexec.Text("c"), Execution: cmdexec.Text("e"), Adapter: cmdexec.Text("a"), Favorite: &yes}})
	if err != nil {
		t.Fatal(err)
	}
	var request catalog.Addition
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	f := request.Fields
	yes = false
	for want, got := range map[string]*string{"k": f.Kind, "p": f.Path, "h": f.Host, "u": f.User, "1": f.Port, "n": f.Name, "g": f.Group, "gi": f.Git, "py": f.Python, "c": f.Connection, "e": f.Execution, "a": f.Adapter} {
		if got == nil || *got != want {
			t.Error(want, got)
		}
	}
	if f.Favorite == nil || !*f.Favorite {
		t.Error("borrowed the argument")
	}
	unnamed := catalog.Addition{Fields: catalog.Fields{Path: cmdexec.Text("not named")}}
	raw, err = json.Marshal(unnamed)
	if err != nil {
		t.Fatal(err)
	}
	var absent catalog.Addition
	if err := json.Unmarshal([]byte(`{}`), &absent); err != nil {
		t.Fatal(err)
	}
	if f = absent.Fields; f != (catalog.Fields{}) || string(raw) != `{"path":"not named"}` {
		t.Error("takes what was not named", f)
	}
}

func TestTheManagementWindowKeepsTheReadingOnScreen(t *testing.T) {
	a, _, source := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": source})
	setCatalog(a, func(v *catalog.SavedWindow) { v.ScrollY = 100000 })
	ui.NewTester(a.managementView, 700, 400).Frame()
	_, reading, mounted := a.connectionUI.CatalogReading()
	if saved := a.catalog.Saved(a.catalogHost()).Catalog; !mounted || reading.Y >= 100000 || saved.ScrollY != reading.Y {
		t.Error("saves another position", mounted, saved.ScrollY, reading.Y)
	}
}

func TestAFailureOfTheCatalogIsToldOnce(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	a.restorePanels()
	openCatalogWindow(t, a)
	a.catalog.Store().Close()
	tt := ui.NewTester(a.managementView, 1080, 700)
	if err := tt.Click(a.tr("仓库排序")); err != nil {
		t.Fatal(err)
	}
	a.management = a.management.Failed("of another section")
	if err := tt.ChooseMenuItem(a.tr("名称")); err != nil {
		t.Fatal(err)
	}
	if a.catalogProblem() == "" || a.management.Problem() != "" {
		t.Error("above the list and at the bottom", a.catalogProblem(), a.management.Problem())
	}
	a.management = a.management.Failed("stays")
	if tt.Frame(); a.management.Problem() != "stays" {
		t.Error("nothing has been done since", a.management.Problem())
	}
}

func TestASourceOpensWhereItWasReadLast(t *testing.T) {
	a, _, source := draftCatalogFixture(t)
	fileSelectionQueue(a)
	s := a.current()
	saved, linked := savedSession{SourceID: source, Path: s.repo.Location()}, "/linked-worktree"
	opens := func() (string, bool) {
		v, _, err := a.prepareCatalogActivation(catalog.EntryRequest{Repository: source}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return v.source.Location(), v.saved != nil
	}
	saved.Path = linked
	s.unavailable = savedPlaceholder(saved)
	if at, reading := opens(); at != linked || !reading {
		t.Error("leaves the worktree of a source that could not be read", at, reading)
	}
	a.sessions = workspacenav.Tabs[*session]{}
	if at, reading := opens(); at == linked || reading {
		t.Error("remembers what nobody has closed", at, reading)
	}
	ref, _ := a.catalog.Snapshot().Resolve(source)
	a.sourceReadings.Install(map[string]savedSession{catalog.SessionKey(ref): saved})
	if at, reading := opens(); at != linked || !reading {
		t.Error("leaves the worktree of a source that was closed", at, reading)
	}
}

func TestTheHeaderFollowsTheCatalog(t *testing.T) {
	a, _, source := draftCatalogFixture(t)
	before := a.shellHeaderToken(nil)
	catalogRun(t, a, "catalog.edit", map[string]any{"repository": source, "name": "another"})
	if a.shellHeaderToken(nil) == before {
		t.Error("lists the old names")
	}
}

func TestFormsOfProfilesStartWithTheOneOnScreen(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	setCatalog(a, func(v *catalog.SavedWindow) { v.ProfileSelected = "execution/test-execution" })
	for id, want := range map[string]string{"execution.configure": "test-execution", "connection.configure": "new"} {
		if got := a.commandFormDefaults(id)["target"]; got != want {
			t.Error(id, got)
		}
	}
	setCatalog(a, func(v *catalog.SavedWindow) { v.ProfileSelected = "" })
	if got := a.commandFormDefaults("execution.configure")["target"]; got != "new" {
		t.Error("nothing is on screen", got)
	}
}
