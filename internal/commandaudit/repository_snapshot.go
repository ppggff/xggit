package commandaudit

import (
	"go/ast"
	"slices"
)

func repositorySnapshotSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	const owner = "internal/app/repository_snapshot_read.go"
	callers := map[string][]string{
		"readRepositorySnapshot":        {"internal/app/session.go:nextOpen"},
		"repositorySnapshotReadCurrent": {owner + ":publishRepositorySnapshotRead"},
		"publishRepositorySnapshotRead": {owner + ":readRepositorySnapshot"},
		"openConfigured":                {"internal/app/app.go:choose", "internal/app/browse_pages.go:applyRepositoryOpen", "internal/app/pages.go:refreshPage"},
		"choose":                        {"internal/app/browse_pages.go:applyRepositoryOpen"},
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		key := rel + ":"
		if ok {
			key += fn.Name.Name
		}
		calls := map[ast.Expr]*ast.CallExpr{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				calls[call.Fun] = call
			}
			return true
		})
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.SelectorExpr:
				if allowed, protected := callers[v.Sel.Name]; protected && (!slices.Contains(allowed, key) || calls[v] == nil) {
					r.Violations = append(r.Violations, "repository read capability escapes owner: "+key+":"+v.Sel.Name)
				}
			case *ast.Ident:
				if v.Name == "repositorySnapshotRead" && rel != owner && key != "internal/app/history_read_result.go:readRepositoryHistory" {
					r.Violations = append(r.Violations, "repository read plan leaks outside owner: "+key)
				}
			}
			return true
		})
		if !ok {
			continue
		}
		if fn.Name.Name == "open" && fn.Recv != nil && nodePublicationText(fn.Recv.List[0].Type) == "*App" {
			r.Violations = append(r.Violations, "retired repository open bridge: "+key)
		}
		if rel == owner && fn.Name.Name == "readRepositorySnapshot" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"active", "activeTask", "taskExecutor", "taskBinding", "taskSourceID"}, id.Name) {
					r.Violations = append(r.Violations, "snapshot repository preparation borrows ambient origin: "+key)
				}
				return true
			})
		}
		if rel == "internal/app/session.go" && fn.Name.Name == "nextOpen" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"activeTask", "taskExecutor", "taskBinding", "taskSourceID"}, id.Name) {
					r.Violations = append(r.Violations, "startup queue manipulates ambient execution: "+key)
				}
				if sel, ok := n.(*ast.SelectorExpr); ok && nodePublicationText(sel) == "a.commands.active" {
					r.Violations = append(r.Violations, "startup queue manipulates ambient execution: "+key)
				}
				return true
			})
		}
		if fn.Name.Name == "completeTask" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if branch, ok := n.(*ast.IfStmt); ok && slices.Contains([]string{"j == &a.openJob", "a.openingRepository(j)"}, nodePublicationText(branch.Cond)) && nodePublicationText(branch.Body) != "{\n\tdefer a.nextOpen()\n}" {
					r.Violations = append(r.Violations, "repository completion retains context-clearing bridge: "+key)
				}
				return true
			})
		}
		if rel == "internal/feature/pages/lifecycle.go" && fn.Name.Name == "MayPublish" && nodePublicationText(fn.Body) != "{\n\treturn lifecycle || undo || matching\n}" {
			r.Violations = append(r.Violations, "read command lacks mandatory original contract: "+key)
		}
		if fn.Name.Name == "publishReadModel" || fn.Name.Name == "publishReadLifecycle" {
			if fn.Type.Params == nil || len(fn.Type.Params.List) == 0 || nodePublicationText(fn.Type.Params.List[0].Type) != "*cmdexec.Execution" {
				r.Violations = append(r.Violations, "read publication loses original execution: "+key)
			}
		}
		if fn.Name.Name == "readsPages" && (rel != "internal/app/read_lifecycle.go" || nodePublicationText(fn.Body) != "{\n\treturn pages.MayPublish(lifecycleOf(e) != nil, undoOf(e) != nil, selectsMatches(e))\n}") {
			r.Violations = append(r.Violations, "read command lacks mandatory original contract: "+key)
		}
		if fn.Name.Name == "publishReadModel" || fn.Name.Name == "openConfigured" || fn.Name.Name == "choose" {
			condition := "e == nil || e.Kernel == nil || lifecycleOf(e) == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask)"
			if fn.Name.Name == "publishReadModel" {
				condition = "e == nil || e.Kernel == nil || !readsPages(e) || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask)"
			}
			valid := fn.Body != nil && len(fn.Body.List) > 0
			var guard *ast.IfStmt
			if valid {
				guard, valid = fn.Body.List[0].(*ast.IfStmt)
			}
			if !valid || guard.Else != nil || nodePublicationText(guard.Cond) != condition {
				r.Violations = append(r.Violations, "read command lacks mandatory original contract: "+key)
				continue
			}
			ast.Inspect(guard.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok && !slices.Contains([]string{"e.Fail", "a.reportError"}, nodePublicationText(call.Fun)) {
					r.Violations = append(r.Violations, "read contract rejection performs business work: "+key)
				}
				return true
			})
			if len(guard.Body.List) == 0 {
				r.Violations = append(r.Violations, "read contract rejection can fall through: "+key)
				continue
			}
			last, ok := guard.Body.List[len(guard.Body.List)-1].(*ast.ReturnStmt)
			if !ok || fn.Name.Name == "publishReadModel" && (len(last.Results) != 1 || nodePublicationText(last.Results[0]) != "false") || fn.Name.Name != "publishReadModel" && len(last.Results) != 0 {
				r.Violations = append(r.Violations, "read contract rejection can fall through: "+key)
			}
		}
		if fn.Name.Name == "publishRepositorySnapshotRead" {
			if rel != owner || fn.Type.Params == nil || len(fn.Type.Params.List) != 3 || nodePublicationText(fn.Type.Params.List[0].Type) != "*repositorySnapshotRead" || nodePublicationText(fn.Type.Params.List[1].Type) != "historyread.Repository" || nodePublicationText(fn.Type.Params.List[2].Type) != "error" {
				r.Violations = append(r.Violations, "repository result publication loses concrete payload: "+key)
			}
			if fn.Body == nil || len(fn.Body.List) == 0 {
				r.Violations = append(r.Violations, "repository result publication lacks original read: "+key)
				continue
			}
			guard, ok := fn.Body.List[0].(*ast.IfStmt)
			if !ok || nodePublicationText(guard.Cond) != "!a.repositorySnapshotReadCurrent(v)" {
				r.Violations = append(r.Violations, "repository result publication lacks original read: "+key)
			}
		}
		if fn.Name.Name == "repositorySnapshotReadCurrent" {
			valid := rel == owner && fn.Body != nil && len(fn.Body.List) > 0
			var guard *ast.IfStmt
			if valid {
				guard, valid = fn.Body.List[0].(*ast.IfStmt)
			}
			if !valid || nodePublicationText(guard.Cond) != "v == nil || v.generation == 0 || a.closing || v.generation != a.openJob.Seq || a.catalog.Store() != v.store || a.commands.active != nil || a.commands.activeTask != nil || a.taskBinding != v.resources.binding" {
				r.Violations = append(r.Violations, "repository result loses instance, generation or binding fence: "+key)
			}
		}
	}
}
