package commandaudit

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

// loadControllers type-checks source files against packages that have the types
// and methods the rules name.
func loadControllers(t *testing.T, sources map[string]string) []*appsource.Package {
	t.Helper()
	results := map[string]string{
		"Engine.Manager": "*selfupdate.Manager", "Store.CaptureMaintenance": "MaintenanceScope", "Store.CaptureExport": "ExportSnapshot", "MaintenanceScope.Prepare": "*MaintenanceLease",
	}
	files := map[string]string{}
	for name := range openings {
		dot := strings.LastIndex(name, ".")
		file := strings.TrimPrefix(name[:dot], "xggit/") + "/open.go"
		if files[file] == "" {
			files[file] = "package " + filepath.Base(name[:dot]) + "\n"
		}
		files[file] += "func " + name[dot+1:] + "() {}\n"
	}
	maps.Copy(files, sources)
	for name, rule := range controllerRules {
		if rule.port {
			continue // the sample declares it
		}
		dot := strings.LastIndex(name, ".")
		dir, typ := strings.TrimPrefix(name[:dot], "xggit/"), name[dot+1:]
		text := &strings.Builder{}
		fmt.Fprintf(text, "package %s\n", filepath.Base(dir))
		if name == updatesFeature+".Engine" {
			text.WriteString("import \"xggit/internal/selfupdate\"\n")
		}
		// Values that are passed on may be used without a variable.
		receiver := "*" + typ
		if rule.owners != nil {
			receiver = typ
		}
		state := "int"
		if rule.keeper != "" {
			state = "Condition"
			text.WriteString("type Condition struct{}\nfunc (c Condition) With() Condition { return c }\nfunc Fresh() Condition { return Condition{} }\n")
		}
		fmt.Fprintf(text, "type %s struct { State %s; other *%s }\n", typ, state, typ)
		for _, method := range slices.Concat([]string{"Unlisted"}, slices.Sorted(maps.Keys(rule.steps)), rule.free) {
			result, body := results[typ+"."+method], ""
			if result != "" {
				body = "panic(0)"
			}
			fmt.Fprintf(text, "func (c %s) %s() %s { %s }\n", receiver, method, result, body)
		}
		if typ == "Manager" {
			text.WriteString("func (m *Manager) Install() {}\nfunc (m *Manager) Capture() {}\n")
		}
		if typ == "Store" {
			text.WriteString("var Default = &Store{}\n")
		}
		files[dir+"/"+strings.ToLower(typ)+".go"] = text.String()
	}
	return loadOwnedSamples(t, files)
}

// Self-contained snippets need only their own sources. Use the same Go
// loader and package paths as the larger controller fixtures.
func loadOwnedSamples(t *testing.T, files map[string]string) []*appsource.Package {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module xggit\n\ngo 1.27\n")
	for name, text := range files {
		writeFile(t, filepath.Join(root, name), text)
	}
	packages, err := appsource.LoadOwned(root)
	if err != nil {
		t.Fatal(err)
	}
	return packages
}

// judgeControllers puts every body into a function of its own.
func judgeControllers(t *testing.T, file, source string, refused, allowed []string) string {
	t.Helper()
	text := &strings.Builder{}
	text.WriteString(source)
	for i, body := range slices.Concat(refused, allowed) {
		fmt.Fprintf(text, "func case%d(a, b *App) { %s }\n", i, body)
	}
	var r Report
	checkFeatureControllers(&r, loadControllers(t, map[string]string{file: text.String()}))
	issues := strings.Join(r.Violations, "\n") + "\n"
	for i, body := range refused {
		if !strings.Contains(issues, fmt.Sprintf(":case%d\n", i)) {
			t.Error("accepted", body)
		}
	}
	for i, body := range allowed {
		if strings.Contains(issues, fmt.Sprintf(":case%d\n", len(refused)+i)) {
			t.Error("refused", body)
		}
	}
	return issues
}

