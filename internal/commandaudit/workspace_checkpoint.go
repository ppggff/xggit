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
	"App.upsertCatalogRestore":                {"app.go:openConfigured"},
	"App.steerStartup":                        {"catalog_activation_commands.go:observeCatalogActivationSteering"},
	"App.restoreSession":                      {"app.go:openConfigured", "catalog_activation_commands.go:installCatalogActivation", "catalog_source_snapshot.go:prepareCatalogSourceInstallation", "repository_snapshot_read.go:publishRepositorySnapshotRead"},
	"App.restorePanels":                       {"app.go:Run", "updates_pages.go:finishWorkspaceStartup", "workspace_frame.go:beginWorkspaceFrame"},
	"App.restoreNavigatorContext":             {"navigator_checkpoint.go:installNavigatorContext"},
	"App.discardReplacedPickerRestore":        {"keyboard_host.go:installWorkspaceInputReading", "versions_checkpoint.go:capturePendingPickerCleanup", "versions_checkpoint.go:installPendingVersionFiles"},
	"workspaceRuntime.awaitNavigator":         {"navigator_checkpoint.go:installNavigatorWindow"},
	"workspaceRuntime.takeNavigator":          {"navigator_checkpoint.go:restoreNavigatorContext"},
	"workspaceRuntime.awaitPicker":            {"versions_checkpoint.go:installVersionsWindow"},
	"workspaceRuntime.takePicker":             {"versions_checkpoint.go:installPendingVersionFiles"},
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

