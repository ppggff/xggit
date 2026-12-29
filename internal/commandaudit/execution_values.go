package commandaudit

import (
	"go/ast"
	"regexp"
	"slices"
)

// An execution keeps its prepared target and coordination values by type. Each
// is read through a single lookup or an exact typed read at a named site, so
// other rules treat such a call as reading a field.
var executionLookups = map[string]string{
	"auxiliaryOf":      "internal/app/auxiliary_commands.go",
	"cancelOf":         "internal/app/task_cancel_commands.go",
	"clipboardOf":      "internal/app/clipboard_commands.go",
	"collaborationOf":  "internal/app/collaboration_commands.go",
	"domainOwnerOf":    "internal/app/command_steering.go",
	"exportOf":         "internal/app/export_pages.go",
	"transitionOf":     "internal/app/reading_transition.go",
	"lifecycleOf":      "internal/app/read_lifecycle.go",
	"locateOf":         "internal/app/history_location_execution.go",
	"navigationOf":     "internal/app/navigation_receipts.go",
	"panelsOf":         "internal/app/panel_coordination.go",
	"recordOf":         "internal/app/command_record.go",
	"selectionOf":      "internal/app/history_selection.go",
	"sequenceOf":       "internal/app/command_sequence_model.go",
	"sequenceOwnerOf":  "internal/app/command_sequence_model.go",
	"sidebarOf":        "internal/app/sidebar_commands.go",
	"tagOf":            "internal/app/tag_pages.go",
	"undoOf":           "internal/app/undo_commands.go",
	"undoProjectionOf": "internal/app/undo_receipts.go",
	"workspaceOf":      "internal/app/workspace_commands.go",
}

// Values kept with an execution change only here.
var executionAttachers = []string{
	"internal/app/command_record.go:beginCommandRecord",
	"internal/app/command_record.go:finishCommandRecord",
	"internal/app/command_domain_route.go:readingPage",
	"internal/app/command_domain_route.go:bindExecution",
	"internal/app/command_steering.go:prepareCommandInvocation",
	"internal/app/command_steering.go:bindCommandRepository",
	"internal/app/history_location_execution.go:publishHistoryLocation",
	"internal/app/navigation_receipts.go:prepareNavigationProjection",
	"internal/app/panel_coordination.go:preparePanelCoordination",
	"internal/app/ui_command_execution.go:executeUICommand",
	"internal/app/undo_receipts.go:prepareUndoProjection",
}

// Where a feature's own guard of its background reads is found, and whether it
// keeps a command out of the history.
var executionReaders = []string{"internal/app/task_guard.go:typedTaskGuard"}

var executionLookup = regexp.MustCompile(`^\{\s*return cmdexec\.ValueOf\[[\w.]+\]\(e\)\s*\}$`)

const sequenceOwnerLookup = "{\n\tif v := cmdexec.ValueOf[sequenceParent](e); v != nil {\n\t\treturn v.run\n\t}\n\treturn nil\n}"

// Only these host operations consume a prepared file choice. Require an
// immediate call on the named execution, never an escaped lookup function.
func fileSelectionRead(call *ast.CallExpr) *ast.SelectorExpr {
	index, ok := call.Fun.(*ast.IndexExpr)
	if !ok || len(call.Args) != 1 || call.Ellipsis.IsValid() {
		return nil
	}
	sel, ok := index.X.(*ast.SelectorExpr)
	if !ok || nodePublicationText(sel) != "cmdexec.ValueOf" || nodePublicationText(index.Index) != "body.Selection" {
		return nil
	}
	return sel
}

var selectionReaders = map[string]string{
	"internal/app/ui_command_execution.go:executeUICommand":           "execution",
	"internal/app/navigation_receipts.go:prepareNavigationProjection": "e",
	"internal/app/file_selection_execution.go:commitFileSelection":    "e",
	"internal/app/file_selection_execution.go:fileRequestState":       "e",
}

// executionLookupCall reports a lookup on a plain name or field path.
func executionLookupCall(call *ast.CallExpr) bool {
	if fileSelectionRead(call) != nil {
		return plainPath(call.Args[0])
	}
	id, ok := call.Fun.(*ast.Ident)
	return ok && executionLookups[id.Name] != "" && len(call.Args) == 1 && plainPath(call.Args[0])
}

func plainPath(expr ast.Expr) bool {
	switch v := expr.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return plainPath(v.X)
	}
	return false
}

func executionValueSource(r *Report, rel string, file *ast.File) {
	if !application(rel) || executionSource(rel) {
		return
	}
	for _, decl := range file.Decls {
		name := ""
		fn, _ := decl.(*ast.FuncDecl)
		if fn != nil {
			name = fn.Name.Name
			if owner := executionLookups[name]; owner != "" {
				params := fn.Type.Params.List
				body := nodePublicationText(fn.Body)
				if rel != owner || fn.Recv != nil || len(params) != 1 || len(params[0].Names) != 1 || params[0].Names[0].Name != "e" || nodePublicationText(params[0].Type) != "*cmdexec.Execution" ||
					!executionLookup.MatchString(body) && (name != "sequenceOwnerOf" || body != sequenceOwnerLookup) {
					r.Violations = append(r.Violations, "execution lookup does more than read: "+rel+":"+name)
				}
				continue
			}
		}
		var read *ast.SelectorExpr
		arg := selectionReaders[rel+":"+name]
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.CallExpr:
				if arg != "" {
					if s := fileSelectionRead(v); s != nil && nodePublicationText(v.Args[0]) == arg {
						read = s
					}
				}
			case *ast.SelectorExpr:
				if v == read {
					return true
				}
				text := nodePublicationText(v)
				if text == "cmdexec.ValueOf" || text == "cmdexec.IntentAs" && !slices.Contains(executionReaders, rel+":"+name) {
					r.Violations = append(r.Violations, "execution value read outside its lookup: "+rel+":"+name)
				}
				if (text == "cmdexec.Detach" || v.Sel.Name == "Attach") && !slices.Contains(executionAttachers, rel+":"+name) {
					r.Violations = append(r.Violations, "execution value changed outside its owner: "+rel+":"+name)
				}
			}
			return true
		})
	}
}
