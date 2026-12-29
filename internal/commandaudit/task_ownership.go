package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func taskOwnershipSource(r *Report, rel string, file *ast.File) {
	if strings.HasPrefix(rel, "internal/cmdexec/") {
		if rel == "internal/cmdexec/task_result.go" {
			allowed := map[string][]string{
				"TaskPolicyRejection": {},
				"RunRead":             {"work", "ctx.Err", "gitread.ClassifyDiagnosticError", "finish", "cancel"},
				"AppliedTaskResult":   {"gitread.ClassifyDiagnosticError"},
				"ApplyTaskResult":     {"errors.Is", "j.ReportError", "err.Error", "apply"},
				"FailWork":            {"slot.SetOutcome", "execution.Fail"},
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				if _, ok := allowed[fn.Name.Name]; !ok {
					r.Violations = append(r.Violations, "task settlement adds unowned helper: "+rel)
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if c, ok := n.(*ast.CallExpr); ok && !slices.Contains(allowed[fn.Name.Name], nodePublicationText(c.Fun)) {
						r.Violations = append(r.Violations, "task settlement calls unbounded owner helper: "+rel+":"+nodePublicationText(c.Fun))
					}
					return true
				})
			}
		}
		checkTaskRegistration(r, rel, file)
		return
	}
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
		if fn, ok := decl.(*ast.FuncDecl); ok && (rel == "internal/app/history_read_result.go" && fn.Name.Name == "beginHistoryRead" || rel == "internal/app/detail_read_result.go" && fn.Name.Name == "beginDetailRead" || rel == pageReadFile && fn.Name.Name == "start") {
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
		if fn, ok := decl.(*ast.FuncDecl); ok && rel == "internal/app/comparison_pages.go" && fn.Name.Name == "maintainComparisonHistoryRead" {
			body := nodePublicationText(fn.Body)
			for _, required := range []string{"if a.closing || a.navigationFocus() != focus || !a.foregroundPage(owner, p) || p.repo != repo {", "if now, wanted := a.wantedComparisonHistory(p); wanted && now == query {"} {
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

		if fn, ok := decl.(*ast.FuncDecl); ok && (rel == "internal/app/repository_snapshot_read.go" && fn.Name.Name == "readRepositorySnapshot" || rel == "internal/app/external_pages.go" && fn.Name.Name == "maintainExternalReads") {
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
		if bodyReadCalls[call] && rel == pageReadFile && s.Sel.Name == "runTask" {
			valid = nodePublicationText(call) == "a.runTask(r.execution, parent, r.slot, location, operation, r.resources, cmdkernel.DiscardCanceledRead, work)"
		}

		if bodyReadCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == 8 && !call.Ellipsis.IsValid() && (rel == "internal/app/history_read_result.go" || rel == "internal/app/detail_read_result.go") {
			slot, operation := "p.primaryReadSlot()", `"load-history"`
			if rel == "internal/app/detail_read_result.go" {
				slot, operation = "plan.job", "operation"
			}
			valid = nodePublicationText(call.Args[0]) == "plan.execution" && nodePublicationText(call.Args[1]) == "parent" && nodePublicationText(call.Args[2]) == slot && nodePublicationText(call.Args[3]) == "plan.repo.Location()" && nodePublicationText(call.Args[4]) == operation && nodePublicationText(call.Args[5]) == "plan.resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
		}

		if independentReferenceCalls[call] && s.Sel.Name == "runTask" && call != nil && len(call.Args) == 8 && !call.Ellipsis.IsValid() {
			valid = nodePublicationText(call.Args[0]) == "nil" && nodePublicationText(call.Args[1]) == "nil" && nodePublicationText(call.Args[2]) == "p.referenceReadSlot()" && nodePublicationText(call.Args[4]) == `"load-ref-scope"` && nodePublicationText(call.Args[5]) == "resources" && nodePublicationText(call.Args[6]) == "cmdkernel.DiscardCanceledRead"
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
		if fn.Name.Name == "runTask" || fn.Name.Name == "completeTask" {
			checkTaskPolicyGuard(r, rel, fn)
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
			allowed = []string{"cmdexec.TaskPolicyRejection", "a.reportError", "append", "read", "post", "a.completeTask", "a.taskOwnerAllowed", "a.trackUICommandTask", "a.uiPost", "a.win.Update", "cancel", "context.Background", "context.WithCancel", "cmdexec.RunRead", "diagnostic.Default.Begin", "diagnostic.Identity", "diagnostic.WithAction", "execution.Fail", "execution.Kernel.EffectContract.AllowsTask", "filecontent.WithSource", "finish", "gitread.WithBinding", "j.Stop", "j.Start", "j.BindRead"}
			if !taskOwnerCheck(fn.Body, 1, "!a.taskOwnerAllowed(execution, parentTask)", "") {
				r.Violations = append(r.Violations, "task scheduler lacks owner admission before replacing job: "+rel)
			}
		case "trackUICommandTask":
			allowed = []string{"a.observeCommandTask", "a.taskOwnerAllowed", "a.trackCatalogReloadTask", "a.typedTaskGuard", "j.RegisterTask", "err.Error", "execution.Fail"}
			if !strings.Contains(nodePublicationText(fn.Body), "j.RegisterTask(execution, parent, guard, kind, run, traceID, generation)") {
				r.Violations = append(r.Violations, "task scheduler missing slot registration: "+rel)
			}
			if !taskOwnerCheck(fn.Body, 0, "!a.taskOwnerAllowed(execution, parent)", "false") {
				r.Violations = append(r.Violations, "task registration lacks owner admission: "+rel)
			}
		case "taskOwnerAllowed":
			allowed = []string{"cmdexec.ValidateTask", "a.reportError"}
			if len(fn.Body.List) != 3 || nodePublicationText(fn.Body.List[0]) != "ok, message := cmdexec.ValidateTask(execution, parent, builtinCommandExists, readsInBackground)" || nodePublicationText(fn.Body.List[2]) != "return ok" {
				r.Violations = append(r.Violations, "task owner validation loses root or parent contract: "+rel)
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
	if rel != "internal/app/task_completion.go" || fn.Body == nil {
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
	restore := statements["defer func() {\n\tif command != nil {\n\t\tcommand.Finish(cmdexec.AppliedTaskResult(j, id, err))\n\t}\n\ta.commands.active, a.commands.activeTask = prior, priorTask\n}()"]
	resources := statements[`a.taskExecutor, a.taskBinding, a.taskSourceID = nil, nil, ""`]
	read := statements["command := j.EndRead(err)"]
	observer := statements["resultCallback := j.TakeObserver()"]
	if read <= resources || capture <= read || observer <= restore || clear <= capture || owned <= clear || restore <= owned || resources == 0 || resources >= clear {
		r.Violations = append(r.Violations, "task completion lacks unconditional origin installation or restoration: "+rel)
	}
	allowed := []string{"a.openingRepository", "a.nextOpen", "a.startPreviewResources", "a.settleCatalogReloads", "a.typedTaskGuard", "cmdexec.AppliedTaskResult", "cmdexec.ApplyTaskResult", "command.Execution.Kernel.CheckContext", "command.Finish", "command.Kernel.Guard.Matches", "cmdexec.TaskPolicyRejection", "errors.New", "j.EndRead", "j.TakeObserver", "j.Stop", "resultCallback"}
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
			if slices.Contains([]string{"resultCallback", "cmdexec.ApplyTaskResult"}, name) && i+1 <= restore {
				r.Violations = append(r.Violations, "task completion invokes callback before origin installation: "+rel)
			}
			return true
		})
	}
}

// Follow task ownership through the two kernel adapters. Keep checking the
// actual root and parent conditions, including required continuation tasks.
func checkTaskRegistration(r *Report, rel string, file *ast.File) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == "ValidateTask" {
			const want = `{ message := execution.TaskRejection(parent) if message == "" && execution != nil && registered(execution.Result.CommandID) && !reads(execution) { message = "a feature's target does not say what its background work may still change" } if message == "" { return true, "" } if execution != nil && execution.Kernel != nil { execution.Fail("missing_task_contract", message) return false, "" } return false, message }`
			if rel != "internal/cmdexec/invocation.go" || strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") != want {
				r.Violations = append(r.Violations, "task owner validation loses root or parent contract: "+rel)
			}
		}
		if !ok || (fn.Name.Name != "TaskRejection" && fn.Name.Name != "RegisterTask") {
			continue
		}
		if rel != "internal/cmdexec/slot.go" {
			r.Violations = append(r.Violations, "task registration outside slot owner: "+rel)
			continue
		}
		var allowed []string
		if fn.Name.Name == "TaskRejection" {
			allowed = []string{"execution.Kernel.Running", "execution.Typed"}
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
		} else {
			allowed = []string{"execution.Kernel.BeginTask", "parent.Kernel.ContinueTask", "j.Binding.Info", "len", "append"}
			body := nodePublicationText(fn.Body)
			for _, must := range []string{"parent.Kernel.ContinueTask(kind, guard, true)", "execution.Kernel.BeginTask(kind, guard, true)", "j.Command = linked", "Generation: generation", "Execution: execution"} {
				if !strings.Contains(body, must) {
					r.Violations = append(r.Violations, "task registration missing required scheduling: "+must)
				}
			}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok && !slices.Contains(allowed, nodePublicationText(c.Fun)) {
				r.Violations = append(r.Violations, "task registration calls unbounded owner helper: "+nodePublicationText(c.Fun))
			}
			return true
		})
	}
}

// An invalid policy must not replace a live slot or apply a worker result.
// Check the original policy and the actual first branch on both paths.
func checkTaskPolicyGuard(r *Report, rel string, fn *ast.FuncDecl) {
	want := `if message := cmdexec.TaskPolicyRejection(policy); message != "" { apply, err = nil, errors.New(message) }`
	if fn.Name.Name == "runTask" {
		want = `if message := cmdexec.TaskPolicyRejection(policy); message != "" { if execution != nil && execution.Kernel != nil { execution.Fail("missing_task_contract", message) } else { a.reportError(message) } return }`
	}
	if fn.Body == nil || len(fn.Body.List) == 0 || strings.Join(strings.Fields(nodePublicationText(fn.Body.List[0])), " ") != want {
		r.Violations = append(r.Violations, "task cancellation policy unchecked at "+rel+":"+fn.Name.Name)
	}
}