func TestApplicationDrivesControllersOnlyInTheirLifecycle(t *testing.T) {
	refused := []string{
		`a.updates.StartChecking()`,
		`a.updatesHost().Updates().Stop()`,
		`a.restartHost().Restarts().Shutdown()`,
		`c := a; c.updates.Stop()`,
		`c := a; c.restarts.HandedOver()`,
		`(a.updates).Stop()`,
		`(*updates.Engine).Stop(nil)`,
		`a.updates.Unlisted()`,
		`f := a.restarts.Shutdown; _ = f`,
		`f := a.updates.Offers; _ = f`,
		`a.updates = b.updates`,
		`p := &a.restarts; p.Pending()`,
		`p := a.updatesHost().Updates(); p.Offers()`,
		`var s interface{ Stop() } = &a.updates; s.Stop()`,
		`stop(&a.updates)`,
		`stop(a.updatesHost().Updates())`,
		`a.updates.Manager().Install()`,
		`m := a.updates.Manager(); m.Capture()`,
		`f := a.updates.Manager().Install; _ = f`,
		`hold(a.updates.Manager()).Install()`,
		`a.updates.State = updates.Condition{}`,
		`a.updates.State = updates.Fresh()`,
		`a.updates.State = updates.Fresh().With()`,
		`var s updates.Condition; a.updates.State = s.With()`,
		`var s updates.Condition; _, a.updates.State = 0, s`,
		`a.updates.State = b.updates.State`,
		`for _, a.updates.State = range []updates.Condition{{}} {}`,
		`for a.updates.State = range map[updates.Condition]int{} {}`,
		`s := &a.updates.State; *s = updates.Condition{}`,
		`c := a; (c.restarts).State = restart.Condition{}`,
		`var m interface{ Install() } = a.updates.Manager(); m.Install()`,
	}
	allowed := []string{
		`a.updates.Offers()`,
		`a.updates.State = a.updates.State.With()`,
		`a.updates.State = a.updates.State.With().With()`,
		`a.updatesHost().Updates().Offers()`,
		`a.restarts.Pending()`,
		`m := a.updates.Manager(); m.Close(); m.Load()`,
		`hold(a.updates.Manager())`,
	}
	issues := judgeControllers(t, "internal/app/updates_pages.go", `package app
import ("xggit/internal/feature/restart"; "xggit/internal/feature/updates"; "xggit/internal/selfupdate")
type App struct { updates updates.Engine; restarts restart.Controller }
type updatesHost struct { a *App }
type restartHost struct { a *App }
func (a *App) updatesHost() updatesHost { return updatesHost{a} }
func (a *App) restartHost() restartHost { return restartHost{a} }
func (h updatesHost) Updates() *updates.Engine { return &h.a.updates }
func (h restartHost) Restarts() *restart.Controller { return &h.a.restarts }
func (a *App) initUpdates() { a.updates.Start(); a.updates.Load() }
func stop(s interface{ Stop() }) {}
func hold(m *selfupdate.Manager) *selfupdate.Manager { return m }
`, refused, allowed)
	for _, name := range []string{"*App.initUpdates", "updatesHost.Updates"} {
		if strings.Contains(issues, name) {
			t.Error("refused", name, issues)
		}
	}
	if !strings.Contains(issues, "restartHost.Restarts") {
		t.Error("a controller is shared outside the file that keeps it")
	}
}

