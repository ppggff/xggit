package commandaudit

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixedToolbarKeysIgnoreCommandState(t *testing.T) {
	for _, tc := range []struct {
		key     string
		blocked bool
	}{
		{`"open"`, false},
		{`v.Token+":open"`, true},
		{`struct{ Token, Slot string }{v.Token, "open"}`, true},
		{`struct{ Scene, Slot string }{v.Scene, "open"}`, false},
		{`fmt.Sprintf("%s:%t", slot, v.Disabled)`, true},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "runtime.go", "package blameui\nfunc toolbar(){ key := "+tc.key+"; c.Key(key) }", 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		fixedToolbarKeys(&r, "internal/blameui/runtime.go", f)
		if (len(r.Violations) > 0) != tc.blocked {
			t.Fatal(tc.key, r.Violations)
		}
	}
}

const fixture = `package app
import u "github.com/egoist/mygo/ui"
func render(c *u.Context) {
 if report.Open { a.invokeCommand("demo.open", "button", args) }
}
func exampleCommandDefinitions() []definition {
 def := func(id, title string) definition { return definition{ID:"demo."+id} }
 return []definition{def("open", "Open")}
}
`

func writeSource(t *testing.T, root, name, source string) {
	t.Helper()
	if path := samplePath(name); path != "internal/app/"+name {
		writeFile(t, filepath.Join(root, "internal/app", name), "package app\n")
		writeFile(t, filepath.Join(root, path), source)
		return
	}
	writeFile(t, filepath.Join(root, "internal/app", name), source)
}

func samplePath(name string) string {
	if dir := os.Getenv(movedSources); dir != "" && !hostFile(name) {
		return dir + "/" + name
	}
	return "internal/app/" + name
}

// hostFile reports whether a sample stands for a real file. Rules about that
// file name it, and change together with its place.
func hostFile(name string) bool {
	_, err := os.Stat(filepath.Join("../app", name))
	return err == nil || strings.HasPrefix(name, "../")
}

func writeFile(t *testing.T, path, source string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
}

func reviewed(r Report) Policy {
	p := Policy{Version: 1, Functions: map[string]Review{}, Commands: map[string]CommandReview{}}
	for _, f := range r.Functions {
		p.Functions[f.Key] = Review{f.Digest, "command-entry", "fixture dispatch was explicitly reviewed"}
	}
	for _, c := range r.Commands {
		p.Commands[c.ID] = CommandReview{Route: "dedicated", Reason: "fixture explicit command", Handler: c.Handler, Admission: c.Admission, Undo: c.Undo, Availability: c.Availability, State: c.State, Result: c.Result}
	}
	return p
}

func TestReviewGateRejectsNewOrChangedInteractions(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "view.go", fixture)
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Functions) != 2 || len(r.Commands) != 1 || r.Commands[0].ID != "demo.open" {
		t.Fatalf("unexpected fixture inventory: %+v", r)
	}
	p := reviewed(r)
	if issues := Check(r, p); len(issues) != 0 {
		t.Fatal(issues)
	}
	for _, tc := range []struct{ name, source string }{
		{"existing-intent-direct-write", strings.Replace(fixture, `a.invokeCommand("demo.open", "button", args)`, `a.settings = true`, 1)},
		{"new-event-function", fixture + "\nfunc newlyAdded() { if button.Clicked() { a.settings = true } }\n"},
		{"new-command", strings.Replace(fixture, `def("open", "Open")`, `def("open", "Open"), def("new", "New")`, 1)},
		{"new-context-function", fixture + "\nfunc another(c *u.Context) { helper() }\n"},
		{"native-menu-factory", fixture + "\nfunc menuFactory() item { return item{Click: func() { a.settings = true }} }\n"},
		{"removed-event", strings.Replace(fixture, "func render(c *u.Context)", "func renamed(c *u.Context)", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeSource(t, root, "view.go", tc.source)
			next, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if issues := Check(next, p); len(issues) == 0 {
				t.Fatal("unreviewed change escaped the boundary gate")
			}
		})
	}
}

func TestMountedFileTreeCannotBeResetByRefreshingReviews(t *testing.T) {
	for _, source := range []string{
		`func loadFiles(p *page) { p.tree = u.OutlineState[string]{} }`,
		`func helper(p *page) { *(&p.tree) = empty }`,
		`func rememberDetail(p *page) { p.tree = u.OutlineState[string]{} }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "app.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		issues := Check(r, reviewed(r))
		if !strings.Contains(strings.Join(issues, "\n"), "mounted file tree replaced wholesale") {
			t.Fatal("destructive reset can be blessed by a review digest", issues)
		}
	}
	root := t.TempDir()
	writeSource(t, root, "detail_state.go", `package app
func rememberDetail(p *page) { snapshot := *p; snapshot.tree = u.OutlineState[string]{}; p.detail.shown = &snapshot }
`)
	r, err := Scan(root)
	if err != nil || len(Check(r, reviewed(r))) != 0 {
		t.Fatal("detached detail copy was rejected", err, r.Violations)
	}
}

func TestCommentsAndLineMovementDoNotInvalidateReview(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "view.go", fixture)
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	writeSource(t, root, "view.go", "// source heading\n\n"+strings.Replace(fixture, "func render", "// comment\n\nfunc render", 1))
	next, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if issues := Check(next, reviewed(r)); len(issues) != 0 {
		t.Fatal(issues)
	}
}

func TestReviewNeedsClassificationAndReason(t *testing.T) {
	r := Report{Version: 1, Functions: []Function{{Key: "function", Digest: "digest"}}, Commands: []Command{{ID: "demo"}}}
	p := reviewed(r)
	p.Functions["function"] = Review{Digest: "digest", Kind: "unreviewed", Reason: "pending"}
	p.Commands["demo"] = CommandReview{Route: "compatibility"}
	if issues := Check(r, p); len(issues) != 2 {
		t.Fatal(issues)
	}
	p = reviewed(r)
	p.Functions["removed"] = Review{Digest: "x", Kind: "component", Reason: "obsolete"}
	p.Commands["removed"] = CommandReview{Route: "query", Reason: "obsolete"}
	if issues := Check(r, p); len(issues) != 2 {
		t.Fatal(issues)
	}
}

func TestKnownBypassesCannotBeBlessedByUpdatingHashes(t *testing.T) {
	for _, source := range []string{
		`func (a *App) view(c *u.Context){a.prefs.Sidebar=42}`,
		`func (a *App) activityPanel(c *u.Context){a.activity.open=false}`,
		`func (a *App) searchRecordsButton(c *u.Context){u.Popover(c,button,&panel.open,build)}`,
		`func readingFindPanel(c *u.Context){f.Next()}`,
		`func (a *App) mermaidViewWithCopier(c *u.Context){u.Segmented(c,&state.mode,"Graph","Source")}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Violations) == 0 || len(Check(r, reviewed(r))) == 0 {
			t.Fatal("source violation was blessed by matching review hashes", source)
		}
	}
}

func TestPolicyRejectsUnknownFieldsAndTrailingDocuments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reviews.json")
	for _, text := range []string{`{"version":1,"ignored":true}`, `{"version":1} {"version":1}`} {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadPolicy(path); err == nil {
			t.Fatal("invalid review policy accepted")
		}
	}
}

func TestGlobalUICallbackNeedsNamedAdapter(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "view.go", fixture+"\nvar hidden = func(c *u.Context) { a.settings = true }\n")
	if _, err := Scan(root); err == nil || !strings.Contains(err.Error(), "named reviewed adapter") {
		t.Fatalf("global callback escaped review: %v", err)
	}
}

func TestSnapshotAndRecoveryAreClassifiedNotExecuted(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "view.go", fixture+"\nfunc (a *App) applyAuxiliary() { a.settings = true }\n")
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	p := reviewed(r)
	for _, f := range r.Functions {
		if f.Boundary == "execution" {
			p.Functions[f.Key] = Review{f.Digest, "execution", "dispatcher; not an interaction callback"}
		}
	}
	if issues := Check(r, p); len(issues) != 0 {
		t.Fatal(issues)
	}
	// Auditing only parses source; it never interprets the assignment above,
	// submits saved commands, starts Git/SSH, or changes application settings.
	if _, err := json.Marshal(r); err != nil {
		t.Fatal(err)
	}
}

func TestRepositoryCommandBoundariesReviewed(t *testing.T) {
	root, err := FindRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	p, err := LoadPolicy(filepath.Join(root, "internal/commandaudit/reviews.json"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range Check(r, p) {
		t.Error(issue)
	}
}

func TestFindRootFromPackageWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "view.go", fixture)
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module xggit\n\ngo 1.27.1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := FindRoot(filepath.Join(root, "internal/app"))
	if err != nil || got != root {
		t.Fatalf("package cwd cannot locate source root: %q, %v", got, err)
	}
	if _, err := FindRoot(t.TempDir()); err == nil {
		t.Fatal("non-source directory accepted")
	}
}

func TestReadingDomainCannotImportOrReceiveWritableAuthority(t *testing.T) {
	for _, source := range []string{
		`package diffreading; import hidden "os"; func helper() { hidden.Remove("state") }`,
		`package diffreading; import hidden "github.com/egoist/mygo/ui"; func helper() { _ = hidden.LightTheme }`,
		`package diffreading; import "xggit/internal/app"; var owner app.App`,
		`package diffreading; func helper(publish func()) { publish() }`,
		`package diffreading; type capability interface { Execute() }; func helper(v capability) { v.Execute() }`,
		`package diffreading; type state struct { Context string }; func helper(v *state) { v.Context = "full" }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/diffreading")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "helper.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		// A newly refreshed review manifest must not approve these violations.
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("reading domain gained writable authority", source)
		}
	}
}

func TestSnapshotsCannotSubmitCommandsOrSavePendingFocus(t *testing.T) {
	for _, source := range []string{
		`func (a *App) restoreCommandPanel() { a.ExecuteUICommand(req) }`,
		`func (a *App) restoreCommandPanel() { a.invokeCommand("ui.state", "restore", args) }`,
		`func (a *App) workspaceSnapshot() { a.userOperation("focus", "saved", owner, run) }`,
		`func (a *App) workspaceSnapshot() { snapshot.Focus = a.keyboard.pending }`,
		`func (a *App) restorePanels() { a.ExecuteUICommand(req) }`,
		`func pageSnapshot(p *page) { a.invokeCommand("app.restart", "restore", args) }`,
		`func captureReading(p *page) { later(func(){ a.ExecuteUICommand(req) }) }`,
		`func restoreReadingPreview(p *page) { a.userOperation("open", "saved", owner, run) }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("snapshot command replay was approved by a refreshed review", source)
		}
	}
}

func TestThemeDomainCannotImportOrAliasWritableAuthority(t *testing.T) {
	for _, source := range []string{
		`package themeedit; import "os"; func helper(){os.Remove("settings")}`,
		`package themeedit; import "xggit/internal/app"; var owner app.App`,
		`package themeedit; import "github.com/egoist/mygo/ui"; var native ui.Color`,
		`package themeedit; type Authority = func(); type State struct { Publish Authority }; func helper(s State){s.Publish()}`,
		`package themeedit; type Authority interface{Execute()}; type State struct{Owner Authority}`,
		`package themeedit; type State struct{Editor *Draft}; type Draft struct{Color string}`,
		`package themeedit; type State struct{Hidden any}`,
		`package themeedit; type State struct{Hidden error}`,
		`package themeedit; type State struct{Data map[any]string}`,
		`package themeedit; import "fmt"; func helper(owner fmt.State){owner.Write(nil)}`,
		`package themeedit; import . "fmt"; func helper(owner State){owner.Write(nil)}`,
		`package themeedit; type Hidden = any; func helper(owner Hidden){}`,
		`package themeedit; func helper[T comparable](owner T){}`,
		`package themeedit; var Publish func(); func helper(){Publish()}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/themeedit")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "helper.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("theme domain authority blessed by fresh manifest", source)
		}
	}
}

func TestRetiredThemeMutationCannotBeApproved(t *testing.T) {
	for _, source := range []string{
		`func (a *App) saveThemeDraft(){a.prefs.Theme="draft"}`,
		`func (a *App) helper(){a.changeThemeDraft(name,role,color)}`,
		`func (a *App) themeCommand(id string){switch id {case "theme.preview":run()}}`,
		`func (a *App) importTheme(path string){run()}`,
		`func (a *App) helper(){a.editTheme(target,false)}`,
		`func (a *App) helper(){a.exportFile(name,produce)}`,
		`func writeExport(path string,data []byte){run()}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("retired theme mutation blessed by refreshed review", source)
		}
	}
}

func TestCandidateDomainsCannotReceiveExecutionAuthority(t *testing.T) {
	for _, domain := range []string{"versionfiles", "fuzzymatch", "repopath", "catalogstate"} {
		for _, body := range []string{
			`import "os"; func helper(){os.Remove("workspace")}`,
			`import "xggit/internal/gitread"; func helper(r *gitread.Repo){r.Tree(nil,"HEAD")}`,
			`type State struct { Publish func() }; func helper(s State){s.Publish()}`,
			`import "fmt"; type State struct { Owner fmt.State }`,
			`type State struct { Owner any }`,
			`var Publish func(); func helper(){Publish()}`,
		} {
			root := t.TempDir()
			writeSource(t, root, "view.go", fixture)
			dir := filepath.Join(root, "internal", domain)
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "helper.go"), []byte("package "+domain+"; "+body), 0600); err != nil {
				t.Fatal(err)
			}
			r, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if issues := Check(r, reviewed(r)); len(issues) == 0 {
				t.Fatal("candidate calculation gained execution authority", domain, body)
			}
		}
	}
}

