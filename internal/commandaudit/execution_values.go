package commandaudit

import (
	"go/ast"
	"regexp"
	"slices"
)

// An execution keeps its prepared target and coordination values by type. Each
// is read through one function beside its type, which does nothing else, so
// other rules treat such a call as reading a field.
var executionLookups = map[string]string{
	"auxiliaryOf":      "internal/app/auxiliary_commands.go",
	"cancelOf":         "internal/app/task_cancel_commands.go",
	"clipboardOf":      "internal/app/clipboard_commands.go",
	"collaborationOf":  "internal/app/collaboration_commands.go",
	"configurationOf":  "internal/app/execution_configuration_commands.go",
	"directoryOf":      "internal/app/tree_directory_commands.go",
	"domainOwnerOf":    "internal/app/command_steering.go",
	"exportOf":         "internal/app/export_commands.go",
	"fileOf":           "internal/app/file_selection_execution.go",
	"filesViewOf":      "internal/app/files_view_commands.go",
	"lifecycleOf":      "internal/app/read_lifecycle.go",
	"locateOf":         "internal/app/history_location_execution.go",
	"navigationOf":     "internal/app/navigation_receipts.go",
	"panelsOf":         "internal/app/panel_coordination.go",
	"preferencesOf":    "internal/app/repository_preferences_commands.go",
	"readerOf":         "internal/app/reader_commands.go",
	"recordOf":         "internal/app/command_record.go",
	"selectionOf":      "internal/app/history_selection.go",
	"sequenceOf":       "internal/app/command_sequence_model.go",
	"sequenceOwnerOf":  "internal/app/command_sequence_model.go",
	"sharedProfileOf":  "internal/app/shared_profile_commands.go",
	"sidebarOf":        "internal/app/sidebar_commands.go",
	"tagOf":            "internal/app/tag_open_execution.go",
	"themeImportOf":    "internal/app/theme_file_commands.go",
	"undoOf":           "internal/app/undo_commands.go",
	"undoProjectionOf": "internal/app/undo_receipts.go",
	"workspaceOf":      "internal/app/workspace_commands.go",
}

// Values kept with an execution change only here.
var executionAttachers = []string{
	"internal/app/command_record.go:beginCommandRecord",
	"internal/app/command_record.go:finishCommandRecord",
	"internal/app/command_steering.go:prepareCommandInvocation",
	"internal/app/command_steering.go:bindCommandRepository",
	"internal/app/history_location_execution.go:publishHistoryLocation",
	"internal/app/navigation_receipts.go:prepareNavigationProjection",
	"internal/app/panel_coordination.go:preparePanelCoordination",
	"internal/app/ui_command_execution.go:executeUICommand",
	"internal/app/undo_receipts.go:prepareUndoProjection",
}

var executionLookup = regexp.MustCompile(`^\{\s*return valueOf\[\w+\]\(e\)\s*\}$`)

const sequenceOwnerLookup = "{\n\tif v := valueOf[sequenceParent](e); v != nil {\n\t\treturn v.run\n\t}\n\treturn nil\n}"

// executionLookupCall reports a lookup on a plain name or field path.
func executionLookupCall(call *ast.CallExpr) bool {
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
	if !application(rel) {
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
				if rel != owner || fn.Recv != nil || len(params) != 1 || len(params[0].Names) != 1 || params[0].Names[0].Name != "e" || nodePublicationText(params[0].Type) != "*uiCommandExecution" ||
					!executionLookup.MatchString(body) && (name != "sequenceOwnerOf" || body != sequenceOwnerLookup) {
					r.Violations = append(r.Violations, "execution lookup does more than read: "+rel+":"+name)
				}
				continue
			}
		}
		if rel == "internal/app/ui_command_types.go" && fn != nil && slices.Contains([]string{"attach", "valueOf", "detachValue"}, name) {
			continue
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.Ident:
				if v.Name == "valueOf" {
					r.Violations = append(r.Violations, "execution value read outside its lookup: "+rel+":"+name)
				}
				if v.Name == "detachValue" && !slices.Contains(executionAttachers, rel+":"+name) {
					r.Violations = append(r.Violations, "execution value changed outside its owner: "+rel+":"+name)
				}
			case *ast.SelectorExpr:
				if (v.Sel.Name == "attach" || v.Sel.Name == "attached") && !slices.Contains(executionAttachers, rel+":"+name) {
					r.Violations = append(r.Violations, "execution value changed outside its owner: "+rel+":"+name)
				}
			case *ast.AssignStmt:
				for _, left := range v.Lhs {
					if sel, ok := left.(*ast.SelectorExpr); ok && sel.Sel.Name == "intent" {
						r.Violations = append(r.Violations, "execution target replaced after preparation: "+rel+":"+name)
					}
				}
			}
			return true
		})
	}
}