func TestLogsKeepTheirConsoleAndTheCutsOfTheStore(t *testing.T) {
	issues := judgeControllers(t, "internal/app/logs_pages.go", `package app
import (d "xggit/internal/diagnostic"; "xggit/internal/feature/logs")
type App struct { logs logs.Engine; store *d.Store }
type logsHost struct { a *App }
func (a *App) logsHost() logsHost { return logsHost{a} }
func (h logsHost) Logs() *logs.Engine { return &h.a.logs }
type scopeField struct { Scope d.MaintenanceScope }
type leaseList struct { Leases []*d.MaintenanceLease }
type leaseMap map[string]*d.MaintenanceLease
type scopeAlias = d.MaintenanceScope
type scopeRead struct { Read func() d.MaintenanceScope }
type cutField struct { Snapshot d.ExportSnapshot }
type cutList struct { Snapshots []d.ExportSnapshot }
type cutAlias = d.ExportSnapshot
type cutMap map[string]d.ExportSnapshot
type cutRead struct { Read func() d.ExportSnapshot }
type storeField struct { Store *d.Store }
`, []string{
		`a.logs.Restore()`,
		`a.logs.Resume()`,
		`a.logsHost().Logs().Close()`,
		`c := a; c.logs.Stop()`,
		`f := a.logs.Mount; f()`,
		`a.logs.CaptureText()`,
		`a.logs.Unlisted()`,
		`a.logs = b.logs`,
		`p := &a.logs; p.Save()`,
		`var s interface{ Close() } = &a.logs; s.Close()`,
		`open := logs.OpenLinked; open()`,
		`logs.CloseConsole()`,
		`a.store.CaptureMaintenance()`,
		`f := d.Default.CaptureMaintenance; _ = f`,
		`(*d.Store).CaptureExport(a.store)`,
		`var s interface{ CaptureExport() d.ExportSnapshot } = a.store; s.CaptureExport()`,
		`type own interface{ CaptureMaintenance() scopeAlias }; var s own = a.store; s.CaptureMaintenance()`,
		`var s d.MaintenanceScope; _ = s`,
		`var s scopeField; s.Scope.Prepare()`,
		`var s leaseList; s.Leases[0].Commit()`,
		`var s cutAlias; write := s.WriteBundle; write()`,
	}, []string{
		`a.logs.Save(); a.logs.Summary()`,
		`a.logs.State = a.logs.State.With()`,
		`a.logsHost().Logs().Token()`,
		`a.store.Snapshot(); d.Default.Archive(); d.Default.Close()`,
		`var s interface{ Close() } = a.store; s.Close()`,
	})
	for _, name := range []string{"scopeField", "leaseList", "leaseMap", "scopeAlias", "scopeRead", "cutField", "cutList", "cutAlias", "cutMap", "cutRead"} {
		if !strings.Contains(issues, "logs_pages.go:"+name+"\n") {
			t.Error("accepted the type", name)
		}
	}
	for _, name := range []string{"logsHost.Logs", "storeField"} {
		if strings.Contains(issues, "logs_pages.go:"+name+"\n") {
			t.Error("refused", name)
		}
	}
	// The feature is held to the same functions.
	issues = judgeControllers(t, "internal/feature/logs/clean.go", `package logs
import "xggit/internal/diagnostic"
type App struct { store *diagnostic.Store }
type cleaning struct { scope diagnostic.MaintenanceScope; prepared *handoff }
type handoff struct { lease *diagnostic.MaintenanceLease }
type Summary struct { Scope diagnostic.MaintenanceScope }
func (h *handoff) take() *diagnostic.MaintenanceLease { return h.lease }
func (v *cleaning) commit() { v.prepared.take().Commit() }
func (v *cleaning) again() { v.prepared.lease.Commit(); v.scope.Prepare() }
func prepareClean(a *App) { a.store.CaptureMaintenance() }
`, []string{`a.store.CaptureMaintenance()`, `var v cleaning; v.scope.Current()`}, []string{`a.store.Snapshot()`})
	for _, name := range []string{"Summary", "*cleaning.again"} {
		if !strings.Contains(issues, "clean.go:"+name+"\n") {
			t.Error("accepted", name)
		}
	}
	for _, name := range []string{"cleaning", "handoff", "*handoff.take", "*cleaning.commit", "prepareClean"} {
		if strings.Contains(issues, "clean.go:"+name+"\n") {
			t.Error("refused", name, issues)
		}
	}
}

func TestConnectionsKeepTheirTestsAndTheirWindow(t *testing.T) {
	issues := judgeControllers(t, "internal/app/connections_pages.go", `package app
import "xggit/internal/feature/connections"
type App struct { connections connections.Engine; ssh connections.State }
type connectionsHost struct { a *App }
type otherHost struct { a *App }
func (h connectionsHost) Connections() *connections.Engine { return &h.a.connections }
func (h otherHost) Connections() *connections.Engine { return &h.a.connections }
func (a *App) stopSSHWindow() { a.connections.StopWindow() }
func (a *App) rememberSSHServer() { connections.Remember() }
`, []string{
		`a.connections.StopWindow()`,
		`a.connections.Stop()`,
		`a.connections.Restore()`,
		`a.connections.Retire()`,
		`a.connections.Window()`,
		`a.connections.Unlisted()`,
		`a.connections = b.connections`,
		`f := a.connections.StopSettings; f()`,
		`connectionsHost{a}.Connections().ForgetProgram()`,
		`a.ssh.WithWindow()`,
		`f := a.ssh.WithForm; f()`,
		`a.ssh.Unlisted()`,
		`connections.ApplySettings()`,
		`save := connections.Remember; save()`,
	}, []string{
		`a.connections.Program(); a.connections.Slots()`,
		`a.ssh.Form(); a.ssh.Open(); a.ssh.Executor()`,
	})
	for name, refused := range map[string]bool{"otherHost.Connections": true, "connectionsHost.Connections": false, "*App.stopSSHWindow": false, "*App.rememberSSHServer": false} {
		if strings.Contains(issues, "connections_pages.go:"+name+"\n") != refused {
			t.Error(name, issues)
		}
	}
}

