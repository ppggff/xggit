package app

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/feature/workspace"
	"xggit/internal/operation"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/keyboard"
	"xggit/internal/feature/search"
	"xggit/internal/feature/versions"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
	"xggit/internal/stdreader"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui/editor"
)

func TestKeyboardPlaceDescribesWhatIsInFront(t *testing.T) {
	a, s, p, _ := keyboardFixture(t)
	want := keyboard.Place{Open: true, Repository: s.repo.Identity(), Page: p.ID(), Kind: pagekind.History, Commits: true, Readable: true, Text: keyboard.Diff}
	if got := a.keyboardPlace(); got != want {
		t.Fatalf("%+v", got)
	}
	for name, tc := range map[string]struct {
		change func()
		place  func(*keyboard.Place)
	}{
		"settings":    {func() { showSettings(a, true) }, func(v *keyboard.Place) { v.Covered = true }},
		"message":     {func() { a.messagePanel = a.messagePanel.WithOpen(true) }, func(v *keyboard.Place) { v.Covered = true }},
		"choosing":    {func() { a.chooseJob.Busy = true }, func(v *keyboard.Place) { v.Covered = true }},
		"version":     {func() { a.versions.State = versions.Restore(versions.Saved{Open: true}) }, func(v *keyboard.Place) { v.Covered = true }},
		"library":     {func() { a.commandLibrary = a.commandLibrary.WithVisibility(true, a.commandLibrary.Session()) }, func(v *keyboard.Place) { v.Covered = true }},
		"action":      {func() { showHistory(a, true) }, func(v *keyboard.Place) { v.Covered = true }},
		"navigation":  {func() { a.navigator = a.navigator.WithOpen(true) }, func(v *keyboard.Place) { v.Covered = true }},
		"form":        {func() { a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session()) }, func(v *keyboard.Place) { v.Palette = true }},
		"unavailable": {func() { s.unavailable = savedPlaceholder(savedSession{}) }, func(v *keyboard.Place) { v.Unavailable = true }},
		"source":      {func() { p.installPageState(p.WithPreview(1)) }, func(v *keyboard.Place) { v.Text = keyboard.Source }},
		"rendered":    {func() { p.installPageState(p.WithPreview(2)) }, func(v *keyboard.Place) { v.Text = "" }},
		"unchosen":    {func() { p.installPageState(p.WithCommit(gitread.Commit{})) }, func(v *keyboard.Place) { v.Unchosen = true }},
		"loading":     {func() { p.loadingSnapshot = true }, func(v *keyboard.Place) { v.Loading = true }},
		"reading":     {func() { p.fileJob.Busy = true }, func(v *keyboard.Place) { v.Readable = false }},
		"failed":      {func() { p.fileJob.Err = "x" }, func(v *keyboard.Place) { v.Readable = false }},
		"large": {func() {
			p.fileBody = p.fileBody.WithNotice(p.fileBody.Module(), true, p.fileBody.Size(), p.fileBody.DiffSize())
		}, func(v *keyboard.Place) { v.Readable = false }},
		"module": {func() {
			p.fileBody = p.fileBody.WithNotice(&gitread.SubmoduleInfo{}, p.fileBody.Large(), p.fileBody.Size(), p.fileBody.DiffSize())
		}, func(v *keyboard.Place) { v.Readable = false }},
		"no files": {func() { p.files = p.files.Emptied() }, func(v *keyboard.Place) { v.Readable = false }},
	} {
		app, session, state := a.settings.State.Open(), s.unavailable, p.pageState
		preview, commit, loading, job, large, module, files := p.Preview(), p.Commit(), p.loadingSnapshot, p.fileJob, p.fileBody.Large(), p.fileBody.Module(), p.files
		tc.change()
		expected := want
		tc.place(&expected)
		if got := a.keyboardPlace(); got != expected {
			t.Errorf("%s: %+v", name, got)
		}
		showSettings(a, app)
		s.unavailable, p.pageState = session, state
		p.State, p.loadingSnapshot, p.fileJob, p.files = p.WithPreview(preview).WithCommit(commit), loading, job, files
		p.fileBody = p.fileBody.WithNotice(module, large, p.fileBody.Size(), p.fileBody.DiffSize())
		a.messagePanel, a.chooseJob.Busy, a.commandLibrary, a.navigator, a.commandPanel.State = a.messagePanel.WithOpen(false), false, a.commandLibrary.WithVisibility(false, a.commandLibrary.Session()), a.navigator.WithOpen(false), a.commandPanel.WithVisibility(false, a.commandPanel.Session())
		a.versions.State = versions.State{}
		showHistory(a, false)
	}
	read := func() {
		showMatches(p, search.Query{Text: "hit"}, gitread.Match{Path: "a", Line: 1, Text: "hit"})
		showNearby(p, "hit")
	}
	for name, tc := range map[string]struct {
		change func()
		place  func(*keyboard.Place)
	}{
		"results":            {func() {}, func(*keyboard.Place) {}},
		"context":            {read, func(v *keyboard.Place) { v.Context = true }},
		"context being read": {func() { read(); p.searchJob.Busy = true }, func(*keyboard.Place) {}},
		"unreadable context": {func() { read(); p.searchJob.Err = "x" }, func(*keyboard.Place) {}},
		"chosen results":     {func() { p.search = p.search.Within([]searchread.Target{{}}) }, func(v *keyboard.Place) { v.Subset = true }},
	} {
		p.State, p.search, p.searchJob = p.WithKind(pagekind.Search), search.New(), cmdexec.Slot{}
		tc.change()
		expected := keyboard.Place{}
		tc.place(&expected)
		if got := a.keyboardPlace(); got.Context != expected.Context || got.Subset != expected.Subset || got.Commits || got.Unchosen {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := (&App{}).keyboardPlace(); got != (keyboard.Place{}) {
		t.Fatalf("%+v", got)
	}
}

func TestShortcutsStopWhereTheyNoLongerBelong(t *testing.T) {
	a, s, p, _ := keyboardFixture(t)
	f := a.shortcutFrame()
	number := func(command string) string {
		for i, v := range f.model().Entries() {
			if f.entries[i].Command == command {
				return v.ID
			}
		}
		t.Fatal("no shortcut for", command)
		return ""
	}
	runs := func(f shortcutFrame, key string) bool {
		t.Helper()
		before := a.commands.Len()
		done := a.consumeShortcut(f, key)
		if ran := a.commands.Len() != before; ran != done {
			t.Fatal("result and command differ", key, a.error)
		}
		return done
	}
	focus := number("ui.focus")
	for name, change := range map[string]func(*shortcutFrame){
		"another run":        func(f *shortcutFrame) { f.run = "x" },
		"another repository": func(f *shortcutFrame) { f.owner = &session{} },
		"another page":       func(f *shortcutFrame) { f.page = newPage(p.repo, "other", "history") },
		"another owner":      func(f *shortcutFrame) { f.guard.SourceEpoch++ },
	} {
		stale := f
		change(&stale)
		if runs(stale, focus) {
			t.Error("ran for", name)
		}
	}
	a.closing = true
	if runs(f, focus) {
		t.Error("ran while closing")
	}
	a.closing = false
	showSettings(a, true)
	if runs(f, focus) {
		t.Error("ran behind the settings")
	}
	showSettings(a, false)
	for _, key := range []string{"-1", strconv.Itoa(len(f.entries)), "x", ""} {
		a.error = ""
		if runs(f, key) || a.error != "快捷键缺少已登记语义" {
			t.Error(key, a.error)
		}
	}
	if !runs(f, focus) || a.keyboard.Waiting().Target != "sidebar" {
		t.Fatal(a.error, a.keyboard)
	}
	id := a.commands.LatestID()
	r, _ := a.UICommandResult(id)
	if r.Target == nil || r.Target.Owner.PageID != p.ID() {
		t.Fatalf("%+v", r)
	}
	records := a.actions.Snapshot()
	command := records[len(records)-1].Command
	if command.Source != "shortcut" || !strings.Contains(string(command.Arguments), `"repository":"`+a.repositoryCommandKey(s)+`"`) {
		t.Fatalf("%s %s", command.Source, command.Arguments)
	}
	s.unavailable = savedPlaceholder(savedSession{})
	a.error = ""
	if !a.shortcutRefused(t, f, number("page.refresh")) {
		t.Fatal("no reason for a refused command")
	}
}

func (a *App) shortcutRefused(t *testing.T, f shortcutFrame, key string) bool {
	t.Helper()
	return !a.consumeShortcut(f, key) && a.error != ""
}

func TestStepsFollowTheListInFront(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	w := keyboardWindow{a}
	if w.Step() != "" {
		t.Fatal("stepped without results", w.Step())
	}
	if w.Rows() != "" {
		t.Fatal("rows of a history without a find")
	}
	{
		nextFind := p.timeline.Find()
		nextFind.Enabled = true
		p.timeline = p.timeline.WithFind(nextFind)
	}
	rows := w.Rows()
	if rows == "" || w.Rows() != rows {
		t.Fatal("rows of a find change by themselves")
	}
	{
		nextFind := p.timeline.Find()
		nextFind.Enabled = false
		p.timeline = p.timeline.WithFind(nextFind)
	}
	p.installPageState(p.WithKind(pagekind.Search))
	query := search.Query{Text: "x"}
	showMatches(p, query, gitread.Match{})
	rows = w.Rows()
	for name, change := range map[string]func(){
		"read again": func() { p.primaryJob.Seq++ },
		"instance":   func() { p.commandInstance++ },
		"revision":   func() { p.installPageState(p.WithRevision(p.SourceRevision() + "x")) },
		"rows":       func() { showMatches(p, query, append([]gitread.Match{{}}, p.search.Matches()...)...) },
		"other rows": func() { showMatches(p, query, slices.Clone(p.search.Matches())...) },
		"text":       func() { query.Text += "x"; showMatches(p, query, p.search.Matches()...) },
		"regexp":     func() { query.Regexp = true; showMatches(p, query, p.search.Matches()...) },
	} {
		change()
		if next := w.Rows(); next == rows || next == "" {
			t.Error("same rows after", name)
		} else {
			rows = next
		}
	}
	if (keyboardWindow{&App{}}).Rows() != "" || (keyboardWindow{&App{}}).page() != nil {
		t.Fatal("rows without a page")
	}
}

func TestStepCommandOfAPage(t *testing.T) {
	a, _, wait := readingFixture(t)
	w := keyboardWindow{a}
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	if got := w.Step(); got != "" {
		t.Fatal("step without hits", got)
	}
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "set", Query: cmdexec.Text("Reading Fixture")})
	if got := w.Step(); got != "history.find" {
		t.Fatal(got)
	}
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "cancel"})
	if got := w.Step(); got != "" {
		t.Fatal("step through a find that was given up", got)
	}
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("e")})
	if got := w.Step(); got != "search.navigate" {
		t.Fatal(got)
	}
	{
		nextFind := a.current().current().timeline.Find()
		nextFind.Enabled = true
		a.current().current().timeline = a.current().current().timeline.WithFind(nextFind)
	}
	if got := w.Step(); got != "search.navigate" {
		t.Fatal("the find of a history steps through found lines", got)
	}
}