// Only direct calls from the listed owner functions may use a table.
// In particular no table method can be passed to an arbitrary helper.
var checkpointSites = map[string][]string{
	"page.CaptureReading": {"restore.go:capturePage", "pages.go:prepareHistoryRefresh"},
	"phases.Snapshot":     {"session.go:pageSnapshot"},

	"writer.Sources":  {"catalog_checkpoint.go:encodeSourceReadings"},
	"writer.Sessions": {"workspace_checkpoint.go:encodeOpenSessions"},

	"reading.DecodeOptional": {"page_checkpoint.go:decodePagePositions"},
	"inputs.DecodeOptional":  {"page_checkpoint.go:decodePageDrafts"},
	"page.DecodeRows":        {"workspace_checkpoint.go:decodeSessionPages", "navigator_checkpoint.go:decodeSessionVisits"},
	"reading.EncodeOptional": {"page_checkpoint.go:encodePagePositions"},
	"inputs.EncodeOptional":  {"page_checkpoint.go:encodePageDrafts"},
	"page.EncodeRows":        {"workspace_checkpoint.go:encodeSessionPages", "navigator_checkpoint.go:encodeSessionVisits"},
	"page.DecodeOptional":    {"workspace_undo_codec.go:DecodePage"},
	"page.EncodeOptional":    {"workspace_undo_codec.go:EncodePage"},
	"page.Encoded":           {"workspace_inverse.go:sameClosedPage"},
	"page.Detached":          {"workspace_undo_codec.go:DetachedPage"},
	"session.DecodeSources":  {"catalog_checkpoint.go:decodeSourceReadings"},
	"session.DecodeRows":     {"workspace_checkpoint.go:decodeOpenSessions"},

	"session.Detached": {"workspace_startup.go:Detached"},

	"root.Encoded": {"workspace_codec.go:marshalSnapshot"},
	"root.Capture": {"workspace_state.go:workspaceSnapshot"},
	"root.Install": {"workspace_state.go:loadWorkspace"},

	"root.Decode":         {"workspace_codec.go:UnmarshalJSON"},
	"panels.Capture":      {"workspace_checkpoint.go:capturePanelRecord"},
	"panels.Install":      {"workspace_state.go:restorePanels"},
	"readyPanels.Install": {"workspace_state.go:restorePanels"},

	"session.Capture": {"session.go:captureSessionReading"},
	"session.Install": {"session.go:restoreSession"},

	"page.Install": {"restore.go:applyPageInputs"},

	"inputs.Capture": {"workspace_state.go:captureInputs"},
	"inputs.Install": {"workspace_state.go:applyInputs"},

	"reading.Capture": {"workspace_state.go:captureReading"},
	"reading.Install": {"workspace_state.go:restorePageReading"},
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
	if op == "page.CaptureReading" && nodePublicationText(call) != "checkpoints.page.CaptureReading(p, coveredPage)" {
		return false
	}
	if op == "phases.Snapshot" && nodePublicationText(call) != "checkpoints.phases.Snapshot(p, p.primary.Next().saved, capturePage)" {
		return false
	}
	return call.Fun == method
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
func checkpointCallbacks(r *Report, pkg *appsource.Package, owned ...*appsource.Package) map[types.Object]map[*ast.Ident]bool {
	hooks := map[types.Object]map[*ast.Ident]bool{}
	wire := newWireOwnership(pkg, owned...)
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
				if f != nil && f.Pkg() != nil && f.Pkg().Path() == checkpointPackage && f.Name() == "NewSessionWriter" {
					if !validSessionWriter(call) {
						r.Violations = append(r.Violations, "workspace writer must select the original tables and immutable trail fields")
					}
					return true
				}
				if f == nil || f.Pkg() == nil || f.Pkg().Path() != checkpointPackage || !slices.Contains([]string{"SavedPart", "Coordinate", "Embedded", "Member", "Projected", "Section", "Child"}, f.Name()) {
					return true
				}
				if len(call.Args) < 4 {
					r.Violations = append(r.Violations, "incomplete workspace binding")
					return true
				}
				projected := f.Name() == "Projected" || f.Name() == "Section"
				scoped := projected || f.Name() == "Embedded" || f.Name() == "Member"
				args := call.Args[len(call.Args)-4:]
				field := ""
				if f.Name() == "Child" {
					if len(call.Args) != 8 || !wire.child(r, call) {
						r.Violations = append(r.Violations, "workspace child must bind the matching registered subrecord")
						return true
					}
					args = call.Args[3:5]
				} else if projected {
					n := len(call.Args)
					if n < 8 {
						r.Violations = append(r.Violations, "incomplete workspace projection")
						return true
					}
					if !wire.projection(call.Args[n-4], call.Args[n-3]) {
						r.Violations = append(r.Violations, "workspace projection must copy only matching fields")
					}
					args = []ast.Expr{call.Args[n-6], call.Args[n-5], call.Args[n-2], call.Args[n-1]}
				} else if scoped {
					n := len(call.Args)
					if n < 7 {
						r.Violations = append(r.Violations, "incomplete workspace field binding")
						return true
					}
					field = wire.member(call.Args[n-3])
					if field == "" {
						r.Violations = append(r.Violations, "workspace member must be the address of one original field")
					}
					args = []ast.Expr{call.Args[n-5], call.Args[n-4], call.Args[n-2], call.Args[n-1]}
				}
				if f.Name() != "Child" {
					wire.check(r, call, f.Name() == "SavedPart" || f.Name() == "Embedded" || f.Name() == "Projected", field, projected)
				}
				for index, arg := range args {
					id, ok := arg.(*ast.Ident)
					if ok && pkg.Info.Uses[id] == types.Universe.Lookup("nil") && (!scoped || index < 2) {
						continue
					}
					foreign := scoped && index >= 2
					if s, ok := arg.(*ast.SelectorExpr); ok && foreign {
						id = s.Sel
					}
					var hook *types.Func
					if id != nil {
						hook, _ = pkg.Info.Uses[id].(*types.Func)
					}
					named := hook != nil && hook.Signature().Recv() == nil
					if foreign {
						named = named && hook.Pkg() != nil && strings.HasPrefix(hook.Pkg().Path(), featurePackage+"/") && wire.source(hook).fn != nil
						if index == 3 && named {
							other := checkpointCallee(pkg, args[2])
							named = other != nil && other.Pkg() == hook.Pkg()
						}
					} else {
						named = named && hook.Pkg() == pkg.Host && strings.HasSuffix(pkg.FileSet.PositionFor(hook.Pos(), false).Filename, "_checkpoint.go")
					}
					if !named {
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

func checkWorkspaceAuthority(r *Report, pkg *appsource.Package, owned ...*appsource.Package) {
	if pkg.Path != appsource.Path {
		return
	}
	registry := pkg.Host.Scope().Lookup("checkpoints")
	hooks := checkpointCallbacks(r, pkg, owned...)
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
				if !undoBindingUse(pkg, where, id, obj, stack) {
					issue("undo binding escapes its owner")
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
					case "Register", "SavedPart", "Coordinate", "Embedded", "Member", "Projected", "Section", "Child", "NewSessionWriter", "NewParts", "Complete", "Nested":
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

func validSessionWriter(call *ast.CallExpr) bool {
	if len(call.Args) != 6 || nodePublicationText(call.Args[0]) != "tables.session" || nodePublicationText(call.Args[1]) != "tables.page" {
		return false
	}
	for i, field := range []string{"Trail.Visits", "Query.Tips", "RequestedQuery", "Query.Tips"} {
		f, ok := call.Args[i+2].(*ast.FuncLit)
		if !ok || len(f.Body.List) != 1 || len(f.Type.Params.List) != 1 || len(f.Type.Params.List[0].Names) != 1 {
			return false
		}
		param := f.Type.Params.List[0].Names[0].Name
		if nodePublicationText(f.Body.List[0]) != "return &"+param+"."+field {
			return false
		}
	}
	return true
}

// The codec is a type argument, never a second callable registry. The
// projection holds the actual live owners, which are not visible to Queue.
func undoBindingUse(pkg *appsource.Package, where string, id *ast.Ident, obj types.Object, stack []ast.Node) bool {
	if obj.Pkg() != pkg.Host {
		return true
	}
	scope := pkg.Host.Scope()
	if obj == scope.Lookup("undoCodec") {
		if len(stack) == 0 {
			return false
		}
		if f, ok := stack[0].(*ast.FuncDecl); ok && f.Recv != nil && len(f.Recv.List) == 1 && f.Recv.List[0].Type == id {
			return slices.Contains([]string{"workspace_undo_codec.go:EncodeFilter", "workspace_undo_codec.go:DecodeFilter", "workspace_undo_codec.go:EncodePage", "workspace_undo_codec.go:DecodePage", "workspace_undo_codec.go:DetachedPage"}, where)
		}
		var x ast.Expr
		switch a := stack[len(stack)-1].(type) {
		case *ast.IndexExpr:
			x = a.X
		case *ast.IndexListExpr:
			x = a.X
		default:
			return false
		}
		return slices.Contains([]string{
			"workspace_undo_codec.go::undo.Candidate",
			"workspace_undo_codec.go:loadUndo:undo.LoadEntries",
			"undo_checkpoint.go:encodeSessionUndo:undo.EncodeStack",
			"undo_checkpoint.go:decodeSessionUndo:undo.DecodeStack",
		}, where+":"+nodePublicationText(x))
	}
	if obj == scope.Lookup("undoProjection") {
		return where == "undo_receipts.go:undoProjectionOf" || where == "undo_receipts.go:prepareUndoProjection"
	}
	if obj == scope.Lookup("stagedUndo") {
		return where == "undo_receipts.go:" || where == "undo_receipts.go:stageUndo"
	}
	if obj == scope.Lookup("undoProjectionOf") {
		n := len(stack)
		if n == 0 {
			return false
		}
		c, ok := stack[n-1].(*ast.CallExpr)
		if !ok || c.Fun != id || nodePublicationText(c) != "undoProjectionOf(e)" {
			return false
		}
		switch where {
		case "undo_receipts.go:stageUndo", "undo_receipts.go:consumeUndoReceipt", "undo_commands.go:prepareUndoMove":
			return true
		case "undo_commands.go:applyUndoReplay", "favorites_host.go:Save", "history_read_result.go:publishCommandHistoryResult", "workspace_commands.go:applyWorkspace":
			if n < 2 {
				return false
			}
			expr, ok := stack[n-2].(*ast.BinaryExpr)
			return ok && expr.X == c && expr.Op == token.EQL && nodePublicationText(expr.Y) == "nil"
		}
		return false
	}
	if f, ok := obj.(*types.Func); ok && f.Signature().Recv() != nil && receiverName(f.Signature().Recv().Type()) == "undoCodec" {
		return false
	}
	return true
}