func TestRepositoryReaderCannotReceivePublicationAuthority(t *testing.T) {
	for _, body := range []string{
		`import "os"; func helper(){os.WriteFile("settings",nil,0600)}`,
		`import "github.com/egoist/mygo/ui"; func helper(c *ui.Context){}`,
		`func helper(publish func()){publish()}`,
		`type Hidden=func(); type Request struct{Publish Hidden}`,
		`import "fmt"; func helper(owner fmt.State){owner.Write(nil)}`,
		`type Request struct{Owner any}`,
		`type Request struct{Owner error}`,
		`var Publish func(); func helper(){Publish()}`,
		`func helper[T comparable](owner T){}`,
		`import ("xggit/internal/graph"; "xggit/internal/gitread"); type PreviousWindow struct { Commits []gitread.Commit; Positions graph.CommitIndex }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/historyread")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "helper.go"), []byte("package historyread; "+body), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("reader accepted writable publication authority", body)
		}
	}
}

func TestPreviousWindowAcceptsOnlyConcreteCommitPositions(t *testing.T) {
	for _, field := range []string{"*graph.CommitIndex", "gitread.SummaryPositions", "interface{ Lookup(string) (int, bool) }", "graph.CommitIndex; Apply func()", "graph.CommitIndex; Owner any"} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/historyread")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		body := `package historyread; import ("xggit/internal/graph"; "xggit/internal/gitread"); type PreviousWindow struct { Commits []gitread.Commit; Positions ` + field + ` }`
		if err := os.WriteFile(filepath.Join(dir, "window.go"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("accepted arbitrary previous-window authority", field)
		}
	}
}

func TestRetiredVersionFileExecutionAndPaintWritesCannotBeApproved(t *testing.T) {
	for _, body := range []string{
		`func (a *App) versionFileCommand(id string){run()}`,
		`func (a *App) openFixedFilePage(){run()}`,
		`func (a *App) helper(){a.loadVersionFiles()}`,
		`func (a *App) helper(){a.closeVersionFiles()}`,
		`func (a *App) restoreVersionFiles(){a.ExecuteUICommand(req)}`,
		`func (a *App) versionFilesView(c *ui.Context){v:=&a.versionFiles;v.Selected="file"}`,
		`func (a *App) versionFilesView(c *ui.Context){v:=&a.versionFiles;v.State.Query="changed"}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("retired picker execution/paint write blessed", body)
		}
	}
}

func TestRetiredPanelExecutionCannotBeApproved(t *testing.T) {
	for _, source := range []string{
		`func (a *App) beginSettings() { a.settings = true }`,
		`func (a *App) helper() { a.openSSHDialog() }`,
		`func (a *App) applyUICommand(id string) { switch id { case "commands.open": run() } }`,
		`func (a *App) diagnosticCommand(id string) { switch id { case "diagnostics.settings": run() } }`,
		`func (a *App) executeNavigator(id string) { switch id { case "updates": run() } }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("retired panel execution blessed by refreshed review", source)
		}
	}
}

func TestRetiredConfigurationExecutionCannotBeApproved(t *testing.T) {
	for _, body := range []string{
		`func (a *App) verifyStartupGit(){a.ExecuteUICommand(req)}`,
		`func (a *App) startGitProbe(){run()}`,
		`func (a *App) sshOpenView(c *ui.Context){a.stopSSHDialogJobs()}`,
		`func (a *App) applySettingsCommand(){run()}`,
		`func (a *App) applySettings(){run()}`,
		`func (a *App) helper(){a.probeSSH(args)}`,
		`func (a *App) helper(){a.sshProbeCanceled()}`,
		`func (a *App) applyUICommand(id string){switch id {case "git.probe":run()}}`,
		`func (a *App) applyUICommand(id string){switch id {case "settings.apply":run()}}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("retired configuration execution approved", body)
		}
	}
}

func TestRetiredCatalogPanelExecutionAndPaintWritesCannotBeApproved(t *testing.T) {
	for _, body := range []string{
		`func (a *App) openCatalog(){run()}`,
		`func (a *App) helper(){a.openCatalog()}`,
		`func (a *App) catalogCommand(id string){switch id{case "catalog.open":run()}}`,
		`func (a *App) profileCommand(id string){switch id{case "catalog.section":run()}}`,
		`func (a *App) catalogEditor(c *u.Context){p:=&a.catalog.panel;p.Selected="changed"}`,
		`func (a *App) catalogEditor(c *u.Context){d:=a.catalogDraftFor("new");draw(d)}`,
		`func (a *App) profileEditor(c *u.Context){d:=a.profileDraftFor("execution","new");draw(d)}`,
		`func (a *App) catalogView(c *u.Context){a.catalog.job.Stop()}`,
		`func (a *App) catalogHomeEntries(){a.catalog.panel.Query=""}`,
		`func (a *App) catalogCall(){a.catalog.job.err="bad"}`,
		`func (a *App) installCatalogPanelSnapshot(){a.ExecuteUICommand(req)}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("retired catalog execution/paint bypass blessed", body)
		}
	}
}

func TestRetiredSharedProfileExecutionCannotBeApproved(t *testing.T) {
	for _, body := range []string{
		`func (a *App) saveConnection(){run()}`,
		`func (a *App) saveExecution(){run()}`,
		`func (a *App) helper(){a.finishProfile("execution","old","new")}`,
		`func (a *App) profileCommand(id string){switch id{case "connection.configure":run()}}`,
		`func (a *App) catalogCommand(id string){switch id{case "execution.remove":run()}}`,
		`func (a *App) validateProfileCommand(id string){switch id{case "execution.configure":run()}}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("retired profile execution blessed", body)
		}
	}
}
func TestProfileTargetPlannerCannotAcquireExecutionAuthority(t *testing.T) {
	for _, planner := range []string{"execution_targets.go", "order_plan.go"} {
		for _, body := range []string{
			`import "os"; func helper(){os.Remove("workspace")}`,
			`import "xggit/internal/gitread"; func helper(r *gitread.Repo){r.Tree(nil,"HEAD")}`,
			`type Target struct{Publish func()};func helper(p Target){p.Publish()}`,
			`type Target struct{Owner any}`,
			`var Publish func();func helper(){Publish()}`,
		} {
			root := t.TempDir()
			writeSource(t, root, "view.go", fixture)
			dir := filepath.Join(root, "internal/repocatalog")
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, planner), []byte("package repocatalog; "+body), 0600); err != nil {
				t.Fatal(err)
			}
			r, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if issues := Check(r, reviewed(r)); len(issues) == 0 {
				t.Fatal("profile planner accepted authority", body)
			}
		}
	}
}

func TestUIAdaptersCannotAcquireInternalClosingSnapshots(t *testing.T) {
	for _, body := range []string{
		`func (a *App) catalogEditor(c *u.Context){p:=a.captureSessionState();draw(p)}`,
		`func (a *App) helperView(c *u.Context){a.persistCatalogClosingSnapshot(plan)}`,
		`func (a *App) helperView(c *u.Context){publish:=a.installCatalogClosingSnapshot;publish(plan)}`,
		`func (a *App) helperView(c *u.Context){button.OnClick(func(){a.prepareCatalogClosingSnapshot(targets)})}`,
		`func (a *App) helperView(c *u.Context){snapshot:=a.captureSessions;button.OnClick(snapshot)}`,
		`func (a *App) helperView(c *u.Context){release:=releaseCatalogClosedSessions;button.OnClick(func(){release(plan)})}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("UI acquired internal snapshot authority", body)
		}
	}
}

func TestRetiredCatalogClosureCannotBeApproved(t *testing.T) {
	for _, body := range []string{
		`func (a *App) closeCatalog(){run()}`,
		`func (a *App) helper(){a.closeCatalog()}`,
		`func (a *App) catalogCommand(id string){switch id{case "catalog.remove":run()}}`,
		`func (a *App) applyUICommand(id string){switch id{case "catalog.close":run()}}`,
		`func (a *App) validateCatalogCommand(id string){switch id{case "catalog.restore":run()}}`,
		`func (a *App) helperView(c *u.Context){write:=a.applyCatalogClosure;button.OnClick(func(){write(exec,plan)})}`,
		`func (a *App) helperView(c *u.Context){draw(a.catalogClosureTargets(id,ref))}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("retired closure or writable UI capability blessed", body)
		}
	}
}

func TestCatalogActivationCannotRegainFallbackOrUICapability(t *testing.T) {
	for _, body := range []string{
		`func (a *App) catalogCommand(id string){switch id{case "catalog.activate":run()}}`,
		`func (a *App) applyUICommand(id string){switch id{case "catalog.activate":run()}}`,
		`func (a *App) helperView(c *u.Context){publish:=a.installCatalogActivation;button.OnClick(func(){publish(exec,prepared)})}`,
		`func (a *App) helperView(c *u.Context){construct:=newRepositorySession;draw(construct(read))}`,
		`func (a *App) helperView(c *u.Context){copy:=cloneCatalogReading;draw(copy(snapshot))}`,
		`func (a *App) helperView(c *u.Context){button.OnClick(func(){a.applyCatalogActivation(exec)})}`,
		`func (a *App) restorePanels(){a.applyCatalogActivation(exec)}`,
		`func (a *App) workspaceSnapshot(){activate:=a.prepareCatalogActivation;activate(args)}`,
		`func (a *App) helperView(c *u.Context){plan:=a.resolveCatalogWrite;button.OnClick(func(){plan(id,args)})}`,
		`func (a *App) restorePanels(){prepare:=a.resolveCatalogWrite;prepare(id,args)}`,
		`func (a *App) helperView(c *u.Context){save:=a.publishCatalogWrite;button.OnClick(func(){save(exec,next,ref)})}`,
		`func (a *App) restorePanels(){a.publishCatalogWrite(exec,next,ref)}`,
		`func (a *App) helperView(c *u.Context){draw(a.prepareObservedCatalogWrite(plan,repo))}`,
		`func (a *App) helperView(c *u.Context){resolve:=catalogSourceExecutor;draw(resolve(snapshot,ref,defaults))}`,
		`func (a *App) helperView(c *u.Context){executor:=a.catalogExecutor;draw(executor(location))}`,
		`func (a *App) helperView(c *u.Context){read:=a.loadTag;button.OnClick(func(){read(page)})}`,
		`func (a *App) startCatalogSave(id string,args Args){run()}`,
		`func (a *App) moveCatalogEntry(key,direction string){run()}`,
		`func (a *App) activateCatalog(key string){run()}`,
		`func (a *App) reloadCatalogSessions(ref Ref){run()}`,
		`func (a *App) openConfigured(path string,endpoint *Endpoint,catalogIntent ...bool){run()}`,
		`func helper(){app.openConfigured(path,endpoint,true)}`,
		`func (a *App) applyUICommand(id string){switch id{case "catalog.add":run()}}`,
		`func (a *App) profileCommand(id string){switch id{case "catalog.edit":run()}}`,
		`func (a *App) helperView(c *u.Context){read:=a.loadDirectoryTree;button.OnClick(func(){read(page)})}`,
		`func (a *App) helperView(c *u.Context){follow:=a.continueCatalogWrite;button.OnClick(func(){follow(exec)})}`,
		`func (a *App) helperView(c *u.Context){apply:=a.installCatalogReload;button.OnClick(func(){apply(exec,target,prepared)})}`,
		`func (a *App) restoreSession(){reload:=a.installCatalogReload;reload(exec,target,prepared)}`,
		`func (a *App) restorePanels(){apply:=a.applyCatalogWrite;apply(exec)}`,
		`func (a *App) helperView(c *u.Context){lease:=a.trackCatalogReloadTask;button.OnClick(func(){lease(exec,job)})}`,
		`func (a *App) helperView(c *u.Context){owner:=catalogReloadTaskTarget;draw(owner(plan,job))}`,
		`func (a *App) helperView(c *u.Context){plan:=a.resolveCatalogSource;button.OnClick(func(){plan(id,args)})}`,
		`func (a *App) helperView(c *u.Context){owner:=a.catalogSourceOwnersValid;draw(owner(plan))}`,
		`func (a *App) restorePanels(){source:=a.resolveCatalogSource;source(id,args)}`,
		`func (a *App) helperView(c *u.Context){reload:=a.startCatalogReload;button.OnClick(func(){reload(exec,plan,binding)})}`,
		`func (a *App) helperView(c *u.Context){read:=a.beginCatalogReloadReading;button.OnClick(func(){read(exec,plan,target)})}`,
		`func (a *App) restoreSession(){read:=a.beginCatalogReloadReading;read(exec,plan,target)}`,
		`func (a *App) helperView(c *u.Context){plan:=a.prepareObservedCatalogSource;button.OnClick(func(){plan(intent,repo)})}`,
		`func (a *App) restorePanels(){plan:=a.prepareObservedCatalogSource;plan(intent,repo)}`,
		`func (a *App) helperView(c *u.Context){capture:=captureSessionReading;draw(capture(session))}`,
		`func (a *App) helperView(c *u.Context){prepare:=prepareCatalogSourceReading;draw(prepare(snapshot,repo))}`,
		`func (a *App) helperView(c *u.Context){prepare:=a.prepareCatalogSourceInstallation;draw(prepare(plan,read,catalog,ref))}`,
		`func (a *App) restorePanels(){prepare:=a.prepareCatalogSourceInstallation;prepare(plan,read,catalog,ref)}`,
		`func (a *App) helperView(c *u.Context){valid:=a.catalogSourceValid;draw(valid(plan))}`,
		`func (a *App) profileCommand(){run()}`,
		`func (a *App) validateProfileCommand(){run()}`,
		`func (a *App) configureSource(){run()}`,
		`func (a *App) beginProfileJob(){run()}`,
		`func (a *App) sourceCandidate(){run()}`,
		`func (a *App) replaceSourceSession(){run()}`,
		`func (a *App) catalogStoredDraft(){run()}`,
		`func (a *App) catalogApplyError(){run()}`,
		`func (a *App) applyUICommand(id string){switch id{case "repo.source.configure":run()}}`,
		`func (a *App) executeNavigator(id string){switch id{case "repo.source.select":run()}}`,
		`func (a *App) helperView(c *u.Context){capability:=a.resolveCatalogSourceLifecycle;button.OnClick(func(){capability(exec)})}`,
		`func (a *App) restorePanels(){capability:=a.resolveCatalogSourceLifecycle;capability(exec)}`,
		`func (a *App) helperView(c *u.Context){capability:=a.catalogSourceTaskGuard;button.OnClick(func(){capability(exec)})}`,
		`func (a *App) restorePanels(){capability:=a.catalogSourceTaskGuard;capability(exec)}`,
		`func (a *App) helperView(c *u.Context){capability:=a.applyCatalogSource;button.OnClick(func(){capability(exec)})}`,
		`func (a *App) restorePanels(){capability:=a.applyCatalogSource;capability(exec)}`,
		`func (a *App) helperView(c *u.Context){capability:=a.acceptCatalogSource;button.OnClick(func(){capability(exec)})}`,
		`func (a *App) restorePanels(){capability:=a.acceptCatalogSource;capability(exec)}`,
		`func (a *App) helperView(c *u.Context){capability:=a.publishCatalogSourceBinding;button.OnClick(func(){capability(exec)})}`,
		`func (a *App) restorePanels(){capability:=a.publishCatalogSourceBinding;capability(exec)}`,
		`func (a *App) helperView(c *u.Context){capability:=a.prepareCatalogSourcePanel;button.OnClick(func(){capability(exec)})}`,
		`func (a *App) restorePanels(){capability:=a.prepareCatalogSourcePanel;capability(exec)}`,
		`func (a *App) helperView(c *u.Context){capability:=a.installCatalogSource;button.OnClick(func(){capability(exec)})}`,
		`func (a *App) restorePanels(){capability:=a.installCatalogSource;capability(exec)}`,
		`func (a *App) helperView(c *u.Context){capability:=a.coordinateCatalogSource;button.OnClick(func(){capability(exec)})}`,
		`func (a *App) restorePanels(){capability:=a.coordinateCatalogSource;capability(exec)}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("activation fallback or UI authority blessed", body)
		}
	}
}

func TestLogConsoleDomainCannotGainWritableAuthority(t *testing.T) {
	for _, source := range []string{
		`package logconsole; import "os"; func read(){os.ReadFile("state")}`,
		`package logconsole; import "xggit/internal/diagnostic"; func read(){diagnostic.Default.Clear()}`,
		`package logconsole; type State struct{ Owner *Owner };type Owner struct{Value int}`,
		`package logconsole; type Capability interface{Publish()};type State struct{Commit Capability}`,
		`package logconsole; type State struct{Commit func()}`,
		`package logconsole; var mutable = 1`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/logconsole")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "state.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("log state authority was blessed by fresh manifest", source)
		}
	}
}

func TestFileListDomainCannotGainWritableAuthority(t *testing.T) {
	for _, source := range []string{
		`package filelist; import "os"; func read(){os.ReadFile("state")}`,
		`package filelist; import "xggit/internal/gitread"; type Options struct{ Repo gitread.Repo }`,
		`package filelist; type Options struct{ Owner *Owner };type Owner struct{Value int}`,
		`package filelist; type Change struct{Commit func()}`,
		`package filelist; var mutable = 1`,
		`package filelist; import "xggit/internal/workspacesnapshot"; func save(v workspacesnapshot.Workspace){}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/filelist")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "options.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("file list authority was blessed by fresh manifest", source)
		}
	}
}

