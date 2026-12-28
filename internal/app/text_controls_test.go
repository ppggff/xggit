package app

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/viewui"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestTextInputNativePendingEditCannotWriteSameIDReplacement(t *testing.T) {
	for _, guarded := range []bool{false, true} {
		a, s, old := operationFixture(t)
		old.timeline = old.timeline.WithDraft(old.timeline.Draft().WithText("seed"))
		next := newPage(old.repo, "replacement", "history")
		next.State, next.timeline = next.WithID(old.ID()), next.timeline.WithDraft(next.timeline.Draft().WithText("seed"))
		replace := false
		tt := ui.NewTester(func(c *ui.Context) {
			if replace {
				s.pages = workspacenav.Of(next)
				s.workPages = map[string]*page{next.repo.Path: next}
				replace = false
			}
			p := s.current()
			var edit viewui.TextEdit
			if guarded {
				edit = renderTextValueForTest(c, a, pageFocusKey(p, "query"), p.timeline.Draft().Text())
			} else {
				edit = viewui.TextInput(c, pageFocusKey(p, "query"), "unsafe-stable-only", p.timeline.Draft().Text(), viewui.TextDecoration{})
			}
			input := edit.Element.Width(220).Label("field")
			if input.Changed() {
				a.invokePageCommand("search.input", "button", s, p, focusExample{Query: cmdexec.Text(edit.Value)})
			}
		}, 260, 70)
		if err := tt.Click("field"); err != nil {
			t.Fatal(err)
		}
		replace = true
		tt.Type("late") // Native input reaches the old client before the next draw.
		if guarded {
			if old.timeline.Draft().Text() != "seed" || next.timeline.Draft().Text() != "seed" || a.commands.Len() != 0 {
				t.Fatal("old native input wrote replacement", old.timeline.Draft().Text(), next.timeline.Draft().Text())
			}
		} else if next.timeline.Draft().Text() == "seed" {
			t.Fatal("counterexample no longer exercises pending native input; revisit test")
		}
	}
}

func TestTextInputHistoryDraftAndEnterPublishActualState(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 100)
	if err := tt.Click("历史搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	before := a.commands.Len()
	tt.Type("First")
	if p.timeline.Draft().Text() != "First" || p.timeline.Query().Text != "Second" || p.primaryJob.Busy || a.commands.Len() != before+1 {
		t.Fatal("typing wrote applied query or bypassed command", p.timeline.Draft().Text(), p.timeline.Query().Text)
	}
	draft, _ := a.UICommandResult(a.commands.RequestID(before))
	if draft.CommandID != "search.input" || draft.Status != "completed" || len(draft.Receipts) == 0 {
		t.Fatal("draft lacks actual publication", draft.Status, draft.Error)
	}
	tt.Key(0, ui.KeyEnter)
	r, _ := a.UICommandResult(a.commands.LatestID())
	r = wait(r)
	if r.CommandID != "history.search" || r.Status != "completed" || p.timeline.Query().Text != "First" || p.timeline.Len() != 1 || p.timeline.Commits()[0].Subject() != "First" || len(r.Receipts) == 0 {
		t.Fatal("Enter did not execute latest text", r.Status, r.Error, p.timeline.Query().Text)
	}
}

func TestTextInputNativePendingEditCannotCrossRepositoryWithSamePageID(t *testing.T) {
	a, _, old := operationFixture(t)
	old.timeline = old.timeline.WithDraft(old.timeline.Draft().WithText("seed"))
	r := gitread.Placeholder(t.TempDir())
	next := newPage(r, "replacement source", "history")
	next.State, next.timeline = next.WithID(old.ID()), next.timeline.WithDraft(next.timeline.Draft().WithText("seed"))
	a.sessions.Append(&session{commandEpoch: historyCommandIdentity.Add(1), repo: r, pages: workspacenav.Of(next)})
	switchNext := false
	tt := ui.NewTester(func(c *ui.Context) {
		if switchNext {
			a.sessions.SelectAt(1)
			switchNext = false
		}
		s := a.current()
		p := s.current()
		edit := renderTextValueForTest(c, a, pageFocusKey(p, "query"), p.timeline.Draft().Text())
		if edit.Element.Width(220).Label("field").Changed() {
			a.invokePageCommand("search.input", "button", s, p, focusExample{Query: cmdexec.Text(edit.Value)})
		}
	}, 260, 70)
	if err := tt.Click("field"); err != nil {
		t.Fatal(err)
	}
	switchNext = true
	tt.Type("late")
	if old.timeline.Draft().Text() != "seed" || next.timeline.Draft().Text() != "seed" || a.commands.Len() != 0 {
		t.Fatal("old native edit crossed repository owner", old.timeline.Draft().Text(), next.timeline.Draft().Text())
	}
}

