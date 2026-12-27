package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// Live installation is an authority. Calling a perfectly good adapter from a
// widget or retaining one as a method value would bypass the normal lifecycle.
// These keys name the actual declaration, not an identifier's spelling.
const checkpointPackage = "xggit/internal/feature/workspace"

var installationSites = map[string][]string{
	"App.queueWorkspaceStartup":               {"app.go:Run"},
	"App.finishStartupPaths":                  {"source_navigation.go:installSessionState", "unavailable.go:addUnavailable"},
	"App.forgetStartupFocus":                  {"session.go:nextOpen"},
	"App.upsertCatalogRestore":                {"app.go:openConfigured"},
	"App.resetStartupNavigation":              {"session.go:nextOpen", "workspace_startup.go:queueWorkspaceStartup"},
	"App.steerStartup":                        {"catalog_activation_commands.go:observeCatalogActivationSteering"},
	"App.restoreSession":                      {"app.go:openConfigured", "catalog_activation_commands.go:installCatalogActivation", "catalog_source_snapshot.go:prepareCatalogSourceInstallation", "repository_snapshot_read.go:publishRepositorySnapshotRead"},
	"App.restorePanels":                       {"app.go:Run", "updates_pages.go:finishWorkspaceStartup", "workspace_frame.go:beginWorkspaceFrame"},
	"App.restoreNavigatorContext":             {"navigator_checkpoint.go:installNavigatorContext"},
	"App.restorePendingVersionFiles":          {"versions_checkpoint.go:installPendingVersionFiles"},
	"App.discardReplacedPickerRestore":        {"keyboard_host.go:installWorkspaceInputReading", "versions_checkpoint.go:capturePendingPickerCleanup", "versions_checkpoint.go:restorePendingVersionFiles"},
	"workspaceRuntime.awaitNavigator":         {"navigator_checkpoint.go:installNavigatorWindow"},
	"workspaceRuntime.takeNavigator":          {"navigator_checkpoint.go:restoreNavigatorContext"},
	"workspaceRuntime.awaitPicker":            {"versions_checkpoint.go:installVersionsWindow"},
	"workspaceRuntime.takePicker":             {"versions_checkpoint.go:restorePendingVersionFiles"},
	"workspaceRuntime.replacedPicker":         {"versions_checkpoint.go:discardReplacedPickerRestore"},
	"workspaceRuntime.discardPendingPose":     {"versions_checkpoint.go:discardReplacedPickerRestore"},
	"workspaceRuntime.installFocusRecord":     {"input_checkpoint.go:installFocusedInputs"},
	"workspaceRuntime.acceptFocus":            {"keyboard_host.go:updateKeyboardFocus", "keyboard_pages.go:cancelKeyboardTransfer"},
	"workspaceRuntime.replaceResumeToken":     {"restart_pages.go:Checkpoint"},
	"workspaceRuntime.acceptInputReport":      {"keyboard_host.go:installWorkspaceInputReading"},
	"workspaceRuntime.renameInputKeys":        {"catalog_pages.go:Rename"},
	"workspaceRuntime.restoreDefinitionFocus": {"palette_checkpoint.go:installLegacyDefinitionFocus"},
	"workspaceRuntime.confirmWorkspaceSave":   {"paired_preferences.go:preparePairedPreferenceSnapshot", "catalog_source_execution.go:acceptCatalogSource", "catalog_closing_snapshot.go:persistCatalogClosingSnapshot"},
	"workspaceRuntime.blockWorkspaceSave":     {"paired_preferences.go:writePairedPreferenceSnapshot"},
	"restoredSessionPage":                     {"workspace_checkpoint.go:installSessionPages"},
	"applyPageInputs":                         {"workspace_checkpoint.go:restoredSessionPage", "page_checkpoint.go:applyRestoredPageInputs", "blame_pages.go:awaitBlame", "page_restore_read.go:beginPageRestore", "workspace_inverse.go:prepareInverse", "page_visits.go:applyVisit"},
	"applyRestoredPageInputs":                 {"blame_pages.go:awaitBlame", "page_restore_read.go:installRestoredPageRead"},
	"applyInputs":                             {"page_checkpoint.go:applyRestoredPageInputs", "page_checkpoint.go:installPageDrafts"},
	"restorePageReading":                      {"page_checkpoint.go:installPagePositions"},
	"restoreHistoryReading":                   {"history_read_result.go:installHistoryResult"},
	"restoreReadingPreview":                   {"file_content.go:installFileContent", "filebody_result.go:installFileBodyResult"},
}