func TestLogConsoleStateCannotRegainLegacyOrSnapshotExecution(t *testing.T) {
	for _, body := range []string{
		`func(a *App) helperView(c *u.Context){plan:=a.resolveDiagnosticConsole;button.OnClick(func(){plan(id,args)})}`,
		`func(a *App) helperView(c *u.Context){publish:=a.applyDiagnosticConsole;button.OnClick(func(){publish(exec,plan)})}`,
		`func(a *App) helperView(c *u.Context){install:=a.installDiagnosticConsole;button.OnClick(func(){install(plan)})}`,
		`func(a *App) restoreLogView(){prepare:=a.resolveDiagnosticConsole;prepare(id,args)}`,
		`func(a *App) restoreLogView(){install:=a.installDiagnosticConsole;install(plan)}`,
		`func(a *App) restorePanels(){publish:=a.applyDiagnosticConsole;publish(exec,plan)}`,
		`func(a *App) helperView(c *u.Context){prepare:=a.resolveDiagnosticRead;button.OnClick(func(){prepare(id,args,origin)})}`,
		`func(a *App) restoreLogView(){prepare:=a.resolveDiagnosticRead;prepare(id,args,origin)}`,
		`func(a *App) helperView(c *u.Context){capability:=a.applyDiagnosticRead;button.OnClick(func(){capability(exec,plan)})}`,
		`func(a *App) helperView(c *u.Context){capability:=a.publishDiagnosticRead;button.OnClick(func(){capability(exec,plan)})}`,
		`func(a *App) helperView(c *u.Context){capability:=a.installDiagnosticReadSnapshot;button.OnClick(func(){capability(exec,plan)})}`,
		`func(a *App) helperView(c *u.Context){capability:=diagnosticReadAuxiliary;button.OnClick(func(){capability(exec,plan)})}`,
		`func(a *App) restoreLogView(){capability:=a.applyDiagnosticRead;capability(exec,plan)}`,
		`func(a *App) restoreLogView(){capability:=a.publishDiagnosticRead;capability(exec,plan)}`,
		`func(a *App) restoreLogView(){capability:=readDiagnosticSnapshot;capability(exec,plan)}`,
		`func(a *App) restoreLogView(){read:=a.startDiagnosticSceneRead;read()}`,
		`func(a *App) restoreLogView(){own:=a.ownDiagnosticLifetime;own(store,epoch)}`,
		`func(a *App) restoreLogView(){install:=a.installDiagnosticPulse;install(scope,poll,now)}`,
		`func(a *App) restorePanels(){poll:=a.pulseDiagnosticLifetime;poll(scope,now)}`,
		`func(a *App) restorePanels(){own:=a.ownDiagnosticLifetime;own(store,epoch)}`,
		`func(a *App) helperView(c *u.Context){capture:=store.CaptureExport;button.OnClick(func(){capture(capability,now)})}`,
		`func(a *App) helperView(c *u.Context){write:=snapshot.WriteBundle;button.OnClick(func(){write(ctx,out)})}`,
		`func(a *App) helperView(c *u.Context){prepare:=a.resolveDiagnosticClipboard;button.OnClick(func(){prepare(args)})}`,
		`func(a *App) helperView(c *u.Context){prepare:=a.resolveDiagnosticExport;button.OnClick(func(){prepare(args)})}`,
		`func(a *App) restorePanels(){prepare:=a.resolveDiagnosticExport;prepare(args)}`,
		`func(a *App) restoreLogView(){capture:=store.CaptureExport;capture(capability,now)}`,
		`func(a *App) restoreLogView(){write:=snapshot.WriteBundle;write(ctx,out)}`,
		`func(a *App) exportFileStream(name string){run()}`,
		`func writeExportStream(ctx Context,path string){run()}`,
		`func(a *App) diagnosticExport(scope string){run()}`,
		`func(a *App) diagnosticBundle(ctx Context){run()}`,
		`func(a *App) writeDiagnosticBundle(ctx Context){run()}`,
		`func(a *App) diagnosticCommand(id string){switch id{case "diagnostics.copy":run()}}`,
		`func(a *App) diagnosticCommand(id string){switch id{case "diagnostics.export":run()}}`,
		`func(a *App) helperView(c *u.Context){jobs:=a.commandJobRefs;button.OnClick(func(){jobs()})}`,
		`func(a *App) helperView(c *u.Context){prepare:=a.resolveDiagnosticCancel;button.OnClick(func(){prepare(args)})}`,
		`func(a *App) helperView(c *u.Context){prepare:=a.resolveTaskCancel;button.OnClick(func(){prepare(args)})}`,
		`func(a *App) helperView(c *u.Context){prepare:=a.resolvePageCancel;button.OnClick(func(){prepare(args)})}`,
		`func(a *App) helperView(c *u.Context){execute:=a.applyTaskCancel;button.OnClick(func(){execute(exec)})}`,
		`func(a *App) helperView(c *u.Context){start:=a.newTaskCancelExecution;button.OnClick(func(){start(result,plan)})}`,
		`func(a *App) restorePanels(){prepare:=a.resolveDiagnosticCancel;prepare(args)}`,
		`func(a *App) restorePanels(){execute:=a.applyTaskCancel;execute(exec)}`,
		`func(a *App) restoreLogView(){submit:=a.cancelTaskFromUI;submit(request)}`,
		`func(a *App) restoreLogView(){submit:=a.cancelJobFromUI;submit(job)}`,
		`func(a *App) diagnosticCommand(id string){switch id{case "diagnostics.cancel":run()}}`,
		`func(a *App) beginDiagnostics(){run()}`,
		`func(a *App) prepareDiagnostics(){run()}`,
		`func(a *App) pulseDiagnostics(now Time){run()}`,
		`func(a *App) applyUICommand(id string){switch id{case "diagnostics.open":run()}}`,
		`func(a *App) diagnosticCommand(id string){switch id{case "diagnostics.refresh":run()}}`,
		`func(a *App) executeNavigator(id string){switch id{case "diagnostics":run()}}`,
		`func(a *App) helperView(c *u.Context){capability:=a.startDiagnosticSceneRead;button.OnClick(func(){capability()})}`,
		`func(a *App) helperView(c *u.Context){capability:=a.pulseDiagnosticLifetime;button.OnClick(func(){capability(life,now)})}`,
		`func(a *App) helperView(c *u.Context){capability:=a.ownDiagnosticLifetime;button.OnClick(func(){capability(store,epoch)})}`,
		`func(a *App) helperView(c *u.Context){capability:=a.releaseDiagnosticLifetime;button.OnClick(func(){capability()})}`,
		`func(a *App) helperView(c *u.Context){capability:=a.installDiagnosticPulse;button.OnClick(func(){capability(life,poll,now)})}`,
		`func(a *App) openDiagnosticDetail(record Record){run()}`,
		`func(a *App) applyDiagnosticFilter(args Args){run()}`,
		`func(a *App) diagnosticCommand(id string){switch id{case "diagnostics.select":run()}}`,
		`func(a *App) applyUICommand(id string){switch id{case "diagnostics.filter":run()}}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("log state fallback/UI/snapshot authority was blessed", body)
		}
	}
}

func TestLogExportAuthorityCannotEnterAppStateTypes(t *testing.T) {
	for _, decl := range []string{
		`type Projection struct { Snapshot d.ExportSnapshot }`,
		`type Projection struct { Snapshots []d.ExportSnapshot }`,
		`type Cut = d.ExportSnapshot`,
		`type Projection map[string]d.ExportSnapshot`,
		`type Projection struct { Read func()d.ExportSnapshot }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "projection.go", `package app
import d "xggit/internal/diagnostic"
`+decl)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("export capability type was blessed", decl)
		}
	}
}

func TestLogMaintenanceAuthorityCannotEnterUIHelpersOrRestore(t *testing.T) {
	for _, body := range []string{
		`func view(c *ui.Context){f:=a.resolveDiagnosticMaintenance;_ = f}`,
		`func helper(){f:=diagnostic.Default.CaptureMaintenance;_ = f}`,
		`func helper(){_ = a.commands.active.auxiliary.logMaintenance}`,
		`func view(c *ui.Context){c.Button("clear").OnClick(func(){a.commitDiagnosticMaintenance(e,v,nil)})}`,
		`func restorePanels(){_ = a.installDiagnosticMaintenance}`,
		`func restoreLogView(){_ = a.resolveDiagnosticMaintenance}`,
		`func cleanDiagnostics(){run()}`,
		`func refreshDiagnostics(){run()}`,
		`func (a *App) diagnosticCommand(id string){switch id{case "diagnostics.clean":run()}}`,
		`func (a *App) applyUICommand(id string){switch id{case "diagnostics.clean":run()}}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Check(r, reviewed(r)); len(issues) == 0 {
			t.Fatal("maintenance authority/old chain was blessed", body)
		}
	}
}

func TestLogMaintenanceTypesCannotBeHiddenInProjectionOrAliases(t *testing.T) {
	for _, decl := range []string{
		`type Projection struct { Scope d.MaintenanceScope }`,
		`type Projection struct { Leases []*d.MaintenanceLease }`,
		`type Alias = d.MaintenanceScope`,
		`type Projection map[string]*d.MaintenanceLease`,
		`type Projection struct { Read func()d.MaintenanceScope }`,
		`type Alias = diagnosticMaintenanceIntent`,
		`type Projection struct { Handoff *diagnosticMaintenanceHandoff }`,
	} {
		for _, file := range []string{"projection.go", "log_maintenance_commands.go"} {
			root := t.TempDir()
			writeSource(t, root, file, `package app; import d "xggit/internal/diagnostic"; `+decl)
			r, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if issues := Check(r, reviewed(r)); len(issues) == 0 {
				t.Fatal("maintenance state capability was blessed", file, decl)
			}
		}
	}
	root := t.TempDir()
	writeSource(t, root, "projection.go", `package app; type Projection struct { Intent *diagnosticMaintenanceIntent }`)
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(Check(r, reviewed(r))) == 0 {
		t.Fatal("local alias without an import escaped capability gate")
	}
}

func TestRetiredStoreMaintenanceCannotBeReintroduced(t *testing.T) {
	for _, method := range []string{"Clear", "Clean", "archive"} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		path := filepath.Join(root, "internal/diagnostic")
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "disk.go"), []byte(`package diagnostic; func (s *Store) `+method+`(){run()}`), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("retired Store chain was blessed", method)
		}
	}
}

func TestTitlebarExecutionCannotReturnThroughUIOrRestoration(t *testing.T) {
	for _, body := range []string{
		`func view(c *ui.Context){f:=a.resolveTitlebarSettings;_ = f}`,
		`func helper(){f:=a.coordinateToolbarUse;_ = f}`,
		`func helper(){_ = a.commands.active.auxiliary.titlebar}`,
		`func restorePanels(){_ = a.applyTitlebarSettings}`,
		`func restoreCommandPanel(){_ = withTitlebarConfiguration}`,
		`func configureToolbar(){run()}`,
		`func recordToolbarUse(){run()}`,
		`func (a *App) applyUICommand(id string){switch id{case "toolbar.configure":run()}}`,
		`func (a *App) applyUICommand(id string){switch id{case "activity.configure":run()}}`,
		`type Projection struct{ Intent *titlebarSettingsIntent }`,
		`type Alias = titlebarSettingsIntent`,
		`type Projection map[string]*titlebarSettingsIntent`,
		`type Projection struct{ Prepare func()*titlebarSettingsIntent }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("titlebar writing authority/old route blessed", body)
		}
	}
}