func TestFocusUpdatesTheCurrentVisitOnly(t *testing.T) {
	a, s, p, _ := keyboardFixture(t)
	s.navigation = navigation{}
	s.navigation = pushVisit(s.navigation, navigationSnapshot(p))
	p.timeline = p.timeline.WithMore(!p.timeline.More())
	r := a.invokeCommand("ui.focus", "test", panelExample{Page: p.ID(), Target: "content"})
	if r.Status != "completed" || s.navigation.Len() != 1 || s.navigation.At(0).More != p.timeline.More() {
		t.Fatal(r, s.navigation)
	}
}

func TestPageThatWaitsForItsWorkingTree(t *testing.T) {
	a, s, p, _ := keyboardFixture(t)
	h := availabilityContext{App: a, owner: s, page: p}.keyboardHost()
	if v := h.Page(); !v.Front || v.Unavailable || v.Reopening || v.Location != p.repo.Location() || !reflect.DeepEqual(v.Guard, a.liveOpenPageGuard(s, p)) {
		t.Fatalf("%+v", v)
	}
	if h.Layout() != (keyboard.Layout{Sidebar: true, SidebarVisible: true, Details: true, Files: true}) {
		t.Fatalf("%+v", h.Layout())
	}
	p.primary = p.primary.Replace(primaryTarget{unverified: true, saved: &savedPage{Path: p.repo.Location()}})
	if v := h.Page(); v.Reopening || v.Location != p.repo.Location() {
		t.Fatalf("%+v", v)
	}
	p.primary.Next().saved.Path = "/elsewhere"
	if v := h.Page(); !v.Reopening || v.Location != "/elsewhere" {
		t.Fatalf("%+v", v)
	}
	if v := (availabilityContext{App: a, owner: s}).keyboardHost().Page(); !reflect.DeepEqual(v, keyboard.Page{}) {
		t.Fatalf("%+v", v)
	}
}

