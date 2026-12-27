package commandaudit

import (
	"go/ast"
	"slices"
)

// Names are retired authority, including captured method values and aliases.
// Matching review digests cannot re-enable either old dispatcher.
func retiredDispatchSource(r *Report, rel string, file *ast.File) {
	if rel == "internal/historyread/inputs.go" {
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				allowed := false
				if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "append" {
					allowed = true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok {
						allowed = x.Name == "fmt" && sel.Sel.Name == "Errorf" || x.Name == "strings" && sel.Sel.Name == "TrimSpace" || x.Name == "slices" && slices.Contains([]string{"Clone", "Contains"}, sel.Sel.Name) || x.Name == "current" && sel.Sel.Name == "Clone"
					}
				}
				if !allowed {
					r.Violations = append(r.Violations, "history input preparation captures execution: "+rel)
				}
			}
			return true
		})
	}
	if !application(rel) {
		return
	}
	commandRootSource(r, rel, file)
	commandObserverSource(r, rel, file)
	executionValueSource(r, rel, file)
	receiptFactSource(r, rel, file)
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		ast.Inspect(decl, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			owner, path := "", ""
			switch id.Name {
			case "openMatchedFile":
				owner, path = "openMatchedFile", "internal/app/result_navigation.go"
			case "applyIdentitySearch":
				owner, path = "applyIdentitySearch", "internal/app/identity_search.go"
			default:
				return true
			}
			allowed := fn != nil && (rel == path && fn.Name == id || owner == "applyIdentitySearch" && rel == "internal/app/identity_search.go" && fn.Name.Name == "openIdentitySearch" || owner == "openMatchedFile" && rel == "internal/app/page_destination.go" && fn.Name.Name == "Match")
			if !allowed {
				r.Violations = append(r.Violations, "formal page helper escapes prepared intent: "+rel+":"+owner)
			}
			return true
		})
	}

	allowedInput := map[string]string{"prepareHistoryInputs": "prepareHistoryCommand", "applyHistoryInputs": "prepareHistoryCommand"}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		ast.Inspect(decl, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if owner, protected := allowedInput[sel.Sel.Name]; protected && (fn == nil || rel != "internal/app/history_read_commands.go" || fn.Name.Name != owner) {
					r.Violations = append(r.Violations, "history input authority escapes owner: "+rel+":"+sel.Sel.Name)
				}
			}
			if id, ok := n.(*ast.Ident); ok && id.Name == "prepareHistoryInputs" && (fn == nil || !(rel == "internal/app/history_input_commands.go" && fn.Name.Name == id.Name || rel == "internal/app/history_read_commands.go" && fn.Name.Name == "prepareHistoryCommand")) {
				r.Violations = append(r.Violations, "history input preparation escapes owner: "+rel)
			}
			return true
		})
	}
	retired := []string{"applyUICommand", "newUICommandExecution", "readingCommand", "resultCommand", "switchUserRepo", "switchUserPage", "switchUserWorktree", "openUserRepo", "submitSearch", "addHistoryFilter", "recordCommandPhase", "finishLegacy", "settledCancellation", "pushLegacyVisit", "withoutCommandOperation", "restorePage", "markdownOptions", "markdownOptionsWithExecutor", "markdownOptionsWithBinding", "mermaidViewWithCopier", "copyMermaidBlock", "markdownResourcePath", "imagePreviewExtension", "decodePreview"}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if literal(x) == "legacy-job" {
				r.Violations = append(r.Violations, "retired task request lane: "+rel)
			}
		case *ast.Ident:
			if slices.Contains(retired, x.Name) {
				r.Violations = append(r.Violations, "retired command dispatch authority: "+rel+":"+x.Name)
			}
		}
		return true
	})
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "executeNavigator" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SwitchStmt, *ast.TypeSwitchStmt:
				r.Violations = append(r.Violations, "navigator retained execution switch: "+rel)
			case *ast.SelectorExpr:
				if slices.Contains([]string{"userOperation", "openConfigured", "switchWorktree", "filePage", "tagPage", "navigate", "stepVisit", "selectedSearchTab", "selectedHistoryTab"}, x.Sel.Name) {
					r.Violations = append(r.Violations, "navigator bypasses semantic command: "+rel+":"+x.Sel.Name)
				}
			}
			return true
		})
	}
}

// No recording bridge remains. Names are retired even behind aliases, closures,
// type fields or a matching review digest.
func commandRootSource(r *Report, rel string, file *ast.File) {
	retired := []string{"userOperation", "unrecordedOperation", "operationScope", "operationTask", "actionScopes", "lastAction", "cancelOperations", "bindOperationRepository", "operationReferences", "coordinateSetting", "coordinateSettingsVisible", "openNavigator", "openCommitMessage", "navigate"}
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && slices.Contains(retired, id.Name) {
			r.Violations = append(r.Violations, "helper captures user operation root: "+rel+":"+id.Name)
		}
		return true
	})
	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok {
			continue
		}
		retired := slices.Contains([]string{"star", "closeUserPage", "closeRepo", "tagPage", "openTagPage", "submodulePage"}, fn.Name.Name)
		if fn.Name.Name == "refresh" && fn.Recv != nil {
			for _, receiver := range fn.Recv.List {
				if pointer, ok := receiver.Type.(*ast.StarExpr); ok {
					if name, ok := pointer.X.(*ast.Ident); ok && name.Name == "App" {
						retired = true
					}
				}
			}
		}
		if retired {
			r.Violations = append(r.Violations, "retired business helper root: "+rel+":"+fn.Name.Name)
		}
	}
}