func TestTitlebarDomainCannotBorrowWritableAuthority(t *testing.T) {
	for _, source := range []string{
		`package titlebar; import "os"; func Plan(){os.Remove("settings")}`,
		`package titlebar; import "xggit/internal/app"; type State struct{ Owner app.App }`,
		`package titlebar; type State struct{ Apply func() }`,
		`package titlebar; type State struct{ Owner *Store }`,
		`package titlebar; var retained map[string]Use`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/titlebar")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "state.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("pure titlebar domain accepted authority", source)
		}
	}
}

func TestSettingsLoadCannotReplayTitlebarOrUserCommands(t *testing.T) {
	for _, body := range []string{`a.ExecuteUICommand(request)`, `_ = a.resolveTitlebarSettings`, `_ = a.coordinateToolbarUse`} {
		root := t.TempDir()
		writeSource(t, root, "app.go", fixture+"\nfunc (a *App) load(){"+body+"}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("settings load captured execution", body)
		}
	}
}

func TestUpdateCapabilitiesCannotEnterUIStateHelpersOrRestoration(t *testing.T) {
	for _, body := range []string{
		`func helper(){f:=a.updates.manager.Capture;_ = f}`,
		`func helper(){f:=a.resolveUpdateCheck;_ = f}`,
		`func helper(){ f:=func(){a.updates.checkControl.ApplyCheck(h,v)};_ = f}`,
		`func restorePanels(){_ = a.applyUpdateCheck}`,
		`func view(c *u.Context){_ = a.updates.backend}`,
		`func view(c *u.Context){_ = a.updates.checkControl.CurrentCheck(v)}`,
		`type Alias = control.Check`,
		`type Projection map[string]*control.Offer`,
		`type Projection struct{ control.Controller }`,
		`type Projection struct{ Run func()control.Run }`,
		`type Alias = updateCheckHost`,
		`type Projection struct{ updateHost }`,
		`var leaked control.Controller`,
		`func helper(){a.updates.checkControl = control.Controller{}}`,
		`func helper(){f:=a.updates.checkControl.PrepareCheck;_ = f}`,
		`func helper(){a.updates.checkControl.RequestCheckCancel(v)}`,
		`func helper(){a.updates.checkControl.ReleaseCheck(v)}`,
		`func helper(){a.updates.checkControl.ReleaseInstall(v, m)}`,
		`func helper(){a.updates.checkControl.RequestInstallCancel(v, "")}`,
		`func view(c *u.Context){_, _ = a.updates.checkControl.PrepareInstall(h, "", "")}`,
		`func view(c *u.Context){a.updates.checkControl.ApplyInstall(h, r, v)}`,
		`func restorePanels(){_ = updateHost{a}}`,
		`type Projection struct{ Build func()*updateBackend }`,
		`func helper(){f:=scope.Bind;_ = f}`,
		`func view(c *u.Context){_ = exec.NewNative}`,
		`func restorePanels(){_ = scope.Bind}`,
		`type Projection struct{ Scope store.Scope }`,
		`type Projection map[string]store.Scope`,
		`type Alias = exec.Native`,
		`type Projection struct{ Candidates []exec.Candidate }`,
		`type Projection struct{ Build func()exec.Checker }`,
		`func helper()exec.Checker{return nil}`,
		`func view(c *u.Context, runner exec.Checker){runner.Check(ctx)}`,
		`func restorePanels(s store.Scope){_ = s}`,
	} {
		root := t.TempDir()
		// Imports belong before fixture declarations in valid Go source.
		source := fixture + "\n" + body
		source = strings.Replace(source, "package app", "package app\nimport exec \"xggit/internal/updateexec\"\nimport store \"xggit/internal/selfupdate\"\nimport control \"xggit/internal/updatecontrol\"", 1)
		writeSource(t, root, "view.go", source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("update execution authority blessed", body)
		}
	}
}

func TestUpdateExecutorValuesAndDependencyStayRestricted(t *testing.T) {
	for _, source := range []string{
		`package updateexec; import "github.com/egoist/mygo/ui"; func show(c *u.Context){}`,
		`package updateexec; import "xggit/internal/app"; type Port struct{Owner app.App}`,
		`package updateexec; type RecoveryMetadata struct{ State map[string]string }`,
		`package updateexec; type RevealResult struct{ Owner *Native }`,
		`package updateexec; type Summary struct{ Candidate Candidate }`,
		`package updateexec; type Summary struct{ Bytes []byte }`,
		`package updateexec; type Summary struct{ Values map[string]string }`,
		`package updateexec; type Summary struct{ Run func() }`,
		`package updateexec; type InstallOutcome struct{ LastSaved *Transaction }`,
		`package updateexec; type InstallOutcome struct{ Stages []string }`,
		`package updateexec; type InstallOutcome struct{ LastSaved Transaction; Run func() }`,
		`package updateexec; type Transaction struct{ Payload map[string]string }`,
		`package updateexec; import "time"; type Transaction struct{ Created *time.Time }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/updateexec")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "native.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("update DTO or executor UI dependency blessed", source)
		}
	}
}

func TestUpdateCheckCannotRegainOldExecutionOrHideHelperInOwnerFile(t *testing.T) {
	for _, body := range []string{
		`func (a *App) checkUpdates(){}`, `func helper(){a.checkUpdates()}`,
		`func (a *App) applyUICommand(id string){switch id {case "updates.check": helper()}}`,
		`func helper(){_ = a.updates.backend}`, `func helper(){_ = a.resolveUpdateCheck}`,
		`func (a *App) applyUpdateCheck(c *u.Context){_ = scope.Bind}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "update_commands.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("update check bypass blessed", body)
		}
	}
}

func TestTaskSettlementCannotBecomeUIHelperOrRestoredExecution(t *testing.T) {
	for _, body := range []string{
		`func helper(){_ = a.runTask}`,
		`func helper(){_ = a.taskNamedCancellationCleanup}`,
		`func helper(){_ = func(){a.completeTask(j,1,publish,nil,cmdkernel.SettleCanceledTransaction)}}`,
		`func restorePanels(){_ = a.runTask}`,
		`func (a *App) runTask(c *u.Context){_ = a.completeTask}`,
		`func helper(){_ = applyTaskResult}`,
		`func helper(){_ = cmdkernel.SettleCanceledTransaction}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "app.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("task settlement authority leaked", body)
		}
	}
}

func TestReadSchedulerCannotCastAliasOrCaptureTransactionPolicy(t *testing.T) {
	for _, body := range []string{
		`a.runTask(e,parent,j,"","read",resources,cmdkernel.TaskCancellationPolicy(2),work)`,
		`policy:=cmdkernel.TaskCancellationPolicy(2);a.runTask(e,parent,j,"","read",resources,policy,work)`,
		`a.runTask(e,parent,j,"","read",resources,policyHelper(),work)`,
		`runner:=a.runTask;runner(j,"","read",resources,cmdkernel.TaskCancellationPolicy(2),work)`,
	} {
		root := t.TempDir()
		source := fixture + "\nfunc policyHelper()cmdkernel.TaskCancellationPolicy{return 2}\nfunc (a *App) startCatalogReload(){" + body + "}"
		writeSource(t, root, "catalog_reload_commands.go", source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("read scheduler gained transaction publication", body)
		}
	}
}

func TestUpdateInstallationCannotLeakToUIHelpersSnapshotsOrOldExecution(t *testing.T) {
	for _, body := range []string{
		`func view(c *u.Context){_ = a.updates.checkControl.CurrentInstall(v)}`,
		`func helper(){f:=a.applyUpdateInstall;_ = f}`,
		`func helper(){_ = func(){updateInstallHost{h,e,v}.Start(work)}}`,
		`func restorePanels(){_ = a.captureUpdateStateFiles}`,
		`type Alias = control.Install`, `type Alias = updateInstallHost`,
		`type Projection map[string]*control.Install`,
		`type Projection struct{ Result func()updateInstallAdmission }`,
		`var leaked *control.Install`,
		`var leaked = a.resolveUpdateInstall`,
		`type UIUpdateState struct{ Values map[string]string }`,
		`func (a *App) installUpdate(){}`,
		`func helper(){a.applyUpdateCancellation(tx)}`,
		`func helper(){a.taskNamedCancellationCleanup(j,path,kind,work)}`,
		`func helper(){a.updateStateFiles()}`,
		`func (a *App) applyUICommand(id string){switch id{case "updates.install":helper()}}`,
	} {
		root := t.TempDir()
		source := strings.Replace(fixture, "package app", "package app\nimport control \"xggit/internal/updatecontrol\"", 1)
		writeSource(t, root, "update_install_commands.go", source+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("installation boundary bypass blessed", body)
		}
	}
}

func TestInstallTaskCannotDropItsSettlementOrCaptureScheduler(t *testing.T) {
	for _, body := range []string{
		`a.runTask(e,parent,j,"","install",resources,cmdkernel.DiscardCanceledRead,work)`,
		`a.runTask(e,parent,j,"","install",resources,cmdkernel.TaskCancellationPolicy(2),work)`,
		`policy:=cmdkernel.SettleCanceledTransaction;a.runTask(e,parent,j,"","install",resources,policy,work)`,
		`runner:=a.runTask;runner(j,"","install",resources,cmdkernel.SettleCanceledTransaction,work)`,
	} {
		root := t.TempDir()
		writeSource(t, root, "update_install_commands.go", fixture+"\nfunc (h updateInstallHost) Start(){"+body+"}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("installation settlement policy bypass blessed", body)
		}
	}
}

func TestUpdateCancellationCannotLeakOwnershipOrReenterOldHandler(t *testing.T) {
	for _, body := range []string{
		`func view(c *u.Context){_ = a.prepareUpdateCancelTarget}`,
		`func helper(){_ = a.resolveUpdateCancel}`,
		`func helper(){_ = func(){a.applyUpdateCancelRequest(v,id)}}`,
		`func helper(){_ = a.lockUpdateCancellation}`,
		`func restorePanels(){_ = a.updateCancelGuard}`,
		`type Alias = updateCancelTarget`,
		`type Projection struct{ Cancel *updateCancelTarget }`,
		`type Projection map[string]updateCancelTarget`,
		`var shared *updateCancelTarget`,
		`var send = a.applyUpdateCancelRequest`,
		`func (a *App) cancelUpdate(){}`,
		`func helper(){a.cancelUpdate()}`,
		`func (a *App) applyUICommand(id string){switch id{case "updates.cancel":helper()}}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "update_cancel_commands.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("update cancel authority bypass blessed", body)
		}
	}
}

func TestNativeBundleToolsCannotDependOnUIOrSharedMetadata(t *testing.T) {
	for _, source := range []string{
		`package selfupdate;import "github.com/egoist/mygo/ui";func show(c *ui.Context){}`,
		`package selfupdate;import "xggit/internal/app";type Holder struct{App app.App}`,
		`package selfupdate;type Metadata struct{ Run func() }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/selfupdate")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bundle.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("native bundle execution boundary bypass blessed", source)
		}
	}
}

func TestRecoveryRevealCannotLeakAuthorityOrReenterOldExecution(t *testing.T) {
	for _, body := range []string{
		`func view(c *u.Context){_ = a.resolveUpdateRecovery}`,
		`func helper(){_ = func(){a.applyUpdateRecovery(e,v)}}`,
		`func helper(){_ = a.updates.revealControl}`,
		`func helper(){_ = a.updates.backend.revealer}`,
		`func helper(){_ = manager.CaptureRecovery}`,
		`func restorePanels(){_ = a.resolveUpdateRecovery}`,
		`func restorePanels(){_ = a.applyUpdateRecovery}`,
		`func (a *App) revealUpdateRecovery(){}`,
		`func helper(){a.revealUpdateRecovery()}`,
		`func (a *App) updateRecoveryAvailable(){}`,
		`func (a *App) applyUICommand(id string){switch id{case "updates.recovery.reveal":helper()}}`,
		`type Alias = control.Reveal`, `type Alias = updateRevealHost`,
		`type Projection struct{Recovery *control.Reveal}`,
		`type Projection map[string]control.RevealController`,
		`type Projection struct{Location store.RecoveryLocation}`,
		`type Projection struct{Port exec.Revealer}`,
		`var shared *control.Reveal`,
		`var send = a.applyUpdateRecovery`,
		`func (a *App) applyUpdateRecovery(c *u.Context){_ = scope.Bind}`,
	} {
		root := t.TempDir()
		source := strings.Replace(fixture, "package app", "package app\nimport store \"xggit/internal/selfupdate\"\nimport exec \"xggit/internal/updateexec\"\nimport control \"xggit/internal/updatecontrol\"", 1)
		writeSource(t, root, "update_recovery_commands.go", source+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("recovery reveal authority bypass blessed", body)
		}
	}
}

func TestRecoveryRevealTaskCannotHideOrDropActualSettlement(t *testing.T) {
	for _, body := range []string{
		`a.runTask(e,parent,j,"","reveal",resources,cmdkernel.DiscardCanceledRead,work)`,
		`a.runTask(e,parent,j,"","reveal",resources,cmdkernel.TaskCancellationPolicy(2),work)`,
		`policy:=cmdkernel.SettleCanceledTransaction;a.runTask(e,parent,j,"","reveal",resources,policy,work)`,
		`runner:=a.runTask;runner(j,"","reveal",resources,cmdkernel.SettleCanceledTransaction,work)`,
	} {
		root := t.TempDir()
		writeSource(t, root, "update_recovery_commands.go", fixture+"\nfunc (h updateRevealHost) Start(){"+body+"}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("recovery task settlement bypass blessed", body)
		}
	}
}

func TestUpdateHealthIsOwnedStartupLifecycleAndCannotReturnToPainting(t *testing.T) {
	for _, body := range []string{
		`func view(c *u.Context){a.startUpdateHealth()}`,
		`func view(c *u.Context){_ = a.finishWorkspaceStartup}`,
		`func helper(){_ = a.updates.health}`,
		`func helper(){_ = a.updates.healthGeneration}`,
		`func helper(){_ = func(){a.installUpdateHealth(v,actual,nil)}}`,
		`func helper(){_ = manager.Healthy}`,
		`func restorePanels(){a.startUpdateHealth()}`,
		`func restorePanels(){a.finishWorkspaceStartup()}`,
		`func restorePanels(){_ = a.releaseUpdateHealth}`,
		`func (a *App) updateHealth(){}`,
		`func helper(){a.updateHealth()}`,
		`type Alias = updateHealthLifetime`,
		`type Projection struct{ Health *updateHealthLifetime }`,
		`type Projection map[string]updateHealthLifetime`,
		`var shared *updateHealthLifetime`,
		`var start = a.startUpdateHealth`,
		`func (a *App) updateUIState(){a.startUpdateHealth()}`,
		`func (a *App) startUpdateHealth(c *u.Context){_ = scope.Bind}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "update_health_lifetime.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("health startup boundary bypass blessed", body)
		}
	}
	for _, tc := range []struct{ file, body string }{
		{"session.go", `func (a *App) nextOpen(){manager.Healthy(ctx,tx)}`},
		{"update_state.go", `func (a *App) updateUIState(){a.startUpdateHealth()}`},
		{"app.go", `func Run(){a.startUpdateHealth()}`},
	} {
		root := t.TempDir()
		writeSource(t, root, tc.file, fixture+"\n"+tc.body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("health narrow lifecycle exception became general write port", tc)
		}
	}
}