func TestTextInputHistorySearchExplicitOwnerCannotBorrowForeground(t *testing.T) {
	a, p, wait := readingFixture(t)
	owner := a.current()
	r := gitread.Placeholder(t.TempDir())
	other := newPage(r, "unrelated tag", "tag")
	other.timeline = other.timeline.WithDraft(other.timeline.Draft().WithText("foreground draft"))
	a.sessions.Append(&session{repo: r, pages: workspacenav.Of(other)})
	a.sessions.SelectAt(1)
	result := wait(a.ExecuteUICommand(a.pageExportRequest("history.search", historyMenuInput{Repository: a.repositoryCommandKey(owner), Page: p.ID(), Kind: "message", Query: cmdexec.Text("First")})))
	if result.Status != "completed" || a.current().current() != other || other.timeline.Draft().Text() != "foreground draft" || p.timeline.Query().Text != "First" || p.timeline.Len() != 1 || p.timeline.Commits()[0].Subject() != "First" {
		t.Fatal("explicit search borrowed foreground", result.Status, result.Error)
	}
}

func TestTextInputNativePendingEditCannotCrossThemeRole(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", themeExample{Target: "gitweb"})
	for _, role := range []string{"ui.Background", "ui.Text"} {
		themeRun(t, a, "theme.edit", themeExample{Role: role, Color: "#102030"})
	}
	themeRun(t, a, "theme.role.select", themeExample{Role: "ui.Background"})
	switchRole := false
	tt := ui.NewTester(func(c *ui.Context) {
		if switchRole {
			themeRun(t, a, "theme.role.select", themeExample{Role: "ui.Text"})
			switchRole = false
		}
		edit := renderTextValueForTest(c, a, "theme/hex", themeShown(a).Hex)
		if edit.Element.Width(220).Label("color").Changed() {
			a.invokeCommand("theme.draft", "button", themeExample{Fields: []cmdexec.FormField{{Name: "hex", Value: edit.Value}}})
		}
	}, 260, 70)
	if err := tt.Click("color"); err != nil {
		t.Fatal(err)
	}
	before := a.commands.Len()
	switchRole = true
	tt.Type("late")
	if themeShown(a).Role != "ui.Text" || themeShown(a).Hex != "#102030" || themeShown(a).Draft.Colors["ui.Background"] != "#102030" || themeShown(a).Draft.Colors["ui.Text"] != "#102030" || a.commands.Len() != before+1 {
		t.Fatal("old native edit wrote another role", themeShown(a).Hex, themeShown(a).Role)
	}
	if err := tt.Click("color"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#112233")
	tt.Type("44")
	if themeShown(a).Hex != "#11223344" || !tt.Focused("color") {
		t.Fatal("ordinary edits replaced native client or lost focus", themeShown(a).Hex)
	}
}

func TestTextInputNativePendingEditCannotCrossPanelReopen(t *testing.T) {
	for _, scene := range []string{"catalog", "version-files"} {
		t.Run(scene, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			open, close, input, key := "navigation.files.open", "navigation.files.close", "navigation.files.filter", "version-files/query"
			if scene == "catalog" {
				a, _, _ = draftCatalogFixture(t)
				open, close, input, key = "catalog.open", "catalog.open", "catalog.filter", "catalog/query"
			}
			run := func(id string, args cmdexec.Payload) {
				r := a.ExecuteUICommand(a.pageExportRequest(id, args))
				if r.Status != "completed" {
					t.Fatal(id, r.Status, r.Error)
				}
			}
			run(open, cmdexec.Empty{})
			reopen := false
			tt := ui.NewTester(func(c *ui.Context) {
				if reopen {
					closeArgs := panelExample{}
					if scene == "catalog" {
						closeArgs.Visible = cmdexec.Bool(false)
					}
					run(close, closeArgs)
					run(open, cmdexec.Empty{})
					reopen = false
				}
				value := versionWindow(a).Query
				if scene == "catalog" {
					value = shownCatalog(a).Query
				}
				edit := renderTextValueForTest(c, a, key, value)
				if edit.Element.Width(220).Label("query").Changed() {
					run(input, termExample{Query: cmdexec.Text(edit.Value)})
				}
			}, 260, 70)
			if err := tt.Click("query"); err != nil {
				t.Fatal(err)
			}
			before := a.commands.Len()
			reopen = true
			tt.Type("late")
			if versionWindow(a).Query != "" || shownCatalog(a).Query != "" || a.commands.Len() != before+2 {
				t.Fatal("old native edit crossed panel reopen", versionWindow(a).Query, shownCatalog(a).Query)
			}
			if err := tt.Click("query"); err != nil {
				t.Fatal(err)
			}
			tt.Type("first")
			tt.Type("second")
			value := versionWindow(a).Query
			if scene == "catalog" {
				value = shownCatalog(a).Query
			}
			if value != "firstsecond" || !tt.Focused("query") {
				t.Fatal("ordinary edits replaced native client", value)
			}
		})
	}
}