// No installed table may be captured, returned, passed to another consumer or
// edited after bootstrap. Only wire conversion may pass a method to a loop.
var checkpointSites = map[string][]string{
	"root.Capture":        {"workspace_state.go:workspaceSnapshot"},
	"root.Install":        {"workspace_state.go:loadWorkspace"},
	"root.Encode":         {"workspace_codec_values.go:encoded"},
	"root.Decode":         {"workspace_codec_values.go:decodeState"},
	"panels.Capture":      {"workspace_checkpoint.go:capturePanelRecord"},
	"panels.Install":      {"workspace_state.go:restorePanels"},
	"readyPanels.Install": {"workspace_state.go:restorePanels"},
	"panels.Encode":       {"workspace_checkpoint.go:encodePanelRecord"},
	"panels.Decode":       {"workspace_checkpoint.go:decodePanelRecord"},
	"session.Capture":     {"session.go:captureSessionReading"},
	"session.Install":     {"session.go:restoreSession"},
	"session.Encode":      {"workspace_codec_values.go:encodeAppSavedSession", "workspace_checkpoint.go:encodeCheckpointSession", "workspace_checkpoint.go:encodeSessions"},
	"session.Decode":      {"workspace_codec_values.go:decodeAppSavedSession", "workspace_checkpoint.go:decodeOpenSessions"},
	"page.Capture":        {"restore.go:capturePage"},
	"waiting.Capture":     {"session.go:pageSnapshot"},
	"ready.Capture":       {"session.go:pageSnapshot"},
	"page.Install":        {"restore.go:applyPageInputs"},
	"page.Encode":         {"workspace_codec_values.go:encodeAppSavedPage", "workspace_checkpoint.go:encode", "workspace_checkpoint.go:encodeSessionPages", "workspace_checkpoint.go:encodeAppSavedTrail", "undo_checkpoint.go:encodeAppSavedUndo", "workspace_undo_codec.go:cmdState"},
	"page.Decode":         {"workspace_codec_values.go:decodeAppSavedPage", "workspace_checkpoint.go:decodeSessionPages", "workspace_checkpoint.go:decodeAppSavedTrail", "undo_checkpoint.go:decodeAppSavedUndo"},
	"inputs.Capture":      {"workspace_state.go:captureInputs"},
	"inputs.Install":      {"workspace_state.go:applyInputs"},
	"inputs.Encode":       {"workspace_codec_values.go:encodeAppPageInputs", "page_checkpoint.go:encodePageDrafts"},
	"inputs.Decode":       {"workspace_codec_values.go:decodeAppPageInputs", "page_checkpoint.go:decodePageDrafts"},
	"reading.Capture":     {"workspace_state.go:captureReading"},
	"reading.Install":     {"workspace_state.go:restorePageReading"},
	"reading.Encode":      {"workspace_codec_values.go:encodeAppPageReading", "page_checkpoint.go:encodePagePositions"},
	"reading.Decode":      {"workspace_codec_values.go:decodeAppPageReading", "page_checkpoint.go:decodePagePositions"},
}

func checkpointUse(pkg *appsource.Package, id *ast.Ident, where string, stack []ast.Node) bool {
	n := len(stack)
	if n == 0 {
		return false
	}
	if set, ok := stack[n-1].(*ast.AssignStmt); ok {
		return where == "command_registry.go:init" && set.Tok == token.ASSIGN && len(set.Lhs) == 1 && set.Lhs[0] == id && len(set.Rhs) == 1 && nodePublicationText(set.Rhs[0]) == "registerWorkspace(checkpointParts(features))"
	}
	if n < 3 {
		return false
	}
	field, ok := stack[n-1].(*ast.SelectorExpr)
	if !ok || field.X != id {
		return false
	}
	method, ok := stack[n-2].(*ast.SelectorExpr)
	if !ok || method.X != field {
		return false
	}
	op := field.Sel.Name + "." + method.Sel.Name
	if !slices.Contains(checkpointSites[op], where) {
		return false
	}
	call, ok := stack[n-3].(*ast.CallExpr)
	if !ok {
		return false
	}
	deferred := false
	for _, node := range stack {
		switch node.(type) {
		case *ast.FuncLit, *ast.GoStmt:
			return false
		case *ast.DeferStmt:
			deferred = true
		}
	}
	if deferred != (op == "readyPanels.Install") {
		return false
	}
	if call.Fun == method {
		return true
	}
	if method.Sel.Name != "Encode" && method.Sel.Name != "Decode" || len(call.Args) != 2 || call.Args[1] != method {
		return false
	}
	f := checkpointCallee(pkg, call.Fun)
	return f != nil && f.Pkg() != nil && f.Pkg().Path() == "xggit/internal/workspacecodec" && (f.Name() == "Optional" || f.Name() == "Records")
}

func checkpointCallee(pkg *appsource.Package, expr ast.Expr) *types.Func {
	switch v := ast.Unparen(expr).(type) {
	case *ast.IndexExpr:
		return checkpointCallee(pkg, v.X)
	case *ast.IndexListExpr:
		return checkpointCallee(pkg, v.X)
	case *ast.SelectorExpr:
		return checkpointCallee(pkg, v.Sel)
	case *ast.Ident:
		f, _ := pkg.Info.Uses[v].(*types.Func)
		return f
	}
	return nil
}