func TestNewUpdateDomainFilesAndRecoveryProjectionCannotHideAuthority(t *testing.T) {
	for _, tc := range []struct{ file, source string }{
		{"internal/selfupdate/new_lifecycle.go", `package selfupdate;import "github.com/egoist/mygo/ui";func run(c *ui.Context){}`},
		{"internal/selfupdate/new_lifecycle.go", `package selfupdate;import "xggit/internal/app";type State struct{Owner *app.App}`},
		{"internal/updatecontrol/new_fact.go", `package updatecontrol;type RevealFact struct{Bytes []byte}`},
		{"internal/updatecontrol/new_fact.go", `package updatecontrol;type RevealFact struct{Run func()}`},
		{"internal/updatecontrol/new_fact.go", `package updatecontrol;type InstallFact struct{Run func()}`},
		{"internal/app/new_view.go", `package app;import exec "xggit/internal/updateexec";var shared exec.Revealer`},
		{"internal/app/new_view.go", `package app;import store "xggit/internal/selfupdate";var shared store.RecoveryLocation`},
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		path := filepath.Join(root, tc.file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.ReplaceAll(tc.source, `\n`, "\n")), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("new update file or projection leaked authority", tc)
		}
	}
}

func TestApplicationProcessAuthorityCannotReachUIThroughNewPackages(t *testing.T) {
	for _, source := range []string{
		`package bridge;import "xggit/internal/appexec";func use(){_ = appexec.NewNative}`,
		`package bridge;import process "xggit/internal/appexec";type Projection struct{Plan process.Plan}`,
		`package bridge;import process "xggit/internal/appexec";var hidden=func(){_ = process.WaitForRestartParent}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		path := filepath.Join(root, "internal/new_ui_package/helper.go")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("new package captured process authority", source)
		}
	}
	for _, origin := range []string{"appexec", "selfupdate", "updateexec"} {
		for _, dependency := range []string{"github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor", "xggit/internal/app"} {
			root := t.TempDir()
			writeSource(t, root, "view.go", fixture)
			for file, source := range map[string]string{
				"internal/" + origin + "/process.go": `package execution;import "xggit/internal/hidden_bridge";func use(){bridge.Call()}`,
				"internal/hidden_bridge/bridge.go":   `package bridge;import "` + dependency + `";func Call(){}`,
			} {
				path := filepath.Join(root, file)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(source), 0600); err != nil {
					t.Fatal(err)
				}
			}
			r, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(Check(r, reviewed(r))) == 0 {
				t.Fatal("transitive execution/UI dependency approved", origin, dependency)
			}
		}
	}
}
func TestApplicationProcessResultsAndTargetsCannotLeakSharedState(t *testing.T) {
	for _, source := range []string{
		`package appexec;type Metadata struct{Target *string}`,
		`package appexec;type Metadata struct{Environment []string}`,
		`package appexec;type LaunchResult struct{Process *Native}`,
		`package appexec;type LaunchResult struct{Results map[string]bool}`,
		`package appexec;type LaunchResult struct{Wait func()}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		path := filepath.Join(root, "internal/appexec/process.go")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("process DTO leaked execution capability", source)
		}
	}
}

func TestFormalRestartCannotLeakThroughUIHelperSnapshotAliasOrOldDispatch(t *testing.T) {
	for _, body := range []string{
		`func view(c *u.Context){_ = a.applyRestart}`,
		`func helper(){_ = func(){a.restarts.authority.service.Launch(ctx,plan)}}`,
		`func helper(){_ = a.restarts}`,
		`func helper(){_ = a.resolveRestart}`,
		`func helper(){_ = a.prepareApplicationClose}`,
		`func helper(){_ = a.recordRestartWorkspaceRelease}`,
		`func helper(){_ = a.finishRestartAtQuit}`,
		`func helper(){_ = a.settleRestart}`,
		`func restorePanels(){_ = a.resolveRestart}`,
		`func restorePanels(){_ = a.prepareApplicationClose}`,
		`func workspaceSnapshot(){_ = a.initRestart}`,
		`func helper() *restartIntent{return nil}`,
		`type Alias = restartIntent`,
		`type Projection struct{Root *restartState}`,
		`type Projection map[string]*restartAuthority`,
		`type Projection struct{Plan process.Plan}`,
		`type Projection interface{Owner()process.Service}`,
		`var shared *restartIntent`,
		`var run = a.finishRestartAtQuit`,
		`func helper(){_ = port.Launch}`,
		`func helper(){_ = host.OnQuit}`,
		`func helper(){_ = host.RequestUpdateRelaunch}`,
		`func (a *App) applyRestart(){mygo.App.Relaunch()}`,
		`func (a *App) applyRestart(c *u.Context){_ = a.restarts}`,
		`func (a *App) restart(){}`,
		`func helper(){a.restart()}`,
		`func (a *App) applyUICommand(id string){switch id{case "app.restart":helper()}}`,
		`func (a *App) executeNavigator(id string){switch id{case "restart":helper()}}`,
	} {
		root := t.TempDir()
		source := strings.Replace(fixture, "package app", "package app\nimport process \"xggit/internal/appexec\"", 1)
		writeSource(t, root, "restart_commands.go", source+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("restart execution bypass blessed", body)
		}
	}
}
func TestRestartProjectionCannotPublishOrWriteBusinessState(t *testing.T) {
	for _, body := range []string{
		`func (a *App) restartUIState(){a.invokeCommand(id,source,args)}`,
		`func (a *App) restartUIState(){a.checkpoint(true)}`,
		`func (a *App) restartUIState(){a.restarts.current=nil}`,
		`func (a *App) restartProjectionToken(){v:=a.restarts.current;v.stage="changed"}`,
		`func (a *App) restartDisabled(){a.prefs.Font="changed"}`,
		`func (a *App) restartPending(){a.restarts.generation++}`,
		`type UIRestartState struct{Plan *restartIntent}`,
		`type restartSummary struct{Environment []string}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "restart_commands.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("restart query or projection leaked writes", body)
		}
	}
}
func TestNativeStartupBarrierAndRestartReceiptStoreCannotBeBypassed(t *testing.T) {
	for _, body := range []string{
		`func Run(){a.loadWorkspace();awaitRestartStartup()}`,
		`func Run(){openHiddenStore();awaitRestartStartup()}`,
		`func Run(){a.loadCatalog()}`,
		`func Run(){awaitRestartStartup();win.OnClosed(func(){a.actions.Close(ctx)})}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "app.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("startup or handoff lifetime bypass blessed", body)
		}
	}
	for _, body := range []string{
		`func helper(){awaitRestartStartup()}`,
		`var wait=awaitRestartStartup`,
		`func helper(){_ = process.WaitForRestartParent}`,
		`func helper(){_ = process.NewNative}`,
		`func (nativeRestartHost) OnQuit(c *u.Context){mygo.App.OnQuit(fn)}`,
	} {
		root := t.TempDir()
		source := strings.Replace(fixture, "package app", "package app\nimport process \"xggit/internal/appexec\"", 1)
		writeSource(t, root, "native_process_host.go", source+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("native execution helper bypass blessed", body)
		}
	}
}

func TestInverseAuthorityCannotLeakIntoUIHelpersOrRestore(t *testing.T) {
	for _, body := range []string{
		`func helper(){a.applyUndoReplay(e)}`,
		`func helper(){f:=a.prepareUndoMove;_ = f}`,
		`func helper(){_ = func(){a.installUndoHistoryState(v)}}`,
		`func restorePage(){a.applyUndoReplay(e)}`,
		`func helper() *undoReplayIntent{return nil}`,
		`type Alias = undoReplayIntent`,
		`type Projection struct{Root *undoReplayIntent}`,
		`var retained *undoReplayIntent`,
		`var publish = a.applyUndoReplay`,
		`func (a *App) applyUndoReplay(c *u.Context){}`,
		`func replayUndo(){}`,
		`func helper(){a.replayUndo(s,false)}`,
		`func helper(){j.undoDone=callback}`,
		`type undoFilterCheckpoint struct{}`,
		`func (a *App) applyUICommand(id string){switch id{case "history.undo":helper()}}`,
		`func (a *App) executeNavigator(id string){switch id{case "redo":helper()}}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "undo_commands.go", fixture+"\n"+body)
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(report, reviewed(report))) == 0 {
			t.Fatal("inverse execution bypass approved", body)
		}
	}
}

func TestInverseStateQueryCannotPublishOrLeakWrites(t *testing.T) {
	for _, body := range []string{
		`func (a *App) undoState(){a.checkpoint(true)}`,
		`func (a *App) undoState(){a.applyUndoReplay(e)}`,
		`func (a *App) undoState(){a.historyOwnerGuard(s,p)}`,
		`func (a *App) undoState(){s.undo.busy=true}`,
		`func (a *App) undoState(){s.undo.generation++}`,
		`func (a *App) undoState(){v:=s.undo;v.busy=true}`,
		`func (a *App) undoState(){a.prefs.Stars[key]=xs}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "undo_commands.go", fixture+"\n"+body)
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(report, reviewed(report))) == 0 {
			t.Fatal("inverse query write approved", body)
		}
	}
}

func TestPairedSnapshotPublicationHasExplicitOwners(t *testing.T) {
	for _, body := range []string{
		`func helper(){store.PreparePairedSnapshot(before,after,old,next)}`,
		`func helper(){_ = func(){store.ClearPairedSnapshot()}}`,
		`func helper(){f:=a.writePreferenceData;_ = f}`,
		`func restorePage(){store.PreparePairedSnapshot(before,after,old,next)}`,
		`func paint(c *u.Context){store.RecoverPairedSnapshot(data,settings)}`,
		`func (a *App) undoState(){store.ClearPairedSnapshot()}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "undo_commands.go", fixture+"\n"+body)
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(report, reviewed(report))) == 0 {
			t.Fatal("paired snapshot writer bypass approved", body)
		}
	}
}

func TestFavoritePairedDataCannotEscapeToHostHelperOrRestore(t *testing.T) {
	for _, body := range []string{
		`var captured = a.writePairedPreferenceSnapshot`,
		`var captured = markPairedSequenceEffect`,
		`var captured *pairedPreferenceSnapshot`,
		`func restorePage(){a.preparePairedPreferenceSnapshot(stored)}`,
		`func helper(){_ = func(){a.writePairedPreferenceSnapshot(pair)}}`,
		`func helper(){a.persistForwardFavorite(e,plan)}`,
		`func helper(){markPairedSequenceEffect(snapshot,result)}`,
		`func helper(){markSequenceStepEffect(snapshot,result)}`,
		`var captured = markSequenceStepEffect`,
		`type View struct{Pair *pairedPreferenceSnapshot}`,
	} {
		for _, file := range []string{"paired_preferences.go", "settings_host.go", "workspace_state.go"} {
			root := t.TempDir()
			writeSource(t, root, file, fixture+"\n"+body)
			report, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(Check(report, reviewed(report))) == 0 {
				t.Fatal("paired data/callback escape approved", file, body)
			}
		}
	}
}

func TestInversePayloadCannotBypassOriginalPublication(t *testing.T) {
	for _, tc := range []struct{ file, body string }{
		{"restore.go", `func restorePage(){s.pushUndo(payload)}`},
		{"settings_host.go", `func render(c *u.Context){f:=stageUndo;_ = f}`},
		{"undo.go", `func appliedHistoryFilter(){}`},
		{"undo_receipts.go", `func helper(){s.pushUndo(payload)}`},
		{"repository_preferences_commands.go", `func (a *App) applyRepositoryPreference(){stageUndo(e,s,payload)}`},
		{"repository_preferences_commands.go", `func (a *App) applyRepositoryPreference(){e.Kernel.Commit(g,f,func(){go stageUndo(e,s,payload)})}`},
		{"workspace_commands.go", `func (a *App) applyWorkspace(){e.Kernel.Commit(g,f,func(){x:=stageUndo;_ = x})}`},
	} {
		root := t.TempDir()
		writeSource(t, root, tc.file, fixture+"\n"+tc.body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("inverse payload bypass approved", tc.file, tc.body)
		}
	}
}

func TestWorkspaceInstallerCannotSubmitActionsOrWritePreferences(t *testing.T) {
	for _, body := range []string{
		`func (a *App) loadWorkspace(){a.ExecuteUICommand(req)}`,
		`func (a *App) loadWorkspace(){a.invokeCommand(id,source,args)}`,
		`func (a *App) loadWorkspace(){a.writePreferenceData(data)}`,
		`func (a *App) loadWorkspace(){store.PreparePairedSnapshot(before,after,old,next)}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "workspace_state.go", fixture+"\n"+body)
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(report, reviewed(report))) == 0 {
			t.Fatal("snapshot installer reentered business execution", body)
		}
	}
}