func TestCatalogWindowIsDrivenByItsOwnFeature(t *testing.T) {
	issues := judgeControllers(t, "internal/app/catalog_pages.go", `package app
import "xggit/internal/feature/catalog"
type App struct { catalog catalog.Engine; shown catalog.State; settled catalog.Settled; change *catalog.Change; edit *catalog.Edit; saving *catalog.Saving; moving *catalog.Rebinding; archiving *catalog.Archiving; opening *catalog.Opening; written catalog.Written; route catalog.Route }
type catalogHost struct { a *App }
func (h catalogHost) Catalog() *catalog.Engine { return &h.a.catalog }
type otherHost struct { a *App }
func (h otherHost) Catalog() *catalog.Engine { return &h.a.catalog }
func (a *App) catalogFailure(err error) { a.catalog.Failed() }
func (a *App) catalogRecovered() { a.catalog.Recovered() }
`, []string{
		`a.catalog.Use()`,
		`a.catalog.MarkBroken()`,
		`a.catalog.Recovered()`,
		`a.catalog.Slot()`,
		`a.catalog.Verifying()`,
		`a.catalog.Restore()`,
		`a.catalog.Unlisted()`,
		`a.catalog = b.catalog`,
		`a.catalog.State = b.catalog.State`,
		`a.catalog.State = catalog.Fresh()`,
		`a.shown.WithPath()`,
		`f := catalogHost{a}.Catalog().Slot; f()`,
		`a.shown.Unlisted()`,
		`a.settled.Install()`,
		`a.change.Install()`,
		`a.edit.Install()`,
		`a.saving.Reach()`,
		`a.saving.Observed()`,
		`a.saving.Save()`,
		`save := a.saving.Save; save()`,
		`a.moving.Reopen()`,
		`a.moving.Save()`,
		`a.moving.Settled()`,
		`a.archiving.Save()`,
		`a.opening.Observed()`,
		`a.opening.Unlisted()`,
		`a.written.Install()`,
		`catalog.Close()`,
		`catalog.Fill()`,
	}, []string{
		`a.catalog.Store(); a.catalog.Draft(); a.catalog.Saved(); a.catalog.RouteTo()`,
		`a.saving.Reference(); a.moving.Base(); a.archiving.Targets(); a.route.Holds(); a.opening.Expected()`,
		`a.shown.Shown(); a.shown.Path(); a.shown.Summary()`,
	})
	for name, refused := range map[string]bool{"otherHost.Catalog": true, "catalogHost.Catalog": false, "*App.catalogFailure": false, "*App.catalogRecovered": false} {
		if strings.Contains(issues, "catalog_pages.go:"+name+"\n") != refused {
			t.Error(name, issues)
		}
	}
}

func TestBrowserIsOpenedAndLeftByTheCommandsThatOpenARepository(t *testing.T) {
	issues := judgeControllers(t, "internal/app/browse_pages.go", `package app
import "xggit/internal/feature/browse"
type App struct { browse browse.Engine; shown browse.State }
type browseHost struct { a *App }
func (h browseHost) Browser() *browse.Engine { return &h.a.browse }
func (a *App) closeBrowser() { a.browse.HandOver() }
`, []string{
		`a.browse.HandOver()`,
		`a.browse.Open()`,
		`a.browse.Order()`,
		`a.browse.Unlisted()`,
		`a.browse = b.browse`,
		`open := browseHost{a}.Browser().Open; open()`,
		`a.shown.Unlisted()`,
	}, []string{
		`a.browse.Report(); a.browse.Validate()`,
		`a.shown.Open(); a.shown.Session()`,
	})
	for _, name := range []string{"browseHost.Browser", "*App.closeBrowser"} {
		if strings.Contains(issues, "browse_pages.go:"+name+"\n") {
			t.Error(name, issues)
		}
	}
}

func TestThemeEditorIsDrivenByItsWindowAndCommands(t *testing.T) {
	issues := judgeControllers(t, "internal/app/theme_pages.go", `package app
import "xggit/internal/feature/theme"
type App struct { themes theme.Engine; shown theme.State }
type themeHost struct { a *App }
func (h themeHost) Themes() *theme.Engine { return &h.a.themes }
func (a *App) refreshTheme() { a.shown.Palette() }
`, []string{
		`a.themes.Window()`,
		`a.themes.Order()`,
		`a.themes.Scrolled()`,
		`a.themes.Refused()`,
		`a.themes.Focus()`,
		`a.themes.Restore()`,
		`a.themes.Unlisted()`,
		`a.themes = b.themes`,
		`a.themes.State = theme.Condition{}`,
		`restore := themeHost{a}.Themes().Restore; restore()`,
		`a.shown.Palette()`,
		`a.shown.Unlisted()`,
	}, []string{
		`a.themes.Report(); a.themes.Draft()`,
		`a.shown.Open(); a.shown.Previewing(); a.shown.Returns(); a.shown.Edited(); a.shown.Field()`,
	})
	for _, name := range []string{"themeHost.Themes", "*App.refreshTheme"} {
		if strings.Contains(issues, "theme_pages.go:"+name+"\n") {
			t.Error(name, issues)
		}
	}
}