func TestTextInputNativePendingEditCannotCrossNavigatorReopen(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	reopen := false
	tt := ui.NewTester(func(c *ui.Context) {
		if reopen {
			auxiliaryRun(t, a, "panel.close", panelExample{Panel: "navigator"})
			auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
			reopen = false
		}
		edit := renderTextValueForTest(c, a, "navigator", a.navigator.Query())
		if edit.Element.Width(220).Label("query").Changed() {
			auxiliaryRun(t, a, "navigation.input", navigatorInput{Query: cmdexec.Text(edit.Value)})
		}
	}, 260, 70)
	if err := tt.Click("query"); err != nil {
		t.Fatal(err)
	}
	before := a.commands.Len()
	reopen = true
	tt.Type("late")
	if a.navigator.Query() != "" || a.commands.Len() != before+2 {
		t.Fatal("old native input crossed navigator scene", a.navigator.Query())
	}
	if err := tt.Click("query"); err != nil {
		t.Fatal(err)
	}
	tt.Type("first")
	tt.Type("second")
	if a.navigator.Query() != "firstsecond" || !tt.Focused("query") {
		t.Fatal("ordinary query edits lost native client", a.navigator.Query())
	}
}

func TestTextInputNativePendingEditCannotCrossFormReset(t *testing.T) {
	for _, reset := range []string{"other-command", "same-command", "restore"} {
		t.Run(reset, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			auxiliaryRun(t, a, "commands.open", formExample{Target: "history.search"})
			saved := a.snapshotCommandPanel()
			replace := false
			tt := ui.NewTester(func(c *ui.Context) {
				if replace {
					if reset == "restore" {
						a.restoreCommandPanel(saved)
					} else {
						if reset == "other-command" {
							auxiliaryRun(t, a, "commands.form", formExample{Mode: "select", Target: "code.search"})
						}
						auxiliaryRun(t, a, "commands.form", formExample{Mode: "select", Target: "history.search"})
					}
					replace = false
				}
				edit := renderTextValueForTest(c, a, "commands/argument/query", a.commandPanel.Value("query"))
				if edit.Element.Width(220).Label("argument").Changed() {
					auxiliaryRun(t, a, "commands.form", formExample{Mode: "edit", Fields: []cmdexec.FormField{{Name: "query", Value: edit.Value}}})
				}
			}, 260, 70)
			if err := tt.Click("argument"); err != nil {
				t.Fatal(err)
			}
			before := a.commands.Len()
			replace = true
			tt.Type("late")
			want := before + 1
			if reset == "other-command" {
				want = before + 2
			}
			if reset == "restore" {
				want = before
			}
			if a.commandPanel.Value("query") != saved.Values["query"] || a.commands.Len() != want {
				t.Fatal("old native input crossed form reset", a.commandPanel.Value("query"))
			}
			if err := tt.Click("argument"); err != nil {
				t.Fatal(err)
			}
			tt.Type("first")
			tt.Type("second")
			if a.commandPanel.Value("query") != "firstsecond" || !tt.Focused("argument") {
				t.Fatal("ordinary form edits lost native client", a.commandPanel.Value("query"))
			}
		})
	}
}

func TestTextInputNativePendingEditCannotCrossSearchRecordPanelReset(t *testing.T) {
	a, s, p := operationFixture(t)
	a.invokePageCommand("layout.panel", "test", s, p, focusExample{Panel: "search-records", Visible: cmdexec.Bool(true)})
	reopen := false
	tt := ui.NewTester(func(c *ui.Context) {
		if reopen {
			lifetime := a.textLifetime(pageFocusKey(p, "search-records"))
			applyInputs(p, captureInputs(p)) // Refresh/retry installs detached live drafts.
			if a.textLifetime(pageFocusKey(p, "search-records")) != lifetime {
				t.Fatal("unchanged draft install reset runtime identity")
			}
			a.invokePageCommand("layout.panel", "test", s, p, focusExample{Panel: "search-records", Visible: cmdexec.Bool(false)})
			a.invokePageCommand("layout.panel", "test", s, p, focusExample{Panel: "search-records", Visible: cmdexec.Bool(true)})
			reopen = false
		}
		edit := renderTextValueForTest(c, a, pageFocusKey(p, "search-records"), p.searchPanel.Filter())
		if edit.Element.Width(220).Label("filter").Changed() {
			a.invokePageCommand("search.input", "test", s, p, focusExample{Target: "search-records", Query: cmdexec.Text(edit.Value)})
		}
	}, 260, 70)
	if err := tt.Click("filter"); err != nil {
		t.Fatal(err)
	}
	before := a.commands.Len()
	reopen = true
	tt.Type("late")
	if !p.searchPanel.Open() || p.searchPanel.Filter() != "" || a.commands.Len() != before+2 {
		t.Fatal("old native input crossed search record reset", p.searchPanel.Filter())
	}
	if err := tt.Click("filter"); err != nil {
		t.Fatal(err)
	}
	tt.Type("first")
	tt.Type("second")
	if p.searchPanel.Filter() != "firstsecond" || !tt.Focused("filter") {
		t.Fatal("normal filter edits lost client", p.searchPanel.Filter())
	}
}