func TestSidebarPlanningCannotImportOrRetainExecutionAuthority(t *testing.T) {
	for _, source := range []string{
		`package sidebarstate;import "xggit/internal/app";type Snapshot struct{Owner app.App}`,
		`package sidebarstate;import "github.com/egoist/mygo/ui";func Prepare(c *ui.Context){}`,
		`package sidebarstate;import "os";func Prepare(){os.Remove("settings.json")}`,
		`package sidebarstate;type Snapshot struct{Owner *Store}`,
		`package sidebarstate;type Snapshot struct{Publish func()}`,
		`package sidebarstate;type Snapshot struct{Port interface{Execute()}}`,
		`package sidebarstate;var retained map[string]bool`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/sidebarstate")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "plan.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(report, reviewed(report))) == 0 {
			t.Fatal("sidebar planning borrowed authority", source)
		}
	}
}

func TestSidebarStateCannotLeakThroughUIHelpersRestoreOrOldDispatch(t *testing.T) {
	for _, body := range []string{
		`func paint(c *u.Context){a.applySidebarInteraction(e)}`,
		`func helper(){_ = a.resolveSidebarInteraction}`,
		`func helper(){_ = func(){a.applySidebarInteraction(e)}}`,
		`func restoreSession(){a.applySidebarInteraction(e)}`,
		`func helper() *sidebarInteractionIntent{return nil}`,
		`type Projection struct{ Intent *sidebarInteractionIntent }`,
		`var hidden = a.applySidebarInteraction`,
		`func sidebarNavigation(){}`,
		`func helper(){a.setSidebarExpanded(s,true)}`,
		`func (a *App) applyUICommand(id string){switch id {case "sidebar.navigate":helper()}}`,
		`func helper(){a.buildSidebarRows(s)}`,
		`func (a *App) sidebar(c *u.Context){_ = func(i int){_ = s.sidebarRows[i]}}`,
		`type sidebarInteractionSummary struct{State map[string]bool}`,
		`func (a *App) sidebarRowsSnapshot(s *session) ([]Row,*session){return nil,s}`,
		`func (a *App) sidebarRowsSnapshot(s *session){view:=s;a.buildSidebarRows(&view)}`,
		`func (a *App) sidebarRowsSnapshot(s *session){view:=*s;view.sidebar=s.sidebar;a.buildSidebarRows(&view)}`,
		`func (a *App) sidebarProjectionToken(s *session){s.current().sidebar=s.current().sidebar.WithCursor("")}`,
		`func (a *App) sidebarProjectionToken(s *session){a.repositoryPreferenceGuard(s)}`,
		`func (a *App) sidebarProjectionToken(s *session){s.sideCursor++}`,
		`func (a *App) sidebarProjectionToken(s *session){s.current().sidebar.Collapsed()[key]=true}`,
		`func helper(){f:=a.buildSidebarRows;f(s)}`,
		`func helper(){refs:=a.sortedRefs(s); refs[0]=replacement}`,
		`func helper(){_ = s.sidebarRefOrder}`,
		`func helper(){_ = s.referenceLookup().sidebarRefOrder}`,
		`func sidebarEffectiveCursor(rows []sideRow, requested string)string{rows[0]=replacement;return ""}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "sidebar_commands.go", fixture+"\n"+body)
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(report, reviewed(report))) == 0 {
			t.Fatal("sidebar state boundary bypass approved", body)
		}
	}
}

func TestSidebarPageAndCursorQueriesCannotPublishState(t *testing.T) {
	for _, tt := range []struct{ file, body string }{
		{"page_sidebar_state.go", `func (a *App) pageSidebarState(s *session,p *page){p.sidebar=p.sidebar.WithCursor("x")}`},
		{"keyboard_focus.go", `func sidebarCursorIndex(rows []sideRow,key string){rows[0]=replacement}`},
		{"keyboard_focus.go", `func sidebarRowKey(r sideRow){a.save()}`},
		{"keyboard_focus.go", `func sidebarKeyMatches(r sideRow,key string){s.sideCursor++}`},
	} {
		root := t.TempDir()
		writeSource(t, root, tt.file, fixture+"\n"+tt.body)
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(report, reviewed(report))) == 0 {
			t.Fatal("sidebar query allowed to write or publish", tt.body)
		}
	}
}

func TestSidebarQueryChangesOnlyItsDetachedState(t *testing.T) {
	for _, tt := range []struct {
		change string
		ok     bool
	}{
		{`expanded.current().sidebar = expanded.current().sidebar.WithClosed(key, false)`, true},
		{`expanded.current().sidebar = expanded.current().sidebar.WithCollapsed(none).WithFilterCollapsed(none)`, true},
		{`expanded.current().sidebar = other.current().sidebar.WithClosed(key, false)`, false},
		{`open := map[string]bool{}; open[key] = false; expanded.current().sidebar = expanded.current().sidebar.WithCollapsed(open)`, true},
		{`open := s.current().included; open[key] = false`, false},
		{`open := map[string]bool{}; open = s.current().included; open[key] = false`, false},
		{`open := []map[string]bool{s.current().included}; open[0][key] = false`, false},
		{`s.current().included[key] = false`, false},
		{`var open = s.current().included; if key != "" { open := map[string]bool{}; _ = open }; open[key] = false`, false},
		{`for _, open := range []map[string]bool{s.current().included} { open[key] = false }; open := map[string]bool{}; _ = open`, false},
		{`open := map[string]bool{}; for _, open = range all { open[key] = false }`, false},
		{`open := map[string]bool{}; p := &open; *p = s.current().included; open[key] = false`, false},
		{`open := map[string]bool{}; _ = open; func(open map[string]bool) { open[key] = false }(s.current().included)`, false},
		{`expanded.current().sidebar = other.current().sidebar`, false},
		{`expanded.current().sidebar = expanded.current().sidebar.Restore()`, false},
		{`expanded.current().sidebar = replace(expanded.current().sidebar)`, false},
		{`expanded.current().sidebar, key = pair()`, false},
		{`s.current().sidebar = s.current().sidebar.WithClosed(key, false)`, false},
		{`expanded.current().title = expanded.current().title.WithClosed(key, false)`, false},
	} {
		root := t.TempDir()
		writeSource(t, root, "sidebar_commands.go", "package app;func (a *App) sidebarContainerRows(s *session){expanded := detachedSidebarContext(s);"+tt.change+"}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if found := Check(r, reviewed(r)); (len(found) == 0) != tt.ok {
			t.Error(tt.change, found)
		}
	}
}

func TestRetiredCommandDispatchCannotReturnThroughHelpersOrCaptures(t *testing.T) {
	for _, source := range []string{
		`func (a *App) applyUICommand(){ helper() }`,
		`func newUICommandExecution(){ helper() }`,
		`func helper(){ a.applyUICommand() }`,
		`var fallback = newUICommandExecution`,
		`func helper(){ next:=a.openUserRepo; next("repo") }`,
		`func (a *App) executeNavigator(v value){switch v.kind{case "repo":direct()}}`,
		`func (a *App) executeNavigator(v value){ next:=a.filePage; next() }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "new_entry.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("matching reviews re-enabled old dispatch", source)
		}
	}
}

func TestBranchBudgetCannotExposeOtherOwnersOrHandles(t *testing.T) {
	for _, source := range []string{
		`type BranchBudget struct{mu sync.Mutex; entries []branchWindow; callback func()}`,
		`type BranchWindows struct{shared *App; local BranchBudget; closed bool}`,
		`type branchWindow struct{owner *session; repo *gitread.Repo; stamp string; result WindowResult; packed *gitread.PackedSummaries; bytes int}`,
		`type branchWindow struct{owner *BranchWindows; repo *gitread.Repo; stamp string; result WindowResult; packed *page; bytes int}`,
		`type branchWindow struct{owner *BranchWindows; repo *gitread.Repo; stamp string; result WindowResult; packed func(); bytes int}`,
		`type branchWindow struct{owner *BranchWindows; repo *gitread.Repo; stamp string; result WindowResult; packed *gitread.PackedSummaries; bytes int; action func()}`,
		`func arbitrary(x *gitread.PackedSummaries) {}`,
		`func (b *BranchWindows) Packed() *gitread.PackedSummaries {return nil}`,
		`func NewSession() *BranchWindows {return nil}`,
		`func (b *BranchBudget) NewSession() *App {return nil}`,
		`func (b *BranchWindows) Expose() *BranchBudget {return nil}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		writeSource(t, root, "../historyread/branch_cache.go", "package historyread\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "repository reader") {
			t.Fatal("unexpected branch cache authority", source)
		}
	}
}

func TestHistoryInputPreparationAndPublisherCannotHideExecution(t *testing.T) {
	for _, source := range []string{
		`func helper(){ next:=a.applyHistoryInputs; next(e) }`,
		`var next = a.applyHistoryInputs`,
		`func helper(){ prepareHistoryInputs(id,args,p) }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "new_entry.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "history input") {
			t.Fatal("input authority escaped through helper", source)
		}
	}
	for _, source := range []string{
		`func PrepareInputs(v Inputs) Inputs { gitread.Open(ctx,path);return v }`,
		`func PrepareInputs(v Inputs) Inputs { hidden();return v }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		writeSource(t, root, "../historyread/inputs.go", "package historyread\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "history input preparation captures execution") {
			t.Fatal("pure input planning gained execution", source)
		}
	}
}

func TestLegacyTaskSettlementAndModelPhaseCannotReturn(t *testing.T) {
	for _, source := range []string{
		`func (t *task) finishLegacy(){ helper() }`,
		`func helper(){ finish:=task.finishLegacy;finish() }`,
		`type execution struct { settledCancellation bool }`,
		`func helper(){ a.recordCommandPhase(e,token) }`,
		`func helper(){ value:=fence{Lane:"legacy-job"};_ = value }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "new_tasks.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("old task chain was restored by matching reviews", source)
		}
	}
}

func TestRegisteredCommandsRequireConcreteImplementedBindings(t *testing.T) {
	registry := `package app
 type commandHandler string
 const handleQuery commandHandler = "query:ui.state"
 const handleAction commandHandler = "workspace"
 type commandAdmission string
 const admitForeground commandAdmission = "foreground"
 type commandUndo string
 const undoNone commandUndo = "none"
 type commandAvailability string
 const availableObservation commandAvailability="observation"
 type commandStateContract string
 const stateObservation commandStateContract="observation"
 type commandResultContract string
 const resultObservation commandResultContract="observation"
 `
	dispatcher := `package app
 func buildFormalCommandRoutes()map[commandHandler]commandRoute{return map[commandHandler]commandRoute{
 handleAction:typedCommandRoute(workspaceCommand,[]commandResultContract{resultRepository},(*App).resolveWorkspace,(*App).newWorkspaceExecution,(*App).applyWorkspace,applicationInvocation[workspaceIntent]),
 handleQuery:{results:[]commandResultContract{resultObservation},accepts:commandIDs("demo.new"),query:func(a *App,before Snapshot,args arguments)(any,*cmdkernel.Error){return before,nil}},
 }}
 `
	for _, source := range []string{
		`func newCommandDefinitions(){def("demo.new","No explicit handler")}`,
		`func newCommandDefinitions(){def("demo.new",handleMissing,"Missing handler")}`,
		`func newCommandDefinitions(){def("demo.new",handleMetadataOnly,"Unimplemented handler")}`,
		`func newCommandDefinitions(){def("demo.new",handleEmpty,"Empty branch")}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "command_registry.go", registry+`const handleMetadataOnly commandHandler="metadata-only";const handleEmpty commandHandler="empty"`)
		writeSource(t, root, "command_routes.go", dispatcher)
		writeSource(t, root, "new_commands.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "lacks an implemented handler") {
			t.Fatal("matching reviews hid missing registration", source)
		}
	}
	root := t.TempDir()
	writeSource(t, root, "command_registry.go", registry)
	writeSource(t, root, "command_routes.go", dispatcher)
	writeSource(t, root, "new_commands.go", `package app
 func newCommandDefinitions(){def("demo.new",handleQuery,admitForeground,undoNone,contract(availableObservation,stateObservation,resultObservation),"Query state")}`)
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Commands) != 1 || r.Commands[0].Handler != "query:ui.state" || r.Commands[0].Title != "Query state" {
		t.Fatal("handler/title inventory lost declaration", r.Commands)
	}
	p := reviewed(r)
	p.Commands["demo.new"] = CommandReview{Route: "query", Reason: "explicit query", Handler: "query:ui.state", Admission: "foreground", Undo: "none", Availability: "observation", State: "observation", Result: "observation"}
	if issues := Check(r, p); len(issues) != 0 {
		t.Fatal(issues)
	}
	for _, contract := range []string{"target", "undo"} {
		v := p.Commands["demo.new"]
		if contract == "target" {
			v.Admission = "resolved-target"
		} else {
			v.Undo = "favorite"
		}
		p.Commands["demo.new"] = v
		if len(Check(r, p)) == 0 {
			t.Fatal("contract change bypassed command review", contract)
		}
		p.Commands["demo.new"] = CommandReview{Route: "query", Reason: "explicit query", Handler: "query:ui.state", Admission: "foreground", Undo: "none", Availability: "observation", State: "observation", Result: "observation"}
	}
	p.Commands["demo.new"] = CommandReview{Route: "query", Reason: "stale binding", Handler: "workspace", Admission: "foreground", Undo: "none", Availability: "observation", State: "observation", Result: "observation"}
	if len(Check(r, p)) == 0 {
		t.Fatal("handler change bypassed individual command review")
	}
}

func TestRegistryMetadataCannotAcquireBusinessAuthorityOrEscape(t *testing.T) {
	for _, source := range []string{
		`import "os";func registerCommands(){os.WriteFile(path,value,0600)}`,
		`func registerCommands(a *App){a.ExecuteUICommand(request)}`,
		`func registerCommands(){hiddenExecution()}`,
		`func commandDefinitionAt(i int) commandDefinition { return readAndRun(i) }`,
		`func builtinCommandExists(id string) bool { return a.ExecuteUICommand(id) }`,
		`func newHelper(){execute()}`,
		`var root=*owner`,
	} {
		root := t.TempDir()
		writeSource(t, root, "command_registry.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "registered catalog") {
			t.Fatal("metadata registry captured business authority", source)
		}
	}
	for _, source := range []string{`var shared = builtinCommandRegistry`, `func helper(){shared:=&builtinCommandRegistry;_ = shared}`} {
		root := t.TempDir()
		writeSource(t, root, "helpers.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "registered catalog authority escapes") {
			t.Fatal("catalog escaped through helper/global", source)
		}
	}
}

func TestRegisteredTargetAndInverseContractsCannotBeOmittedOrReclassified(t *testing.T) {
	registry := `package app
type commandHandler string
const handleQuery commandHandler="query:ui.state"
type commandAdmission string
const admitForeground commandAdmission="foreground"
type commandUndo string
const undoNone commandUndo="none"
const undoFavorite commandUndo="favorite"
`
	for _, declaration := range []string{
		`def("demo.query",handleQuery,"Missing contracts")`,
		`def("demo.query",handleQuery,admitMissing,undoNone,"Missing target")`,
		`def("demo.query",handleQuery,admitForeground,undoMissing,"Missing inverse")`,
		`def("demo.query",handleQuery,admitForeground,undoFavorite,"Query inverse")`,
	} {
		root := t.TempDir()
		writeSource(t, root, "command_registry.go", registry)
		writeSource(t, root, "ui_command_execution.go", `package app
func (a *App) executeUICommand(d definition){switch d.handler{case handleQuery:result.Data=before;return result}}`)
		writeSource(t, root, "new_commands.go", "package app\nfunc newCommandDefinitions(){"+declaration+"}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "registration") {
			t.Fatal("matching review hid missing target/inverse contract", declaration)
		}
	}
	for _, source := range []string{
		`func commandDefinitionInfo(d definition){switch d.ID{case "favorite.set": helper()}}`,
		`func (a *App) executeUICommand(d definition){bypass:=readLifecycleCommand;_ = bypass}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "extra.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "registered") {
			t.Fatal("independent ID policy returned", source)
		}
	}
}