func TestRequestForTheFocusEndsOnlyInTheWindow(t *testing.T) {
	issues := judgeControllers(t, "internal/app/keyboard_pages.go", `package app
import "xggit/internal/feature/keyboard"
type App struct { keyboard keyboard.State }
func (a *App) cancelKeyboardTransfer() { a.keyboard.GivenUp() }
`, []string{
		`a.keyboard.GivenUp()`,
		`a.keyboard.Checked()`,
		`a.keyboard.Done()`,
		`a.keyboard.Unlisted()`,
		`done := a.keyboard.Done; done()`,
	}, []string{
		`a.keyboard.Waiting(); a.keyboard.Serial(); a.keyboard.Summary()`,
	})
	if strings.Contains(issues, "cancelKeyboardTransfer") {
		t.Error(issues)
	}
}

func TestHistoryAndActivityAreDrivenByTheirWindows(t *testing.T) {
	refused := []string{
		`a.operations.Mount()`,
		`a.operations.Panel()`,
		`a.operations.Drawn()`,
		`a.operations.Check()`,
		`a.operations.Install()`,
		`a.operations.Resolve()`,
		`a.operations.Next()`,
		`a.operations.Undone()`,
		`a.operations.Refresh()`,
		`a.operations.Restore()`,
		`a.operations.Unlisted()`,
		`p := &a.operations; p.Summary()`,
		`a.operations.State = operations.Fresh()`,
		`a.operations = b.operations`,
		`a.history.WithOpen()`,
		`a.records.Clear()`,
		`c := a; c.records.Clear()`,
		`f := a.records.Clear; f()`,
		`a.activity.Mount()`,
		`a.activity.Panel()`,
		`a.activity.Resolve()`,
		`a.activity.Unlisted()`,
		`a.activity.State = activity.Fresh()`,
		`a.places.WithOpen()`,
		`a.places.Restored()`,
		`open := logs.OpenLinked; open()`,
	}
	allowed := []string{
		`a.operations.Summary(); a.operations.Choices(); a.operations.Token(); a.operations.Listed(); a.operations.Retained(); a.operations.Names(); a.operations.Save()`,
		`a.operations.State = a.operations.State.With()`,
		`a.history.Open(); a.history.Session(); a.history.Query(); a.history.Expanded(); a.history.Result(); a.history.Scope()`,
		`a.records.Snapshot(); a.records.Begin(); a.records.Finish()`,
		`a.activity.Summary()`,
		`a.activity.State = a.activity.State.With()`,
		`a.places.Open(); a.places.Session(); a.places.PanelSummary(); a.places.Save()`,
	}
	judgeControllers(t, "internal/app/operations_pages.go", `package app
import ("xggit/internal/feature/activity"; "xggit/internal/feature/logs"; "xggit/internal/feature/operations"; "xggit/internal/operation")
type App struct { operations operations.Engine; history operations.State; activity activity.Engine; places activity.State; records *operation.Store }
var _ = logs.OpenLinked
`, refused, allowed)
}

func TestSettingsWindowIsDrivenByItsOwnFeature(t *testing.T) {
	issues := judgeControllers(t, "internal/app/settings_pages.go", `package app
import (
	"xggit/internal/feature/settings"
	"xggit/internal/preferences"
)
type prefs struct { preferences.Values; preferences.ControlValues; preferences.ReadingValues }
type App struct { settings settings.Engine; shown settings.State; git settings.Git; prefs prefs }
type settingsGit struct { a *App }
func (g settingsGit) Verifying() bool { return false }
func (g settingsGit) Forget() {}
type settingsHost struct { a *App }
func (h settingsHost) Settings() *settings.Engine { return &h.a.settings }
type settingsStore struct { a *App }
func (s settingsStore) Save() {}
func (s settingsStore) Values() {}
`, []string{
		`a.settings.Ready()`,
		`a.settings.Read()`,
		`a.settings.Scrolled()`,
		`a.settings.Restore()`,
		`a.settings.Order()`,
		`a.settings.Unlisted()`,
		`a.settings = b.settings`,
		`a.settings.State = settings.Fresh()`,
		`read := settingsHost{a}.Settings().Read; read()`,
		`a.shown.WithWindow()`,
		`a.shown.WithTheme()`,
		`a.shown.Rebased()`,
		`a.shown.Filled()`,
		`settingsStore{a}.Save()`,
		`save := settingsStore.Save; _ = save`,
		`a.git.Forget()`,
		`forget := a.git.Forget; forget()`,
		`settingsGit{a}.Forget()`,
		`var git interface{ Forget() } = settingsGit{a}; git.Forget()`,
		`a.prefs.ControlValues.Unlisted()`,
		`a.prefs.ReadingValues.Unlisted()`,
		`a.prefs.WithTitlebar()`,
		`a.prefs.Values.WithTitlebar()`,
		`a.prefs.With()`,
		`(*preferences.Values).WithTitlebar(&a.prefs.Values)`,
	}, []string{
		`a.git.Verifying(); settingsGit{a}.Verifying()`,
		`a.prefs.Known(); a.prefs.Form(); a.prefs.Avatars(); a.prefs.NoListHover(); a.prefs.Titlebar()`,
		`a.settings.Report(); a.settings.Token()`,
		`a.shown.Open(); a.shown.Session(); a.shown.Form(); a.shown.LimitText(); a.shown.Category(); a.shown.Shows(); a.shown.Lifetime(); a.shown.Numbers(); a.shown.Key()`,
		`settingsStore{a}.Values()`,
	})
	if strings.Contains(issues, "settings_pages.go:settingsHost.Settings\n") {
		t.Error(issues)
	}
}

