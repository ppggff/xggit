package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func taskOwnershipSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	calls := map[*ast.SelectorExpr]*ast.CallExpr{}
	fileTaskCalls := map[*ast.CallExpr]bool{}
	independentDirectoryCalls := map[*ast.CallExpr]bool{}
	independentComparisonCalls := map[*ast.CallExpr]bool{}
	independentReferenceCalls := map[*ast.CallExpr]bool{}
	independentSnapshotCalls := map[*ast.CallExpr]bool{}
	bodyReadCalls := map[*ast.CallExpr]bool{}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && (rel == "internal/app/history_read_result.go" && fn.Name.Name == "beginHistoryRead" || rel == "internal/app/detail_read_result.go" && fn.Name.Name == "beginDetailRead" || rel == "internal/app/filebody_result.go" && fn.Name.Name == "beginFileBodyRead" || rel == "internal/app/blame_result.go" && fn.Name.Name == "beginBlameRead" || rel == "internal/app/search_read_result.go" && fn.Name.Name == "beginSearchRead" || rel == "internal/app/search_context_result.go" && fn.Name.Name == "beginSearchContextRead" || rel == "internal/app/tag_read_result.go" && fn.Name.Name == "beginTagRead") {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					bodyReadCalls[call] = true
				}
				return true
			})
		}
		if fn, ok := decl.(*ast.FuncDecl); ok && rel == "internal/app/directory_derived_read.go" && fn.Name.Name == "maintainDirectoryReads" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					independentDirectoryCalls[call] = true
				}
				return true
			})
		}
		if fn, ok := decl.(*ast.FuncDecl); ok && rel == "internal/app/comparison_history.go" && fn.Name.Name == "maintainComparisonHistoryRead" {
			body := nodePublicationText(fn.Body)
			for _, required := range []string{"a.navigationFocus() == focus", "a.foregroundPage(owner, p)", "p.repo == repo", "comparisonHistoryVisible(p)", "a.comparisonHistoryQuery(p) == query"} {
				if !strings.Contains(body, required) {
					r.Violations = append(r.Violations, "comparison history publisher loses page or query guard: "+required)
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					independentComparisonCalls[call] = true
				}
				return true
			})
		}

		if fn, ok := decl.(*ast.FuncDecl); ok && rel == "internal/app/sidebar_reference_read.go" && fn.Name.Name == "maintainSidebarReferenceReads" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					independentReferenceCalls[call] = true
				}
				return true
			})
		}

		if fn, ok := decl.(*ast.FuncDecl); ok && (rel == "internal/app/repository_snapshot_read.go" && fn.Name.Name == "readRepositorySnapshot" || rel == "internal/app/external_observation.go" && fn.Name.Name == "maintainExternalReads") {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					independentSnapshotCalls[call] = true
				}
				return true
			})
		}
		if fn, ok := decl.(*ast.FuncDecl); ok && rel == "internal/app/app.go" && fn.Name.Name == "fileTask" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					fileTaskCalls[call] = true
				}
				return true
			})
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok {
				calls[s] = c
			}
		}
		return true
	})
	ast.Inspect(file, func(n ast.Node) bool {
		s, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		arity := map[string]int{"runTask": 8, "trackUICommandTask": 7, "gitTaskResources": 4}[s.Sel.Name]
		if arity == 0 {
			return true
		}
		call := calls[s]
		valid := call != nil && len(call.Args) == arity && !call.Ellipsis.IsValid()
		if valid {
			id, ok := call.Args[0].(*ast.Ident)
			valid = ok && id.Name != "nil"
			if fileTaskCalls[call] && nodePublicationText(call.Args[0]) == "a.commands.active" && s.Sel.Name == "runTask" {
				valid = true
			}
		}
		if independentSnapshotCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == arity && !call.Ellipsis.IsValid() && nodePublicationText(call.Args[0]) == "nil" && nodePublicationText(call.Args[1]) == "nil" {
			valid = true
		}
		if bodyReadCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == 8 && !call.Ellipsis.IsValid() {
			valid = nodePublicationText(call.Args[0]) == "plan.execution" && nodePublicationText(call.Args[1]) == "parent" && nodePublicationText(call.Args[2]) == "&plan.page.fileJob" && nodePublicationText(call.Args[3]) == "plan.repo.Location()" && nodePublicationText(call.Args[4]) == "operation" && nodePublicationText(call.Args[5]) == "plan.resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
			if rel == "internal/app/blame_result.go" {
				valid = nodePublicationText(call.Args[0]) == "e" && nodePublicationText(call.Args[1]) == "parent" && nodePublicationText(call.Args[2]) == "&p.historyJob" && nodePublicationText(call.Args[3]) == "next.Location" && nodePublicationText(call.Args[4]) == "operation" && nodePublicationText(call.Args[5]) == "resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
			}

		}
		if bodyReadCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == 8 && !call.Ellipsis.IsValid() && (rel == "internal/app/search_read_result.go" || rel == "internal/app/search_context_result.go") {
			slot, operation := "&p.historyJob", `"search-code"`
			if rel == "internal/app/search_context_result.go" {
				slot, operation = "&plan.page.searchReading.job", `"load-search-result"`
			}
			valid = nodePublicationText(call.Args[0]) == "plan.execution" && nodePublicationText(call.Args[1]) == "parent" && nodePublicationText(call.Args[2]) == slot && nodePublicationText(call.Args[3]) == "plan.repo.Location()" && nodePublicationText(call.Args[4]) == operation && nodePublicationText(call.Args[5]) == "plan.resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
		}

		if bodyReadCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == 8 && rel == "internal/app/tag_read_result.go" {
			valid = nodePublicationText(call.Args[0]) == "plan.execution" && nodePublicationText(call.Args[1]) == "parent" && nodePublicationText(call.Args[2]) == "&plan.page.historyJob" && nodePublicationText(call.Args[3]) == "plan.repo.Location()" && nodePublicationText(call.Args[4]) == `"load-tags"` && nodePublicationText(call.Args[5]) == "plan.resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
		}

		if bodyReadCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == 8 && !call.Ellipsis.IsValid() && (rel == "internal/app/history_read_result.go" || rel == "internal/app/detail_read_result.go") {
			slot, operation := "&p.historyJob", `"load-history"`
			if rel == "internal/app/detail_read_result.go" {
				slot, operation = "plan.job", "operation"
			}
			valid = nodePublicationText(call.Args[0]) == "plan.execution" && nodePublicationText(call.Args[1]) == "parent" && nodePublicationText(call.Args[2]) == slot && nodePublicationText(call.Args[3]) == "plan.repo.Location()" && nodePublicationText(call.Args[4]) == operation && nodePublicationText(call.Args[5]) == "plan.resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
		}

		if independentReferenceCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == 8 && !call.Ellipsis.IsValid() {
			valid = nodePublicationText(call.Args[0]) == "nil" && nodePublicationText(call.Args[1]) == "nil" && nodePublicationText(call.Args[2]) == "&p.referenceJob" && nodePublicationText(call.Args[4]) == `"load-ref-scope"` && nodePublicationText(call.Args[5]) == "resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
		}

		if independentDirectoryCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == 8 && !call.Ellipsis.IsValid() {
			valid = nodePublicationText(call.Args[0]) == "nil" && nodePublicationText(call.Args[1]) == "nil" && nodePublicationText(call.Args[2]) == "&p.treeJob" && nodePublicationText(call.Args[4]) == `"rebuild-directory"` && nodePublicationText(call.Args[5]) == "resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
		}
		if independentComparisonCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == 8 && !call.Ellipsis.IsValid() {
			valid = nodePublicationText(call.Args[0]) == "nil" && nodePublicationText(call.Args[1]) == "nil" && nodePublicationText(call.Args[2]) == "&active.job" && nodePublicationText(call.Args[3]) == "repo.Location()" && nodePublicationText(call.Args[4]) == `"comparison-history"` && nodePublicationText(call.Args[5]) == "resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
		}

		if !valid {
			r.Violations = append(r.Violations, "task scheduler omits explicit owner or captures authority: "+rel+":"+s.Sel.Name)
		}
		return true
	})
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !slices.Contains([]string{"runTask", "trackUICommandTask", "taskOwnerAllowed", "gitTaskResources", "completeTask"}, fn.Name.Name) {
			continue
		}
		if fn.Name.Name == "completeTask" {
			taskCompletionOrigin(r, rel, fn)
			continue
		}
		owner := "internal/app/app.go"
		if fn.Name.Name == "trackUICommandTask" || fn.Name.Name == "taskOwnerAllowed" {
			owner = "internal/app/ui_command_execution.go"
		}
		if rel != owner || fn.Type.Params == nil || len(fn.Type.Params.List) < 2 || nodePublicationText(fn.Type.Params.List[0].Type) != "*cmdexec.Execution" {
			r.Violations = append(r.Violations, "task scheduler loses typed execution: "+rel)
		}
		if fn.Name.Name == "gitTaskResources" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"active", "activeTask"}, id.Name) {
					r.Violations = append(r.Violations, "task resources borrow ambient execution: "+rel)
				}
				return true
			})
			continue
		}
		if fn.Type.Params == nil || len(fn.Type.Params.List) < 2 || nodePublicationText(fn.Type.Params.List[1].Type) != "*cmdexec.Task" {
			r.Violations = append(r.Violations, "task scheduler loses typed parent: "+rel)
		}
		allowed := []string{"execution.Fail", "execution.Kernel.Running", "execution.Typed"}
		switch fn.Name.Name {
		case "runTask":
			allowed = []string{"append", "read", "post", "a.completeTask", "a.taskOwnerAllowed", "a.trackUICommandTask", "a.uiPost", "a.win.Update", "cancel", "context.Background", "context.WithCancel", "context.WithValue", "ctx.Err", "diagnostic.Default.Begin", "diagnostic.Identity", "diagnostic.WithAction", "execution.Fail", "execution.Kernel.EffectContract.AllowsTask", "finish", "gitread.ClassifyDiagnosticError", "gitread.WithBinding", "j.Stop", "time.Now", "work"}
			if !taskOwnerCheck(fn.Body, 1, "!a.taskOwnerAllowed(execution, parentTask)", "") {
				r.Violations = append(r.Violations, "task scheduler lacks owner admission before replacing job: "+rel)
			}
		case "trackUICommandTask":
			allowed = []string{"a.observeCommandTask", "a.taskOwnerAllowed", "a.trackCatalogReloadTask", "a.typedTaskGuard", "append", "err.Error", "execution.Fail", "execution.Kernel.BeginTask", "j.Binding.Info", "kindOrBackground", "len", "parent.Kernel.ContinueTask"}
			if !taskOwnerCheck(fn.Body, 0, "!a.taskOwnerAllowed(execution, parent)", "false") {
				r.Violations = append(r.Violations, "task registration lacks owner admission: "+rel)
			}
		case "taskOwnerAllowed":
			allowed = append(allowed, "featureOwned")
			terms := map[string]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if v, ok := n.(*ast.IfStmt); ok {
					terms[nodePublicationText(v.Cond)] = true
				}
				return true
			})
			for _, term := range []string{"execution != nil && (execution.Kernel == nil || execution.Observation || !execution.Typed())", "execution != nil && (!execution.Kernel.Running() || execution.Kernel.Applying || execution.Kernel.Sealed && parent == nil)", "parent != nil && (execution == nil || parent.Execution != execution || parent.Kernel == nil || parent.Kernel.Owner != execution.Kernel || parent.Done || parent.Kernel.Done)"} {
				if !terms[term] {
					r.Violations = append(r.Violations, "task owner validation loses root or parent contract: "+rel)
				}
			}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"active", "activeTask", "taskExecutor", "taskBinding", "taskSourceID"}, id.Name) {
				r.Violations = append(r.Violations, "task scheduler borrows ambient authority: "+rel)
			}
			if c, ok := n.(*ast.CallExpr); ok {
				if _, inline := c.Fun.(*ast.FuncLit); !inline && !slices.Contains(allowed, nodePublicationText(c.Fun)) {
					r.Violations = append(r.Violations, "task scheduler calls unbounded owner helper: "+rel+":"+nodePublicationText(c.Fun))
				}
			}
			return true
		})
	}
}