func TestTextInputNativePendingEditCannotCrossMarkdownFileReinstall(t *testing.T) {
	a, p, wait := previewReadingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	readRun(t, a, wait, "file.view", displayExample{Mode: "preview"})
	old := p.fileBody.Outline()
	reload := false
	tt := ui.NewTester(func(c *ui.Context) {
		if reload {
			readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
			readRun(t, a, wait, "file.view", displayExample{Mode: "preview"})
			reload = false
		}
		edit := renderTextValueForTest(c, a, pageFocusKey(p, "toc"), p.fileBody.Outline().Filter())
		if edit.Element.Width(220).Label("toc").Changed() {
			a.invokeReadingPresentation(p, "markdown.toc", "test", focusExample{Query: cmdexec.Text(edit.Value)})
		}
	}, 260, 70)
	if err := tt.Click("toc"); err != nil {
		t.Fatal(err)
	}
	reload = true
	tt.Type("late")
	if old == p.fileBody.Outline() || old.Filter() != "" || p.fileBody.Outline().Filter() != "" || p.CurrentPath() != "README.md" {
		t.Fatal("old native input crossed actual same-file reinstall", old == p.fileBody.Outline(), p.fileBody.Outline().Filter())
	}
	if err := tt.Click("toc"); err != nil {
		t.Fatal(err)
	}
	tt.Type("first")
	tt.Type("second")
	if p.fileBody.Outline().Filter() != "firstsecond" || !tt.Focused("toc") {
		t.Fatal("normal TOC edits lost client", p.fileBody.Outline().Filter())
	}
}

func TestTextInputNativePendingEditCannotCrossOperationDiagnosticScope(t *testing.T) {
	a := diagnosticCommandFixture(t)
	ensureUndoStorage(t, a)
	q := fileSelectionQueue(a)
	diagnosticExecute(t, a, "close", "{}")
	record := a.ExecuteUICommand(a.pageExportRequest("favorite.set", referenceMenuInput{Kind: "branch", Target: "refs/heads/main", Enabled: cmdexec.Bool(true)}))
	if record.Status != "completed" || record.ActionID == "" {
		t.Fatal(record.Status, record.Error)
	}
	initial := a.ExecuteUICommand(a.pageExportRequest("diagnostics.open", cmdexec.Empty{}))
	if r := waitReadLifecycle(t, a, q, initial); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	var opened cmdexec.Result
	replace := false
	tt := ui.NewTester(func(c *ui.Context) {
		if replace {
			opened = a.ExecuteUICommand(a.pageExportRequest("operations.diagnostics", logExample{Target: record.ActionID}))
			if opened.Status != "accepted" {
				t.Fatal(opened.Status, opened.Error)
			}
			replace = false
		}
		edit := renderTextValueForTest(c, a, "diagnostic/query", a.logs.State.Query())
		if edit.Element.Width(220).Label("query").Changed() {
			diagnosticExecute(t, a, "filter", `{"query":"`+edit.Value+`"}`)
		}
	}, 260, 70)
	if err := tt.Click("query"); err != nil {
		t.Fatal(err)
	}
	before := a.commands.Len()
	replace = true
	tt.Type("late")
	if a.logs.State.Query() != "" || !a.logs.Console().FromOperations || a.logs.Console().Action != record.ActionID || a.commands.Len() != before+1 {
		t.Fatal("old input crossed operation log scope", a.logs.State.Query())
	}
	if r := waitReadLifecycle(t, a, q, opened); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	if err := tt.Click("query"); err != nil {
		t.Fatal(err)
	}
	tt.Type("first")
	tt.Type("second")
	if a.logs.State.Query() != "firstsecond" || !tt.Focused("query") {
		t.Fatal("normal log filter edits lost client", a.logs.State.Query())
	}
}

// Mount the actual isolated value component; the fixture owns Core event mapping.
func renderTextValueForTest(c *ui.Context, a *App, key, value string) viewui.TextEdit {
	decoration := viewui.TextDecoration{Decorated: a.paint(c).Decorated("input.border")}
	if decoration.Decorated {
		decoration.Border = a.paint(c).Widget("input.border")
	}
	edit := viewui.TextInput(c, key, a.textLifetime(key), value, decoration)
	a.registerNativeInput(key, edit.Element)
	return edit
}
