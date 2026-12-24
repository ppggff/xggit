package commandaudit

import (
	"go/ast"
	"go/token"
	"path"
	"strings"
)

// Receipt facts are defined once, beside the type they report. Their order and
// names are part of the published format, so they are listed here.
var receiptFacts = map[string]string{
	"PanelFact":                  "internal/feature/panel.go",
	"bodyFact":                   "internal/app/read_lifecycle.go",
	"catalogFact":                "internal/app/execution_configuration_commands.go",
	"clipboardFact":              "internal/app/clipboard_commands.go",
	"configurationFact":          "internal/app/reading_configuration.go",
	"directoryFact":              "internal/app/directory_read_execution.go",
	"executionConfigurationFact": "internal/app/execution_configuration_commands.go",
	"exportFact":                 "internal/app/export_commands.go",
	"favoriteFact":               "internal/app/repository_preferences_commands.go",
	"fileTreeFact":               "internal/app/files_view_commands.go",
	"graphFact":                  "internal/app/history_graph_commands.go",
	"historyInputsFact":          "internal/app/history_input_commands.go",
	"historyWindowFact":          "internal/app/history_load_commands.go",
	"installationFact":           "internal/app/update_install_commands.go",
	"jobsFact":                   "internal/app/task_cancel_commands.go",
	"lifecycleFact":              "internal/app/read_lifecycle.go",
	"logConsoleFact":             "internal/app/log_console_commands.go",
	"logMaintenanceFact":         "internal/app/log_maintenance_commands.go",
	"logSnapshotFact":            "internal/app/log_read_commands.go",
	"objectFact":                 "internal/app/tag_open_execution.go",
	"presentationFact":           "internal/app/reading_presentation.go",
	"profileFact":                "internal/app/shared_profile_commands.go",
	"readerFact":                 "internal/app/reader_commands.go",
	"readingFact":                "internal/app/reading_transition.go",
	"recoveryFact":               "internal/app/update_recovery_commands.go",
	"referenceScopeFact":         "internal/app/reference_scope_commands.go",
	"restartFact":                "internal/app/restart_commands.go",
	"resultSelectionFact":        "internal/app/result_selection.go",
	"searchRecordFact":           "internal/app/repository_preferences_commands.go",
	"sidebarFact":                "internal/app/repository_preferences_commands.go",
	"sidebarInteractionFact":     "internal/app/sidebar_commands.go",
	"sshConnectionFact":          "internal/app/ssh_open_completion.go",
	"taskFact":                   "internal/app/task_cancel_commands.go",
	"themeFact":                  "internal/app/theme_edit_commands.go",
	"titlebarFact":               "internal/app/titlebar_commands.go",
	"toolbarUseFact":             "internal/app/titlebar_commands.go",
	"undoFact":                   "internal/app/undo_replay_effects.go",
	"updateFact":                 "internal/app/update_commands.go",
	"versionFilesFact":           "internal/app/version_files_state_commands.go",
	"workspaceFact":              "internal/app/workspace_commands.go",
}

// receiptFactRead reports a call that reads a fact or pairs a value with it.
func receiptFactRead(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "In" && sel.Sel.Name != "Of" {
		return false
	}
	return receiptFact(sel.X)
}

func receiptFact(expr ast.Expr) bool {
	expr = ast.Unparen(expr)
	if sel, ok := expr.(*ast.SelectorExpr); ok && nodePublicationText(sel.X) == "feature" {
		expr = sel.Sel
	}
	id, ok := expr.(*ast.Ident)
	return ok && receiptFacts[id.Name] != ""
}

func receiptFactSource(r *Report, rel string, file *ast.File) {
	if !application(rel) || path.Dir(rel) == "internal/cmdkernel" {
		return
	}
	issue := func(message string) { r.Violations = append(r.Violations, "receipt fact "+message+": "+rel) }
	defined := map[ast.Node]bool{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			v := spec.(*ast.ValueSpec)
			if len(v.Names) == 1 && len(v.Values) == 1 && receiptFacts[v.Names[0].Name] == rel && factDefinition(v.Values[0]) {
				defined[v.Names[0]], defined[v.Values[0].(*ast.CallExpr).Fun] = true, true
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if defined[n] {
			return false
		}
		switch v := n.(type) {
		case *ast.SelectorExpr:
			switch v.Sel.Name {
			case "NewFact", "NewFactWith":
				if nodePublicationText(v.X) == "cmdkernel" {
					issue("defined outside its place")
				}
			case "Facts":
				if nodePublicationText(v.X) != "cmdkernel" {
					issue("list changed directly")
				}
			}
		case *ast.ValueSpec:
			for _, id := range v.Names {
				if receiptFacts[id.Name] != "" && !defined[id] {
					issue("replaced or hidden")
				}
			}
		case *ast.Field:
			for _, id := range v.Names {
				if receiptFacts[id.Name] != "" {
					issue("replaced or hidden")
				}
			}
		case *ast.AssignStmt:
			for _, left := range v.Lhs {
				if receiptFact(left) {
					issue("replaced or hidden")
				}
			}
		case *ast.RangeStmt:
			for _, left := range []ast.Expr{v.Key, v.Value} {
				if left != nil && receiptFact(left) {
					issue("replaced or hidden")
				}
			}
		case *ast.UnaryExpr:
			if v.Op == token.AND && receiptFact(v.X) {
				issue("replaced or hidden")
			}
		}
		return true
	})
}

func factDefinition(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	name := nodePublicationText(call.Fun)
	return strings.HasPrefix(name, "cmdkernel.NewFact[") || name == "cmdkernel.NewFactWith"
}