func TestSettingsAreSavedOnlyWhenTheirFeatureAsks(t *testing.T) {
	var r Report
	checkFeatureControllers(&r, loadControllers(t, map[string]string{
		"internal/feature/sample/sample.go": `package sample
type Store interface { Save(); Key() string }
`,
		"internal/app/sample_pages.go": `package app
import "xggit/internal/feature/sample"
func direct(s sample.Store) { s.Save() }
func reads(s sample.Store) { _ = s.Key() }
`}))
	if len(r.Violations) != 1 || !strings.HasSuffix(r.Violations[0], "sample_pages.go:direct") {
		t.Error(r.Violations)
	}
}

func TestTheSettingsOfARepositoryAreSavedOnlyForTheirFeature(t *testing.T) {
	for _, host := range []struct{ file, name, write string }{
		{"favorites_host.go", "favoritesHost", "saveFavorites"},
		{"search_records_host.go", "searchRecordsHost", "persistPrefs"},
	} {
		for body, refused := range map[string]bool{
			`if err := h.a.` + host.write + `(); err != nil { return nil, err }; return func() { h.a.prefs.Stars = 1 }, nil`: false,
			`h.a.prefs.Stars = 1; if err := h.a.` + host.write + `(); err != nil { return nil, err }; return func() {}, nil`: true,
			`return func() { h.a.prefs.Stars = 1 }, nil`: true,
		} {
			var r Report
			checkFeatureControllers(&r, loadOwnedSamples(t, map[string]string{"internal/app/" + host.file: `package app
type prefs struct { Stars int }
type App struct { prefs prefs }
func (a *App) ` + host.write + `() error { return nil }
type ` + host.name + ` struct { a *App }
func (h ` + host.name + `) Save() (func(), error) { ` + body + ` }
`}))
			if (len(r.Violations) != 0) != refused {
				t.Error(host.name, body, r.Violations)
			}
		}
		var r Report
		checkFeatureControllers(&r, loadOwnedSamples(t, map[string]string{"internal/app/" + host.file: `package app
type App struct {}
type ` + host.name + ` struct { a *App }
func (h ` + host.name + `) Save() (func(), error) { return nil, nil }
`, "internal/app/undo_replay_effects.go": `package app
func (a *App) quiet() { if install, err := (` + host.name + `{a}).Save(); err == nil { install() } }
`}))
		if !slices.ContainsFunc(r.Violations, func(v string) bool { return strings.HasSuffix(v, "undo_replay_effects.go:*App.quiet") }) {
			t.Error(host.name, "saved past its feature", r.Violations)
		}
	}
}