func taskOwnerCheck(body *ast.BlockStmt, index int, condition, result string) bool {
	if body == nil || len(body.List) <= index {
		return false
	}
	check, ok := body.List[index].(*ast.IfStmt)
	if !ok || check.Init != nil || check.Else != nil || nodePublicationText(check.Cond) != condition || len(check.Body.List) != 1 {
		return false
	}
	ret, ok := check.Body.List[0].(*ast.ReturnStmt)
	if !ok {
		return false
	}
	if result == "" {
		return len(ret.Results) == 0
	}
	return len(ret.Results) == 1 && nodePublicationText(ret.Results[0]) == result
}

func taskCompletionOrigin(r *Report, rel string, fn *ast.FuncDecl) {
	if rel != "internal/app/app.go" || fn.Body == nil {
		r.Violations = append(r.Violations, "task completion origin escapes owner: "+rel)
		return
	}
	statements := map[string]int{}
	for i, stmt := range fn.Body.List {
		statements[nodePublicationText(stmt)] = i + 1
	}
	capture := statements["prior, priorTask := a.commands.active, a.commands.activeTask"]
	clear := statements["a.commands.active, a.commands.activeTask = nil, nil"]
	owned := statements["if command != nil {\n\ta.commands.active, a.commands.activeTask = command.Execution, command\n}"]
	restore := statements["defer func() {\n\tif command != nil {\n\t\tcommand.Finish(appliedTaskResult(j, id, err))\n\t}\n\ta.commands.active, a.commands.activeTask = prior, priorTask\n}()"]
	resources := statements[`a.taskExecutor, a.taskBinding, a.taskSourceID = nil, nil, ""`]
	if capture == 0 || clear <= capture || owned <= clear || restore <= owned || resources == 0 || resources >= clear {
		r.Violations = append(r.Violations, "task completion lacks unconditional origin installation or restoration: "+rel)
	}
	allowed := []string{"a.nextOpen", "a.startPreviewResources", "a.settleCatalogReloads", "a.typedTaskGuard", "appliedTaskResult", "applyTaskResult", "command.Execution.Kernel.CheckContext", "command.Finish", "command.Kernel.Guard.Matches", "fmt.Errorf", "gitread.ClassifyDiagnosticError", "j.Stop", "resultCallback"}
	for i, stmt := range fn.Body.List {
		ast.Inspect(stmt, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if executionLookupCall(call) {
				return true
			}
			name := nodePublicationText(call.Fun)
			// A locate is an independent read. Its defer must be registered
			// before the task installs its repository and command context so
			// that both have been restored by the time the scheduler runs.
			if name == "a.reconcileHistoryScan" && i+1 < resources && nodePublicationText(stmt) == "defer a.reconcileHistoryScan()" {
				return true
			}
			if _, inline := call.Fun.(*ast.FuncLit); !inline && !slices.Contains(allowed, name) {
				r.Violations = append(r.Violations, "task completion calls unbounded origin helper: "+rel+":"+name)
			}
			if slices.Contains([]string{"resultCallback", "applyTaskResult"}, name) && i+1 <= restore {
				r.Violations = append(r.Violations, "task completion invokes callback before origin installation: "+rel)
			}
			return true
		})
	}
}