func TestRefusedFocusShowsNothing(t *testing.T) {
	a, s, p, _ := keyboardFixture(t)
	h := availabilityContext{App: a, owner: s, page: p}.keyboardHost()
	v, err := keyboard.Feature().Commands[0].Prepare(h, []byte(`{"target":"files"}`))
	if err != nil {
		t.Fatal(err)
	}
	e, err := prepareFeatureIntent("ui.focus", h, v.Intent, commandInvocation{}).start(cmdexec.Result{RequestID: operation.Token(), CommandID: "ui.focus"})
	if err != nil {
		t.Fatal(err)
	}
	layout := h.Layout()
	layout.Files = false
	if err := h.Show(e, layout, h.State(), nil); err == nil || e.Result.Error == nil || e.Result.Error.Code != "publication_failed" || p.files.Hidden() {
		t.Fatal(err, e.Result.Error, p.files.Hidden())
	}
	s.pages = workspacenav.Tabs[*page]{}
	if err := h.Show(e, layout, h.State(), nil); err == nil || p.files.Hidden() {
		t.Fatal(err, p.files.Hidden())
	}
}

func TestFocusKeepsTheChoiceOfTheSidebarUnlessAsked(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	a.prefs.SidebarHidden = true
	p.info = p.info.WithFocused(true)
	a.resume.input = a.resume.input.WithRestoring("page/" + p.ID() + "/diff")
	r := a.invokeCommand("ui.focus", "test", panelExample{Page: p.ID(), Target: "history"})
	if r.Status != "completed" || !a.prefs.SidebarHidden || p.info.Focused() || a.resume.input.Restoring() != "" {
		t.Fatal(r, a.prefs.SidebarHidden, p.info.Focused(), a.resume.input.Restoring())
	}
	settleKeyboard(tt)
	if a.UIState().Focus.Region != "history" {
		t.Fatal(a.UIState().Focus)
	}
	a.resume.input = a.resume.input.WithRestoring("page/" + p.ID() + "/query")
	a.invokeCommand("ui.focus", "test", panelExample{Page: p.ID(), Target: "files"})
	if a.keyboardSnapshot().RestoringKey != "" {
		t.Fatal("a new request leaves the focus of the last run waiting")
	}
	a.resume.input = a.resume.input.WithRestoring("page/" + p.ID() + "/query")
	if got := a.keyboardSnapshot(); got.RestoringKey != a.resume.input.Restoring() || got.RequestedTarget != "files" {
		t.Fatalf("%+v", got)
	}
	a.cancelKeyboardTransfer()
	if got := a.keyboardSnapshot(); got.RestoringKey != "" || got.PendingKey != "" || got.RequestSerial != 2 {
		t.Fatalf("%+v", got)
	}
	(&App{}).cancelKeyboardTransfer()
}