// Collect the exact hook symbols connected to the feature manifest, including
// the coordinated steps for nested records. No second path can call a hook.
func checkpointCallbacks(r *Report, pkg *appsource.Package) map[types.Object]map[*ast.Ident]bool {
	hooks := map[types.Object]map[*ast.Ident]bool{}
	wire := newWireOwnership(pkg)
	for _, file := range pkg.Files {
		if filepath.Base(pkg.FileSet.PositionFor(file.Pos(), false).Filename) != "workspace_registry.go" {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "registerWorkspace" || fn.Recv != nil {
				continue
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				f := checkpointCallee(pkg, call.Fun)
				if f == nil || f.Pkg() == nil || f.Pkg().Path() != checkpointPackage || (f.Name() != "SavedPart" && f.Name() != "Coordinate") {
					return true
				}
				if len(call.Args) < 4 {
					r.Violations = append(r.Violations, "incomplete workspace binding")
					return true
				}
				wire.check(r, call, f.Name() == "SavedPart")
				for _, arg := range call.Args[len(call.Args)-4:] {
					id, ok := arg.(*ast.Ident)
					if ok && pkg.Info.Uses[id] == types.Universe.Lookup("nil") {
						continue
					}
					var hook *types.Func
					if ok {
						hook, _ = pkg.Info.Uses[id].(*types.Func)
					}
					if hook == nil || hook.Pkg() != pkg.Host || hook.Signature().Recv() != nil || !strings.HasSuffix(pkg.FileSet.PositionFor(hook.Pos(), false).Filename, "_checkpoint.go") {
						r.Violations = append(r.Violations, "workspace binding needs a named adapter: "+nodePublicationText(arg))
						continue
					}
					if hooks[hook] == nil {
						hooks[hook] = map[*ast.Ident]bool{}
					}
					hooks[hook][id] = true
				}
				return true
			})
		}
	}
	wire.complete(r)
	return hooks
}

func checkWorkspaceAuthority(r *Report, pkg *appsource.Package) {
	if pkg.Path != appsource.Path {
		return
	}
	registry := pkg.Host.Scope().Lookup("checkpoints")
	hooks := checkpointCallbacks(r, pkg)
	for _, file := range pkg.Files {
		name := filepath.Base(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
		for _, decl := range file.Decls {
			where := name + ":"
			if fn, ok := decl.(*ast.FuncDecl); ok {
				where += fn.Name.Name
			}
			ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				obj := pkg.Info.Uses[id]
				if obj == nil {
					return true
				}
				issue := func(reason string) {
					r.Violations = append(r.Violations, "workspace checkpoint "+reason+": "+where+" "+id.Name)
				}
				if obj == registry && !checkpointUse(pkg, id, where, stack) {
					issue("registry escapes its owner")
				}
				if refs := hooks[obj]; refs != nil && !refs[id] {
					issue("adapter escapes registration")
				}
				fn, ok := obj.(*types.Func)
				if !ok || fn.Pkg() == nil {
					return true
				}
				if fn.Pkg().Path() == checkpointPackage {
					switch fn.Name() {
					case "Register", "SavedPart", "Coordinate", "NewParts", "Complete", "Nested":
						if where != "workspace_registry.go:registerWorkspace" {
							issue("builders escape registration")
						}
					}
				}
				if fn.Pkg() != pkg.Host {
					return true
				}
				i := len(stack) - 1
				var expr ast.Expr = id
				if i >= 0 {
					if sel, ok := stack[i].(*ast.SelectorExpr); ok && sel.Sel == id {
						expr = sel
						i--
					}
				}
				var call *ast.CallExpr
				if i >= 0 {
					call, _ = stack[i].(*ast.CallExpr)
				}
				direct := call != nil && call.Fun == expr
				key := rosterFunction(fn)
				if key == "registerWorkspace" || key == "checkpointParts" {
					boot := where == "command_registry.go:init" && direct
					if !boot {
						issue("factory escapes bootstrap")
					}
				}
				if callers, ok := installationSites[key]; ok && (!direct || !slices.Contains(callers, where)) {
					issue("installation outside lifecycle")
				}
				return true
			})
		}
	}
}

// Review every live adapter together with its exact bootstrap order and the
// caller which can publish it. The wire-only functions get field-level tests.
func workspaceBoundary(rel, name string) bool {
	if !strings.HasPrefix(rel, "internal/app/") {
		return false
	}
	if strings.HasSuffix(rel, "_checkpoint.go") && !strings.HasPrefix(name, "encode") && !strings.HasPrefix(name, "decode") {
		return true
	}
	switch filepath.Base(rel) {
	case "workspace_registry.go", "workspace_startup.go", "workspace_recovery.go", "workspace_commands.go", "workspace_tab_transition.go", "unavailable.go", "session.go":
		return true
	}
	return false
}