func TestSettingsOfAFeatureAreWrittenBeforeTheyAreInstalled(t *testing.T) {
	for body, refused := range map[string]bool{
		`next:=s.a.prefs; if err:=s.a.persistPrefs(next);err!=nil{return nil,err};return func(){s.a.installPreferences(next)},nil`:      false,
		`next:=s.a.prefs; s.a.installPreferences(next); if err:=s.a.persistPrefs(next);err!=nil{return nil,err};return func(){},nil`:    true,
		`next:=s.a.prefs; if err:=s.a.persistPrefs(next);err!=nil{return nil,err}; s.a.installPreferences(next);return func(){},nil`:    true,
		`next:=s.a.prefs; if err:=s.a.persistPrefs(next);err!=nil{return nil,err};f:=s.a.installPreferences;return func(){f(next)},nil`: true,

		`next := s.a.prefs; if err := s.a.persistPrefs(next); err != nil { return nil, err }; return func() { s.a.prefs = next }, nil`:                                false,
		`next := s.a.prefs; if err := s.a.persistPrefs(next); err != nil { return nil, err }; return func() { s.a.prefs.Git = next.Git }, nil`:                        false,
		`next := s.a.prefs; s.a.prefs = next; if err := s.a.persistPrefs(next); err != nil { return nil, err }; return func() {}, nil`:                                true,
		`next := s.a.prefs; if err := s.a.persistPrefs(next); err != nil { return nil, err }; s.a.prefs = next; return func() {}, nil`:                                true,
		`next := s.a.prefs; s.a.prefs.Git = "x"; if err := s.a.persistPrefs(next); err != nil { return nil, err }; return func() {}, nil`:                             true,
		`next := s.a.prefs; return func() { s.a.prefs = next }, nil`:                                                                                                  true,
		`next := s.a.prefs; return func() { _ = s.a.persistPrefs(next); s.a.prefs = next }, nil`:                                                                      true,
		`next := s.a.prefs; install := func() { s.a.prefs = next }; install(); if err := s.a.persistPrefs(next); err != nil { return nil, err }; return install, nil`: true,
	} {
		var r Report
		checkFeatureControllers(&r, loadOwnedSamples(t, map[string]string{"internal/app/settings_apply.go": `package app
type prefs struct { Git string }
type App struct { prefs prefs }
func (a *App) persistPrefs(prefs) error { return nil }
func (a *App) installPreferences(next prefs){a.prefs=next}
type connectionSettings struct { a *App }
func (s connectionSettings) write() (func(), error) { ` + body + ` }
`}))
		if (len(r.Violations) != 0) != refused {
			t.Error(body, r.Violations)
		}
	}
}

// The rules name methods and functions of this repository, so that a renamed
// one cannot leave a rule that watches nothing.
func TestControllerRulesNameWhatExists(t *testing.T) {
	// Parse declarations so type parameters on a function or a receiver
	// neither hide it nor let a same-named method on another type count.
	indexes := map[string]map[string]bool{}
	names := func(pattern string) map[string]bool {
		if index, ok := indexes[pattern]; ok {
			return index
		}
		index := map[string]bool{}
		indexes[pattern] = index
		files, err := filepath.Glob(filepath.Join("../..", pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			fset := token.NewFileSet()
			parsed, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range parsed.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					receiver := ""
					if d.Recv != nil {
						receiver, _, _ = strings.Cut(rendered(fset, d.Recv.List[0].Type), "[")
						receiver += "."
					}
					index[receiver+d.Name.Name] = true
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						if typ, ok := spec.(*ast.TypeSpec); ok {
							index["type "+typ.Name.Name] = true
							if iface, ok := typ.Type.(*ast.InterfaceType); ok {
								for _, method := range iface.Methods.List {
									for _, id := range method.Names {
										index[typ.Name.Name+"."+id.Name] = true
									}
								}
							}
						}
					}
				}
			}
		}
		return index
	}
	declares := func(pattern, receiver, name string) bool {
		if receiver != "" {
			name = receiver + "." + name
		}
		return names(pattern)[name]
	}
	named := func(pattern, name string) bool { return names(pattern)["type "+name] }
	exist := func(owners []string) {
		for _, owner := range owners {
			file, function, _ := strings.Cut(owner, ":")
			receiver, method, ok := strings.Cut(function, ".")
			if !ok {
				receiver, method = "", function
			}
			if !declares("internal/"+file, receiver, method) && !named("internal/"+file, function) {
				t.Error("no function or type", owner)
			}
		}
	}
	for name, rule := range controllerRules {
		dot := strings.LastIndex(name, ".")
		for _, method := range append(slices.Collect(maps.Keys(rule.steps)), rule.free...) {
			files := strings.TrimPrefix(name[:dot], "xggit/") + "/*.go"
			if !declares(files, "*"+name[dot+1:], method) && !declares(files, name[dot+1:], method) {
				t.Error("no method", name, method)
			}
		}
		if !named(strings.TrimPrefix(name[:dot], "xggit/")+"/*.go", name[dot+1:]) {
			t.Error("no type", name)
		}
		owners := slices.Concat(append(slices.Collect(maps.Values(rule.steps)), rule.owners)...)
		if rule.keeper != "" {
			owners = append(owners, rule.keeper)
		}
		exist(owners)
	}
	for _, writers := range pageRuntimeWriters {
		exist(writers)
	}
	exist(settingsWriters)
	for name, owners := range openings {
		dot := strings.LastIndex(name, ".")
		if !declares(strings.TrimPrefix(name[:dot], "xggit/")+"/*.go", "", name[dot+1:]) {
			t.Error("no command", name)
		}
		exist(owners)
	}
}