func TestShortcutsWorkWithoutARepository(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	f := a.shortcutFrame()
	if a.consumeShortcut(f, "0"); a.error == "快捷键缺少已登记语义" {
		t.Fatal("the first shortcut is unknown")
	}
	for i, v := range f.entries {
		if v.Command == "commands.open" {
			if !a.consumeShortcut(f, f.model().Entries()[i].ID) || !a.commandPanel.Open() {
				t.Fatal(a.error)
			}
			return
		}
	}
	t.Fatal("the command palette has no shortcut")
}

func TestFocusOfTheLastRunComesBackOnce(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	query := pageFocusKey(p, "query")
	a.resume.input = a.resume.input.WithRestoring(query)
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	for _, key := range []string{query, keyboard.ListKey(a.current().repo.Identity())} {
		a.resume.input = a.resume.input.WithRestoring(key)
		settleKeyboard(tt)
		if a.resume.input.Restoring() != key {
			t.Fatal("restored behind the palette", key)
		}
	}
	a.resume.input = workspace.NewInputs(a.resume.input.Positions(), "", a.resume.input.Pending(), query)
	a.commandPanel.State = a.commandPanel.WithVisibility(false, a.commandPanel.Session())
	settleKeyboard(tt)
	if a.resume.input.Restoring() != "" || a.keyboardContext() != query || a.resume.input.Focus() == "" || a.keyboard.Serial() != 0 {
		t.Fatal(a.resume.input.Restoring(), a.keyboardContext(), a.resume.input.Focus())
	}
}

func TestFocusKeepsWhereTheTextWasScrolledTo(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	old := strings.Repeat("line\n", 200)
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(old), New: editor.NewBuffer(strings.ReplaceAll(old, "line", "text"))}})
	installFileBodyFixture(p)
	settleKeyboard(tt)
	text, ok := tt.Find("New text")
	if !ok {
		t.Fatal("no text")
	}
	tt.Scroll(text.X+text.W/2, text.Y+text.H/2, 0, 200)
	behind := p.fileBody.Reading()
	shown := behind.Diff.Y
	behind.Diff.Y = 0
	p.fileBody = p.fileBody.WithReading(behind)
	if shown == 0 || p.fileBodyReadingValue().Diff.Y != shown {
		t.Fatal("the text has not moved", shown)
	}
	r := a.invokeCommand("ui.focus", "test", panelExample{Page: p.ID(), Target: "history"})
	if got := p.fileBody.Reading().Diff.Y; r.Status != "completed" || got != shown {
		t.Fatal(r.Status, got, shown)
	}
}