func TestRetiredHelperRootsCannotReturnBehindMatchingReviews(t *testing.T) {
	for _, source := range []string{
		`func(a *App) star(s *session,b Bookmark){a.userOperation("favorite","",s,func(){})}`,
		`func(a *App) closeUserPage(s *session){a.closePageState(s,s.current())}`,
		`func(a *App) closeRepo(){helper()}`,
		`func(a *App) tagPage(s *session,target string){helper()}`,
		`func(a *App) openTagPage(s *session,target,object string){helper()}`,
		`func(a *App) submodulePage(s *session,path string){helper()}`,
		`func(a *App) refresh(s *session){helper()}`,
		`func helper(){a.userOperation("refresh","",owner,func(){})}`,
		`func helper(){root:=a.userOperation;root("refresh","",owner,func(){})}`,
		`var root=(*App).userOperation`,
		`func helper(){a.unrecordedOperation(func(){business()})}`,
		`var root=(*App).unrecordedOperation`,
		`type hiddenRoot struct{userOperation func()}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "hidden_root.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		issues := strings.Join(Check(r, reviewed(r)), "\n")
		if !strings.Contains(issues, "retired business helper root") && !strings.Contains(issues, "helper captures user operation root") {
			t.Fatal("review recreated an alternate user root", source, issues)
		}
	}
	root := t.TempDir()
	writeSource(t, root, "navigator_types.go", `package app
func(n *navigatorState) refresh(){n.rows=nil}`)
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if issues := Check(r, reviewed(r)); len(issues) != 0 {
		t.Fatal("component refresh was confused with retired App root", issues)
	}
}

func TestRemovedOperationBridgeCannotReturnInCoreOrHiddenTypes(t *testing.T) {
	for _, source := range []string{
		`func(a *App) userOperation(kind string,fn func()){fn()}`,
		`type operationScope struct{pending int}`,
		`type operationTask struct{finish func()}`,
		`func helper(){ _ = a.lastAction }`,
		`type App struct{action *renamedScope}`,
		`var stop=(*App).cancelOperations`,
		`func(a *App) executeUICommand(){a.unrecordedOperation(func(){run()})}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "operation_scope.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("matching core review revived retired bridge", source)
		}
	}
}

func TestRecordObserverCannotEscapeOrAcquireBusinessExecution(t *testing.T) {
	for _, example := range []struct{ path, source string }{
		{"helpers.go", `func helper(){f:=a.beginCommandRecord;_ = f}`},
		{"helpers.go", `var hidden=(*App).prepareCommandInvocation`},
		{"helpers.go", `func helper(){_ = func(){a.observeCommandTask(e,1,"","",0)}}`},
		{"helpers.go", `func helper(){_ = recordOf(e)}`},
		{"helpers.go", `type Projection struct{Record *commandRecord}`},
		{"helpers.go", `func restoreSession(){a.retainCommandPublication(e,r,b)}`},
		{"helpers.go", `func helper(){_ = store.ObservePublication}`},
		{"helpers.go", `func helper(){_ = kernel.OnTask}`},
		{"command_record.go", `type commandRecord struct{Owner *session}`},
		{"command_record.go", `type commandRecord struct{Publish func()}`},
		{"command_record.go", `func(a *App) beginCommandRecord(){a.ExecuteUICommand(req)}`},
		{"command_record.go", `func(a *App) finishCommandRecord(){e.Kernel.FinishBody(nil)}`},
		{"command_record.go", `func(a *App) observeCommandTask(){hiddenExecutor()}`},
		{"command_record.go", `func(a *App) beginCommandRecord(){a.updates.manager.Capture(target)}`},
		{"command_record.go", `func(a *App) beginCommandRecord(){store:=a.updates.manager;store.Capture(target)}`},
		{"command_record.go", `func(a *App) beginCommandRecord(){var store=a.updates.manager;store.Capture(target)}`},
		{"command_record.go", `func helper(e *cmdexec.Execution)*commandRecord{return recordOf(e)}`},
		{"command_record.go", `var retained = recordOf(e)`},
		{"ui_command_types.go", `type Fake struct{record *commandRecord}`},
	} {
		root := t.TempDir()
		writeSource(t, root, example.path, "package app\n"+example.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "observer") {
			t.Fatal("observer capability escaped with matching reviews", example, Check(r, reviewed(r)))
		}
	}
}

func TestRetiredSpellingsAndPageHelpersCannotHideExecution(t *testing.T) {
	for _, source := range []string{
		`func(a *App) navigate(s *session,target string){a.locateUser(s,target,"button")}`,
		`func(a *App) openNavigator(){a.publishAuxiliary(v)}`,
		`func helper(){_ = a.coordinateSettingsVisible}`,
		`var apply=(*App).coordinateSetting`,
		`func(a *App) identitySearch(){if a.commands.active!=nil{a.applyIdentitySearch(s,p,args)}}`,
		`func helper(){_ = a.openMatchedFile}`,
		`func helper(){_ = a.pushLegacyVisit}`,
		`func(a *App) pushLegacyVisit(s *session,p *page){s.navigation.push(currentVisit(p))}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "identity_search.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("matching review revived old helper dispatch", source)
		}
	}
}

func TestUIValueComponentsCannotAcquireBusinessAuthority(t *testing.T) {
	for _, source := range []string{
		`import "xggit/internal/app";type View struct{Owner *app.App}`,
		`import "xggit/internal/gitread";func helper(){gitread.Open(ctx,path)}`,
		`import "os";func helper(){os.WriteFile(path,data,0600)}`,
		`import "xggit/internal/viewui/hidden";func helper(){hidden.Write()}`,
		`type Model struct{Value any}`,
		`type Port interface{Execute()}`,
		`func TextInput(value *string){}`,
		`func TextInput(value string,edit func(string)){}`,
		`type State struct{Edit func(string)}`,
		`import u "github.com/egoist/mygo/ui";func helper(c *u.Context){c.Services().WriteClipboard("hidden")}`,
		`import u "github.com/egoist/mygo/ui";func helper(){f:=u.ReadBitmapFile;_ = f}`,
		`func helper(c *u.Context){f:=c.Services;_ = f}`,
		`import u "github.com/egoist/mygo/ui";func helper(){hidden:=u.ReadImage;_ = hidden}`,
		`import "xggit/internal/previewresource";var hidden=previewresource.Client{}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "placeholder.go", fixture)
		dir := filepath.Join(root, "internal/viewui/nested")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "value.go"), []byte("package viewui\n"+source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "UI component") {
			t.Fatal("component imports/callbacks escaped boundary", source)
		}
	}
}

func TestBusinessTextPointersCannotReturnThroughAdapters(t *testing.T) {
	for _, source := range []string{
		`func helper(c *u.Context){u.TextInput(c,&p.titleDraft)}`,
		`var input = u.TextInput`,
		`func helper(){f:=a.inputKeys;_ = f}`,
		`func(a *App) textEdit(c *u.Context,key string,value *string){}`,
		`func helper(){_ = p.fileFilterUI}`,
		`func(a *App) keyedTextInput(c *u.Context,v *string){}`,
		`func helper(){_ = a.textEditAt}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "escape.go", "package app\nimport u \"github.com/egoist/mygo/ui\"\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("matching review returned writable text path", source)
		}
	}
	root := t.TempDir()
	writeSource(t, root, "escape.go", `package app;import v "xggit/internal/viewui";var input=v.TextInput`)
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(Check(r, reviewed(r))) == 0 {
		t.Fatal("direct primitive captured without lifetime owner")
	}
}

func TestNumericValueBoundaryCannotReturnNativeOrOwnerPointers(t *testing.T) {
	for _, source := range []string{
		`import u "github.com/egoist/mygo/ui";var input=u.NumberInputWithState`,
		`import u "github.com/egoist/mygo/ui";type Business struct {Number *u.NumberInputState}`,
		`func(a *App) numberInput(){}`,
		`func(a *App) settingNumber(){}`,
		`import v "xggit/internal/viewui";var input=v.NumberInput`,
	} {
		root := t.TempDir()
		writeSource(t, root, "escape.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("native number state escaped values", source)
		}
	}
	for _, source := range []string{
		`type State struct{Value *float64}`,
		`type State struct{Values []string}`,
		`type State struct{Values map[string]string}`,
		`type State struct{Write func(string)}`,
		`type State interface{Write()}`,
		`import "xggit/internal/repocatalog";type State struct{Owner *repocatalog.Store}`,
		`import "github.com/egoist/mygo/ui";type State struct{Native ui.NumberInputState}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "placeholder.go", fixture)
		dir := filepath.Join(root, "internal/viewstate/nested")
		os.MkdirAll(dir, 0700)
		if err := os.WriteFile(filepath.Join(dir, "escape.go"), []byte("package viewstate\n"+source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("protocol hides writable data", source)
		}
	}
}

func TestNumericReadingInstallerCannotPublishBusinessState(t *testing.T) {
	for _, body := range []string{
		`a.settingsDraft.FontSize=18`,
		`n.Draft="new business draft"`,
		`*n=state`,
		`a.settingsSession++`,
		`global=state`,
		`a.editSetting(name,value,"button")`,
		`fn:=a.save;fn()`,
	} {
		root := t.TempDir()
		writeSource(t, root, "settings_numbers.go", "package app;func(a *App) installSettingsNumberReading(){"+body+"}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "numeric reading installer") {
			t.Fatal("component feedback became business publisher", body)
		}
	}
}