func TestOnlyActivityJoinsTheLegacySidebarToRecentPlaces(t *testing.T) {
	issues := judgeControllers(t, "internal/app/activity_recents.go", `package app
import "xggit/internal/feature/navigator"
type App struct{ recent navigator.Recents }
func (a *App) activityRecents(){a.recent.Places()}
`, []string{"a.recent.Places()", "f:=a.recent.Places;f()"}, []string{"a.recent.Len()"})
	if strings.Contains(issues, "*App.activityRecents") {
		t.Fatal(issues)
	}
}

func TestOnlyOperationSnapshotsUseListLimitedHistory(t *testing.T) {
	issues := judgeControllers(t, "internal/app/operation_snapshot.go", `package app
import "xggit/internal/feature/history"
type App struct{ timeline history.State }
func (a *App) operationState(){_ = a.timeline.LimitedQuery}
`, []string{"a.timeline.LimitedQuery()", "f:=a.timeline.LimitedQuery;f()"}, []string{"a.timeline.Query()"})
	if strings.Contains(issues, "*App.operationState") {
		t.Fatal(issues)
	}
}

func TestWorkspaceStorageCannotEscapeToHelpers(t *testing.T) {
	judgeControllers(t, "internal/app/helper.go", `package app
 import("xggit/internal/feature/workspace";"xggit/internal/sessionstate";"xggit/internal/preferencefile";"xggit/internal/preferences")
 type App struct{ prefs preferencefile.File }
 `, []string{"workspace.Recover()", "f:=workspace.SaveNow;_ = f", "sessionstate.BackupLegacy()", "_ = sessionstate.Window", "preferencefile.Write()",
		"a.prefs.WithValues()", "f:=a.prefs.WithValues;_ = f", "preferences.ConnectionSwitches()"}, []string{"a.prefs.Values();a.prefs.Encode();a.prefs.WithoutLegacySessions()"})
}
func TestPairedStorageRejectsCapturesAndEarlyClears(t *testing.T) {
	const owner = "internal/feature/workspace/persistence.go"
	for _, v := range []struct{ file, body string }{
		{owner, "func Recover(){_ = st.RecoverPairedSnapshot}"},
		{owner, "func SaveNow(){return true,st.ClearPairedSnapshot()}"},
		{owner, "func SaveNow(){if err:=st.Save(data);err!=nil{ignore(err)};return true,st.ClearPairedSnapshot()}"},
		{owner, "func Recover(){st.HasPairedSnapshot();st.RecoverPairedSnapshot(data,settings);if err:=st.Save(data);err!=nil{st.ClearPairedSnapshot()}}"},
		{owner, "func other(){st.PreparePairedSnapshot()}"},
		{"internal/feature/body/shortcut.go", "var escape=other.ClearPairedSnapshot"},
		{"internal/app/workspace_state.go", "func loadWorkspace(){st.RecoverPairedSnapshot(data,settings)}"},
		{"internal/app/workspace_state.go", "func checkpoint(){st.ClearPairedSnapshot()}"},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), v.file, "package fake\n"+v.body, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		undoSource(&r, v.file, f)
		if len(r.Violations) == 0 {
			t.Error("accepted", v.body)
		}
	}
}

func TestCatalogReadingsCannotBeReplacedOrBorrowedByAnUnrelatedCommand(t *testing.T) {
	judgeControllers(t, "internal/app/helper.go", `package app
    import "xggit/internal/feature/catalog"
    type App struct{readings catalog.Readings}
    `, []string{
		"a.readings.Capture()", "a.readings.Install()", "a.readings.Remember()", "a.readings.Restore()", "a.readings.Forget()",
		"a.readings=b.readings", "p:=&a.readings;*p=b.readings",
	}, []string{"a.readings.Keys()", "a.readings.Find()"})
}

func TestResultProjectionCacheCannotBeReplacedOrDrivenByAnotherOwner(t *testing.T) {
	packages := loadControllers(t, map[string]string{
		"internal/app/helper.go": `package app
 import "xggit/internal/feature/pages"
 type page struct {result pages.ResultCache}
 func replace(p *page){p.result=pages.ResultCache{}}
 func leak(p *page)*pages.ResultCache{return &p.result}
 func observe(p *page){p.result.Observe()}`,
	})
	var r Report
	checkFeatureControllers(&r, packages)
	seen := strings.Join(r.Violations, "\n") + "\n"
	for _, fn := range []string{"replace", "leak", "observe"} {
		if !strings.Contains(seen, ":"+fn+"\n") {
			t.Errorf("unprotected cache operation %s: %s", fn, seen)
		}
	}
}
