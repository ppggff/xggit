package commandaudit

import (
	"go/ast"
	"go/types"
	"slices"
	"xggit/internal/appsource"
)

// When a controller publishes through its owning host, restrict access to
// that host method to the original callers. A method value that escapes the
// call site could install later, without the original execution's guard.
var hostInstallations = map[string][]string{
	"closeSequencePanels":   {"app/command_sequence_execution.go:*App.startSequencePlan"},
	"newSequenceFrame":      {"app/command_sequence_execution.go:sequenceBridge.OpenFrame"},
	"executeSequenceLeaf":   {"app/command_sequence_execution.go:sequenceBridge.Invoke"},
	"finishSequenceRun":     {"app/command_sequence_execution.go:sequenceBridge.Complete"},
	"dispatchSequenceStep":  {"app/command_sequence_execution.go:*App.executeSequenceLeaf"},
	"withLocationBinding":   {"app/history_location_execution.go:*App.applyHistoryLocation", "app/tag_pages.go:tagHost.Read"},
	"locationCommitTask":    {"app/history_location_execution.go:*App.publishHistoryLocation"},
	"dismissCommandWindow":  {"app/auxiliary_commands.go:*App.resolvePanelClose"},
	"yieldCommandWindow":    {"app/panel_open_commands.go:*App.applyPanelOpen"},
	"showCommandPanel":      {"app/panel_open_commands.go:*App.applyPanelOpen"},
	"installCommandReading": {"app/reader_pages.go:*bodyHost.InstallReader"},
}

// These methods also count as settings writes when checking that a host
// defers installation until its feature accepts the completed write.
var preferenceInstallations = map[string][]string{
	"installPreferences":       {"app/cli_commands.go:cliHost.Coordinate", "app/display_panels.go:*App.panelPlan", "app/editor_display.go:*App.editorPlan", "app/settings_apply.go:connectionSettings.write", "app/settings_pages.go:settingsStore.Save", "app/theme_pages.go:themeSettings.Save", "app/toolbar_use.go:*App.coordinateToolbarUse"},
	"installBrowserVisits":     {"app/browse_pages.go:browseSettings.SaveVisits"},
	"installFavoriteLists":     {"app/favorites_host.go:favoritesHost.Save", "app/favorites_inverse.go:favoriteInverse.applyInverse"},
	"installSearchLists":       {"app/search_records_host.go:searchRecordsHost.Save"},
	"installGraphSpacing":      {"app/graph_spacing_commands.go:*historyHost.SetSpacing"},
	"installSidebarVisibility": {"app/keyboard_pages.go:keyboardHost.Show"},
	"keepSearchRecords":        {"app/search_records.go:*App.rememberSearch"},
	"installOpenReadings":      {"app/session.go:*App.captureSessions", "app/workspace_checkpoint.go:installOpenSessions", "app/catalog_closing_snapshot.go:*App.installCatalogClosingSnapshot", "app/catalog_source_execution.go:*App.installCatalogSource", "app/catalog_persistence.go:*App.catalogPrepareRestore"},
	"redirectActiveSource":     {"app/catalog_persistence.go:*App.catalogPrepareRestore"},
}

func checkHostInstallation(pkg *appsource.Package, owner string, sel *ast.SelectorExpr, s *types.Selection, stack []ast.Node, issue func(string)) {
	want := "App"
	allowed, guarded := hostInstallations[sel.Sel.Name]
	if action, ok := publicationAccess[sel.Sel.Name]; ok {
		want, allowed, guarded = action.receiver, action.callers, true
	} else if task, ok := taskAccess[sel.Sel.Name]; ok {
		want, allowed, guarded = task.receiver, task.callers, true
	}
	if !guarded {
		allowed, guarded = preferenceInstallations[sel.Sel.Name]
	}
	if !guarded || s.Obj().Pkg() != pkg.Host {
		return
	}
	call, immediate := stack[len(stack)-1].(*ast.CallExpr)
	if !immediate || call.Fun != sel || s.Kind() != types.MethodVal || receiverName(s.Recv()) != want || !slices.Contains(allowed, owner) {
		issue("driven outside its lifecycle by " + sel.Sel.Name)
	}
}