func TestAuxiliaryPublisherCannotRegainAmbientOrFallbackExecution(t *testing.T) {
	for _, source := range []string{
		`func helper(){a.publishAuxiliary(v)}`,
		`func helper(){a.coordinatePanelClose(a.commands.active,"message")}`,
		`var publish=(*App).publishAuxiliary`,
		`func helper(){_ = a.openCommitMessage}`,
		`func(a *App) publishAuxiliary(v *auxiliaryIntent)error{v.swap();return nil}`,
		`func(a *App) publishAuxiliary(e *cmdexec.Execution,v *auxiliaryIntent)error{if e==nil {v.swap();return nil};return nil}`,
		`func(a *App) coordinatePanelClose(e *cmdexec.Execution,panel string)error{root:=a.commands.active;return a.publishAuxiliary(root,v)}`,
		`func(a *App) coordinatePanelClose(e *cmdexec.Execution,panel string)error{root:=a.lookupCurrentExecution();return a.publishAuxiliary(root,v)}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "auxiliary_commands.go", "package app\n"+source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(Check(r, reviewed(r))) == 0 {
			t.Fatal("matching review revived fallback publication", source)
		}
	}
}

func TestTaskOwnershipCannotBorrowAmbientRootParentOrHelper(t *testing.T) {
	for _, item := range []struct{ file, source, want string }{
		{"app.go", `func helper(){a.runTask(j,"","read",resources,cmdkernel.DiscardCanceledRead,work)}`, "omits explicit owner"},
		{"app.go", `func helper(){a.runTask(nil,nil,j,"","read",resources,cmdkernel.DiscardCanceledRead,work)}`, "omits explicit owner"},
		{"app.go", `func helper(){a.runTask(a.commands.active,nil,j,"","read",resources,cmdkernel.DiscardCanceledRead,work)}`, "omits explicit owner"},
		{"app.go", `func helper(){_ = a.trackUICommandTask}`, "omits explicit owner"},
		{"app.go", `func helper(){a.gitTaskResources(j,path,nil)}`, "omits explicit owner"},
		{"app.go", `func(a *App) gitTaskResources(e *cmdexec.Execution,j *job){_ = a.commands.active}`, "resources borrow ambient"},
		{"app.go", `func(a *App) runTask(execution *cmdexec.Execution,parentTask *cmdexec.Task){if false{return};if !a.taskOwnerAllowed(execution,parentTask){return};_ = a.commands.active}`, "borrows ambient authority"},
		{"app.go", `func(a *App) runTask(execution *cmdexec.Execution,parentTask *cmdexec.Task){if false{return};if !a.taskOwnerAllowed(execution,parentTask){return};a.borrowOwner()}`, "unbounded owner helper"},
		{"app.go", `func(a *App) runTask(execution *cmdexec.Execution,parentTask *cmdexec.Task){j.Stop()}`, "lacks owner admission"},
		{"ui_command_execution.go", `func(a *App) trackUICommandTask(execution *cmdexec.Execution,parent *cmdexec.Task)bool{if !a.taskOwnerAllowed(execution,parent){return false};parent=a.commands.activeTask;return true}`, "borrows ambient authority"},
		{"ui_command_execution.go", `func(a *App) taskOwnerAllowed(execution *cmdexec.Execution,parent *cmdexec.Task)bool{return true}`, "loses root or parent contract"},
	} {
		root := t.TempDir()
		writeSource(t, root, item.file, fixture+"\n"+item.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), item.want) {
			t.Fatal("matching reviews blessed owner bypass", item.source, Check(r, reviewed(r)))
		}
	}
}

func TestIndependentCompletionCannotRetainAmbientOriginWithMatchingReviews(t *testing.T) {
	for _, body := range []string{
		`command:=j.command;if command!=nil{a.commands.active,a.commands.activeTask=command.Execution,command};applyTaskResult(j,apply,err,policy)`,
		`if j.command==nil{a.commands.active,a.commands.activeTask=nil,nil};applyTaskResult(j,apply,err,policy)`,
		`a.taskExecutor,a.taskBinding,a.taskSourceID=nil,nil,"";prior,priorTask:=a.commands.active,a.commands.activeTask;a.commands.active,a.commands.activeTask=nil,nil;a.installAmbient();applyTaskResult(j,apply,err,policy)`,
	} {
		root := t.TempDir()
		writeSource(t, root, "app.go", fixture+"\nfunc(a *App) completeTask(){"+body+"}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "task completion") {
			t.Fatal("matching reviews revived ambient completion", body)
		}
	}
}

func TestPageRestoreCannotReintroduceAmbientBridgeOrLeakReaderAuthority(t *testing.T) {
	for _, item := range []struct{ file, source, want string }{
		{"helper.go", `func helper(){_ = a.withoutCommandOperation}`, "retired command dispatch"},
		{"helper.go", `func helper(){_ = a.restorePage}`, "retired command dispatch"},
		{"helper.go", `func helper(){a.readRestoredPage(s,p)}`, "page restore capability"},
		{"ui_state.go", `type Projection struct{Read *pageRestoreRead}`, "page restore runtime leaks"},
		{"helper.go", `import hr "xggit/internal/historyread";var read=hr.Restore`, "page restore reader escapes"},
		{"blame_result.go", `import "xggit/internal/historyread";func(a *App) publishBlameResult(){historyread.Restore(ctx,request)}`, "page restore reader escapes"},
		{"helper.go", `func helper(){a.beginBlameRead(e,parent,s,p,next,resources)}`, "page restore capability"},
		{"helper.go", `func helper(){p.showBlame(next,content)}`, "page restore capability"},
		{"helper.go", `func helper(){readBlame(ctx,plan)}`, "page restore capability"},
		{"page_restore_read.go", `func(a *App) snapshotReadResources(){a.bindingForTask(executor)}`, "unbounded authority helper"},
		{"execution_binding.go", `func(a *App) configuredExecutionForLocation(){a.executionForLocation(path)}`, "unbounded authority helper"},
		{"execution_binding.go", `func(a *App) configuredExecutionForLocation(){b:=a;b.settings=true}`, "writes App state"},
		{"execution_binding.go", `func(a *App) configuredExecutionForLocation(){var b=a;b.selected++}`, "writes App state"},
		{"execution_binding.go", `func(a *App) configuredExecutionForLocation(){for _,s:=range a.sessions{s.active=0}}`, "writes App state"},
		{"execution_binding.go", `func(a *App) configuredExecutionForLocation(){b:=a.prefs;b.Stars["x"]=true}`, "writes App state"},
		{"execution_binding.go", `func(a *App) configuredExecutionForLocation(){func(){a.settings=true}()}`, "unbounded authority helper"},
		{"page_restore_read.go", `func(a *App) publishSnapshotPageRead(plan *pageRestoreRead,apply func()){apply()}`, "concrete payload"},
		{"page_restore_read.go", `func(a *App) publishSnapshotPageRead(plan *pageRestoreRead,result historyread.RestoreResult)bool{a.installRestoredPageRead(plan,result);return true}`, "lacks origin"},
		{"page_restore_read.go", `func(a *App) publishSnapshotPageRead(plan *pageRestoreRead,result historyread.RestoreResult)bool{if plan==nil||plan.execution!=nil||plan.task!=nil||!a.pageRestoreReadCurrent(plan){return false};if !pageRestoreResultMatches(plan,result){return false};a.borrowState();return true}`, "unbounded authority helper"},
	} {
		root := t.TempDir()
		writeSource(t, root, item.file, "package app\n"+item.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), item.want) {
			t.Fatal("matching review blessed restore bypass", item.source, Check(r, reviewed(r)))
		}
	}
}

func TestPageSnapshotValueInstallersCannotReplayCommands(t *testing.T) {
	for _, name := range []string{"applyPageInputs", "applyRestoredPageInputs", "awaitRestore", "awaitBlame", "showBlame", "restorePageReading", "restoreHistoryReading", "restoreResultSelection"} {
		root := t.TempDir()
		writeSource(t, root, "restore.go", "package app\nfunc "+name+"(){a.invokeCommand(\"history.search\",\"restore\",args)}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "snapshot submits command") {
			t.Fatal("value installation replayed a command", name, Check(r, reviewed(r)))
		}
	}
}

func TestRepositorySnapshotAndReadPublicationCannotRegainFallbackAuthority(t *testing.T) {
	for _, item := range []struct{ file, source, want string }{
		{"view.go", `import "github.com/egoist/mygo/ui";func(a *App) helperView(c *ui.Context){a.readRepositorySnapshot(path)}`, "repository read capability"},
		{"session.go", `func(a *App) restoreSession(){a.readRepositorySnapshot(path)}`, "repository read capability"},
		{"helper.go", `func helper(){_ = a.readRepositorySnapshot}`, "repository read capability"},
		{"helper.go", `type Projection struct{Read *repositorySnapshotRead}`, "plan leaks"},
		{"repository_snapshot_read.go", `func(a *App) readRepositorySnapshot(){a.runTask(a.commands.active,a.commands.activeTask,job,path,name,resources,cmdkernel.DiscardCanceledRead,work)}`, "borrows ambient origin"},
		{"repository_snapshot_read.go", `func(a *App) readRepositorySnapshot(){a.openConfigured(exec,path,nil)}`, "repository read capability"},
		{"repository_snapshot_read.go", `func(a *App) publishRepositorySnapshotRead(v *repositorySnapshotRead,apply func()){apply()}`, "concrete payload"},
		{"repository_snapshot_read.go", `func(a *App) publishRepositorySnapshotRead(v *repositorySnapshotRead,r historyread.Repository,err error)bool{return true}`, "lacks original read"},
		{"repository_snapshot_read.go", `func(a *App) repositorySnapshotReadCurrent(v *repositorySnapshotRead)bool{return true}`, "loses instance"},
		{"read_lifecycle.go", `func(a *App) publishReadModel(kind string,apply func())bool{apply();return true}`, "original execution"},
		{"read_lifecycle.go", `func(a *App) publishReadModel(e *cmdexec.Execution,apply func())bool{if e==nil{apply();return true};return true}`, "mandatory original contract"},
		{"read_lifecycle.go", `func(a *App) publishReadModel(e *cmdexec.Execution,apply func())bool{if e==nil||e.Kernel==nil||lifecycleOf(e)==nil&&undoOf(e)==nil||a.commands.active!=e||!a.taskOwnerAllowed(e,a.commands.activeTask){apply();return false};return true}`, "rejection performs business work"},
		{"app.go", `func(a *App) open(path string){a.openConfigured(nil,path,nil)}`, "retired repository open bridge"},
		{"app.go", `func(a *App) openConfigured(e *cmdexec.Execution,path string,ep *Endpoint){run()}`, "mandatory original contract"},
		{"session.go", `func(a *App) nextOpen(){a.commands.active,a.commands.activeTask=nil,nil}`, "startup queue manipulates"},
		{"app.go", `func(a *App) completeTask(){if j==&a.openJob{defer func(){a.commands.active=nil;a.nextOpen()}()}}`, "context-clearing bridge"},
	} {
		root := t.TempDir()
		writeSource(t, root, item.file, "package app\n"+item.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), item.want) {
			t.Fatal("matching review blessed repository/read bypass", item.source, Check(r, reviewed(r)))
		}
	}
}

func TestSidebarDetachedProjectionCannotBorrowLivePage(t *testing.T) {
	for _, body := range []string{
		`p:=s.current(); return sidebarContext(s,p)`,
		`p:=*s.current(); return sidebarContext(s,&p)`,
		`p:=*s.current(); restorePageSidebar(&p,capturePageSidebar(&p)); p.sidebar=s.current().sidebar; return sidebarContext(s,&p)`,
	} {
		root := t.TempDir()
		writeSource(t, root, "page_sidebar_state.go", "package app;func detachedSidebarContext(s *session) session {"+body+"}")
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "sidebar detached context must clone") {
			t.Fatal("accepted live sidebar alias", body)
		}
	}
}

func TestLocateSchedulerCannotRunUnderCompletingTask(t *testing.T) {
	for _, tc := range []struct {
		before, after string
		valid         bool
	}{
		{"defer a.reconcileHistoryScan()", "", true},
		{"a.reconcileHistoryScan()", "", false},
		{"", "defer a.reconcileHistoryScan()", false},
		{"", "a.reconcileHistoryScan()", false},
	} {
		root := t.TempDir()
		writeSource(t, root, "app.go", fixture+`
func(a *App) completeTask(){
`+tc.before+`
a.taskExecutor,a.taskBinding,a.taskSourceID=nil,nil,""
prior,priorTask:=a.commands.active,a.commands.activeTask
a.commands.active,a.commands.activeTask=nil,nil
if command!=nil { a.commands.active,a.commands.activeTask=command.Execution,command }
defer func(){if command!=nil{command.Finish(appliedTaskResult(j,id,err))};a.commands.active,a.commands.activeTask=prior,priorTask}()
`+tc.after+`
}`)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		issues := strings.Join(Check(r, reviewed(r)), "\n")
		if strings.Contains(issues, "task completion") == tc.valid {
			t.Fatal(tc, issues)
		}
	}
}

func TestExecutionValuesHaveOneLookupAndNamedWriters(t *testing.T) {
	for _, item := range []struct{ file, source, want string }{
		{"theme_file_commands.go", `func themeImportOf(e *cmdexec.Execution) *themeImportIntent { return cmdexec.ValueOf[themeImportIntent](e) }`, ""},
		{"helper.go", `func themeImportOf(e *cmdexec.Execution) *themeImportIntent { return cmdexec.ValueOf[themeImportIntent](e) }`, "lookup does more than read"},
		{"theme_file_commands.go", `func themeImportOf(e *cmdexec.Execution) *themeImportIntent { run(e); return cmdexec.ValueOf[themeImportIntent](e) }`, "lookup does more than read"},
		{"helper.go", `func helper(e *cmdexec.Execution) { _ = cmdexec.ValueOf[themeImportIntent](e) }`, "read outside its lookup"},
		{"helper.go", `func helper(e *cmdexec.Execution) { e.Attach(&themeImportIntent{}) }`, "changed outside its owner"},
		{"helper.go", `func helper(e *cmdexec.Execution) { keep := e.Attach; keep(nil) }`, "changed outside its owner"},
		{"helper.go", `func helper(e *cmdexec.Execution) { _ = e.Intent.(*themeImportIntent) }`, "read outside its lookup"},
		{"helper.go", `func helper(e *cmdexec.Execution) { cmdexec.Detach[panelCoordination](e) }`, "changed outside its owner"},
		{"helper.go", `func helper(e *cmdexec.Execution) { e.Intent = &themeImportIntent{} }`, "target replaced"},
	} {
		root := t.TempDir()
		writeSource(t, root, item.file, "package app\n"+item.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		found := strings.Join(Check(r, reviewed(r)), "\n")
		if item.want == "" && strings.Contains(found, "execution ") || !strings.Contains(found, item.want) {
			t.Error(item.source, found)
		}
	}
}

func TestReceiptFactsHaveOneDefinitionAndNoOtherWriter(t *testing.T) {
	for _, item := range []struct{ file, source, want string }{
		{"theme_edit_commands.go", `var themeFact = cmdkernel.NewFact[themeEditSummary](180, "theme")`, ""},
		{"helper.go", `func helper(t cmdkernel.Target) { _ = themeFact.In(t); themeFact.Set(&t, nil); _ = cmdkernel.Target{Facts: cmdkernel.Facts{themeFact.Of(nil)}} }`, ""},
		{"helper.go", `var themeFact = cmdkernel.NewFact[themeEditSummary](180, "theme")`, "defined outside its place"},
		{"theme_edit_commands.go", `var otherFact = cmdkernel.NewFact[themeEditSummary](180, "theme")`, "defined outside its place"},
		{"theme_edit_commands.go", `var themeFact = wrap(cmdkernel.NewFact[themeEditSummary](180, "theme"))`, "defined outside its place"},
		{"helper.go", `func helper() { define := cmdkernel.NewFactWith[int]; _ = define }`, "defined outside its place"},
		{"helper.go", `func helper() { themeFact = other }`, "replaced or hidden"},
		{"helper.go", `func helper() { themeFact := other; _ = themeFact }`, "replaced or hidden"},
		{"helper.go", `func helper(themeFact fake) { themeFact.In(1) }`, "replaced or hidden"},
		{"helper.go", `func helper() { for _, themeFact := range all { _ = themeFact } }`, "replaced or hidden"},
		{"helper.go", `func helper() { var themeFact fake; _ = themeFact }`, "replaced or hidden"},
		{"helper.go", `func helper() { change(&themeFact) }`, "replaced or hidden"},
		{"helper.go", `func helper(t *cmdkernel.Target) { t.Facts = nil }`, "list changed directly"},
		{"helper.go", `func helper(t *cmdkernel.Target) { t.Facts[0], t.Facts[1] = t.Facts[1], t.Facts[0] }`, "list changed directly"},
	} {
		root := t.TempDir()
		writeSource(t, root, item.file, "package app\n"+item.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		found := strings.Join(Check(r, reviewed(r)), "\n")
		if item.want == "" && strings.Contains(found, "receipt fact") || !strings.Contains(found, item.want) {
			t.Error(item.source, found)
		}
	}
}
