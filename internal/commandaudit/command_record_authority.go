package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

var commandRecordOwners = []string{"recordOf", "beginCommandRecord", "commandPublicationState", "finishCommandRecord", "observeCommandTask", "recordCommandRepository", "retainCommandPublication"}

// Each observer hook has a named owner. Matching reviews cannot give a UI
// helper, snapshot installer, method value or global another execution root.
func commandObserverOwner(rel, name, capability string) bool {
	key := rel + ":" + name
	switch capability {
	case "prepareCommandSteering":
		return key == "internal/app/command_steering.go:prepareCommandSteering" || key == "internal/app/ui_command_execution.go:executeUICommand"
	case "prepareCommandInvocation", "beginCommandRecord":
		return key == "internal/app/command_steering.go:prepareCommandInvocation" || key == "internal/app/command_record.go:beginCommandRecord" || key == "internal/app/ui_command_execution.go:executeUICommand" || key == "internal/app/command_sequence_execution.go:newSequenceFrame"
	case "finishCommandRecord", "recordCommandRepository", "recordOf", "commandRecord":
		return rel == "internal/app/command_record.go" && slices.Contains(commandRecordOwners, name) || capability == "recordCommandRepository" && key == "internal/app/command_steering.go:bindCommandRepository"
	case "ObservePublication":
		return key == "internal/app/command_record.go:retainCommandPublication"
	case "retainCommandPublication", "commandPublicationState":
		return key == "internal/app/command_record.go:"+capability || key == "internal/app/receipt_persistence.go:captureExecutionReceipts"
	case "observeCommandTask":
		return key == "internal/app/command_record.go:observeCommandTask" || key == "internal/app/ui_command_execution.go:trackUICommandTask" || key == "internal/app/history_selection_execution.go:applyHistorySelection" || key == "internal/app/restart_pages.go:Begin"
	case "OnTask":
		return key == "internal/app/command_record.go:beginCommandRecord" || rel == "internal/cmdkernel/execution.go" && slices.Contains([]string{"Close", "Terminate"}, name)
	case "bindCommandRepository":
		return key == "internal/app/command_steering.go:bindCommandRepository" || key == "internal/app/app.go:openConfigured" || key == "internal/app/app.go:switchWorktree" || key == "internal/app/catalog_source_execution.go:installCatalogSource" || key == "internal/app/workspace_commands.go:applyWorkspace" || key == "internal/app/catalog_activation_commands.go:installCatalogActivation" || key == "internal/app/catalog_activation_commands.go:finishCatalogActivation"
	}
	return true
}

func commandObserverSource(r *Report, rel string, file *ast.File) {
	projections := map[string]string{
		"beginCommandRecord":       "operations.CommandSource",
		"finishCommandRecord":      "operations.RecordStatus",
		"retainCommandPublication": "operations.Publication",
		"commandPublicationState":  "operations.ReceiptOwner",
	}
	if rel == "internal/feature/operations/recipient.go" {
		sharedSource(r, rel, file, map[string][]string{kernelPackage: {"Receipt", "Owner"}, featurePackage: {"LifecycleFact"}})
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if x.Recv != nil || x.Name.Name != "ReceiptOwner" {
					r.Violations = append(r.Violations, "unowned receipt destination: "+rel)
				}
			case *ast.CallExpr:
				if nodePublicationText(x.Fun) != "feature.LifecycleFact.In" {
					r.Violations = append(r.Violations, "receipt destination calls another capability: "+rel)
				}
			}
			return true
		})
	}
	if rel == "internal/cmdexec/receipts.go" {
		for _, d := range file.Decls {
			if group, ok := d.(*ast.GenDecl); ok && group.Tok == token.IMPORT {
				continue
			}
			f, ok := d.(*ast.FuncDecl)
			const order = "{ state := snapshot(e, r) record(e, r, state) undo(e, r) navigation(e, r) catalog(e, r) sequence() }"
			if !ok || f.Recv != nil || f.Name.Name != "Deliver" || f.Body == nil || strings.Join(strings.Fields(nodePublicationText(f.Body)), " ") != order {
				r.Violations = append(r.Violations, "receipt projections must run once in publication order: "+rel)
			}
		}
	}
	if rel == "internal/feature/operations/publication.go" {
		// The projection may copy a receipt, never acquire a store or execution.
		sharedSource(r, rel, file, map[string][]string{
			"encoding/json": {"Marshal"}, kernelPackage: {"Receipt"},
			"xggit/internal/operation": {"Effect", "Receipt", "ReceiptToken"},
		})
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if x.Recv != nil || !slices.Contains([]string{"CommandSource", "RecordStatus", "Publication"}, x.Name.Name) {
					r.Violations = append(r.Violations, "record projection adds a helper: "+rel)
				}
			case *ast.CallExpr:
				if !slices.Contains([]string{"append", "json.Marshal"}, nodePublicationText(x.Fun)) {
					r.Violations = append(r.Violations, "record projection calls an unreviewed helper: "+rel)
				}
			}
			return true
		})
	}
	if rel == "internal/app/command_record.go" {
		for _, imp := range file.Imports {
			if !slices.Contains([]string{"encoding/json", kernelPackage, executionPackage, featurePackage, operationsFeature, "xggit/internal/operation"}, literal(imp.Path)) || imp.Name != nil {
				r.Violations = append(r.Violations, "record observer imports unrelated capability: "+rel)
			}
		}
		// A projection can be called only by the observer listed below.
		// Do not let any other consumer retain a function value.
		direct := map[ast.Node]bool{}
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				name := nodePublicationText(call.Fun)
				for _, projection := range projections {
					if name == projection {
						direct[call.Fun] = true
					}
				}
			}
			if sel, ok := n.(*ast.SelectorExpr); ok && nodePublicationText(sel.X) == "feature" && receiptFacts[sel.Sel.Name] == "" {
				r.Violations = append(r.Violations, "record observer uses more than receipts: "+rel)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok && nodePublicationText(sel.X) == "operations" && sel.Sel.Name != "Snapshot" && !direct[sel] {
				r.Violations = append(r.Violations, "record observer uses more than snapshots: "+rel)
			}
			return true
		})
	}
	capabilities := []string{"prepareCommandSteering", "prepareCommandInvocation", "beginCommandRecord", "finishCommandRecord", "recordCommandRepository", "recordOf", "commandRecord", "retainCommandPublication", "commandPublicationState", "observeCommandTask", "OnTask", "bindCommandRepository", "ObservePublication"}
	observerCalls := []string{"operationStore", "repoName", "Location", "operationState", "Begin", "Command", "LinkCommand", "Capture", "TaskResult", "finishCommandRecord", "terminal", "Task", "Finish", "Repository", "append", "len", "Marshal", "ObservePublication", "Identity", "catalogSessionMatches"}
	for _, declaration := range file.Decls {
		fn, _ := declaration.(*ast.FuncDecl)
		name := ""
		if fn != nil {
			name = fn.Name.Name
			if application(rel) && name == "captureExecutionReceipts" {
				const mount = "{ a.preparePanelCoordination(e) a.prepareNavigationProjection(e) a.prepareUndoProjection(e) e.Kernel.OnReceipt = func(r cmdkernel.Receipt) { cmdexec.Deliver(e, r, a.commandPublicationState, a.retainCommandPublication, a.consumeUndoReceipt, a.consumeNavigationReceipt, a.observeCatalogActivationSteering, func() { if owner := sequenceOwnerOf(e); owner != nil { a.captureSequenceContext(owner, r, e.Result) } }) } }"
				if rel != "internal/app/receipt_persistence.go" || fn.Body == nil || strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") != mount {
					r.Violations = append(r.Violations, "unbound receipt observers: "+rel)
				}
			}
			if rel == "internal/app/command_record.go" && !slices.Contains(commandRecordOwners, name) {
				r.Violations = append(r.Violations, "record observer adds unowned helper: "+rel+":"+name)
			}
		}
		ast.Inspect(declaration, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "OnReceipt" && application(rel) &&
				!(rel == "internal/cmdkernel/execution.go" && nodePublicationText(sel.X) == "e" && (name == "Terminate" || name == "CommitGuard")) && (name != "captureExecutionReceipts" || rel != "internal/app/receipt_persistence.go") {
				r.Violations = append(r.Violations, "receipt observer outside execution setup: "+rel)
			}
			capability := ""
			if id, ok := n.(*ast.Ident); ok {
				capability = id.Name
			}
			if slices.Contains(capabilities, capability) && !commandObserverOwner(rel, name, capability) {
				allowedType := false
				if gen, ok := declaration.(*ast.GenDecl); ok && gen.Tok == token.TYPE {
					if rel == "internal/app/command_record.go" {
						for _, spec := range gen.Specs {
							if typ, ok := spec.(*ast.TypeSpec); ok && typ.Name.Name == "commandRecord" && typ.Name == n {
								allowedType = true
							}
						}
					}
					if rel == "internal/cmdkernel/execution.go" {
						for _, spec := range gen.Specs {
							t, _ := spec.(*ast.TypeSpec)
							if t == nil {
								continue
							}
							st, _ := t.Type.(*ast.StructType)
							if st == nil {
								continue
							}
							for _, field := range st.Fields.List {
								if len(field.Names) != 1 {
									continue
								}
								if t.Name.Name == "Execution" && field.Names[0].Name == "OnTask" {
									ast.Inspect(field, func(x ast.Node) bool { allowedType = allowedType || x == n; return true })
								}
							}
						}
					}
				}
				if !allowedType {
					r.Violations = append(r.Violations, "command observer authority escapes owner: "+rel+":"+name+":"+capability)
				}
			}
			if rel == "internal/app/command_record.go" {
				if value, ok := n.(*ast.ValueSpec); ok {
					for _, id := range value.Names {
						if id.Name == "store" {
							r.Violations = append(r.Violations, "record observer substitutes business store: "+rel+":"+name)
						}
					}
				}
				if assign, ok := n.(*ast.AssignStmt); ok {
					for _, lhs := range assign.Lhs {
						if id, ok := lhs.(*ast.Ident); ok && id.Name == "store" {
							valid := false
							if name == "beginCommandRecord" && assign.Tok == token.DEFINE && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 {
								if call, ok := assign.Rhs[0].(*ast.CallExpr); ok && len(call.Args) == 0 {
									if method, ok := call.Fun.(*ast.SelectorExpr); ok && method.Sel.Name == "operationStore" {
										if receiver, ok := method.X.(*ast.Ident); ok && receiver.Name == "a" {
											valid = true
										}
									}
								}
							}
							if !valid {
								r.Violations = append(r.Violations, "record observer substitutes business store: "+rel+":"+name)
							}
						}
					}
				}
				if call, ok := n.(*ast.CallExpr); ok {
					callee := ""
					if id, ok := call.Fun.(*ast.Ident); ok {
						callee = id.Name
					}
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
						callee = sel.Sel.Name
						if slices.Contains([]string{"Capture", "Begin", "Command", "LinkCommand"}, callee) {
							if receiver, ok := sel.X.(*ast.Ident); !ok || receiver.Name != "store" || name != "beginCommandRecord" {
								r.Violations = append(r.Violations, "record observer captures non-record store: "+rel+":"+name+":"+callee)
							}
						}
					}
					if array, ok := call.Fun.(*ast.ArrayType); ok && array.Len == nil {
						if id, ok := array.Elt.(*ast.Ident); ok && id.Name == "byte" {
							callee = "append"
						}
					}
					tabOrderRead := name == "commandPublicationState" && len(call.Args) == 0 && slices.Contains([]string{"a.sessions.All", "owner.pages.All", "candidate.ID", "workspaceOf(e).page.ID"}, nodePublicationText(call.Fun))
					projection := projections[name]
					sequencePhase := name == "retainCommandPublication" && nodePublicationText(call.Fun) == "run.driver.Stopped"
					if !sequencePhase && !(projection != "" && nodePublicationText(call.Fun) == projection) && !tabOrderRead && !executionLookupCall(call) && !receiptFactRead(call) && !slices.Contains(observerCalls, callee) && !slices.Contains([]string{"e.Attach", "cmdexec.Detach[commandRecord]", "cmdexec.ValueOf[commandRecord]"}, nodePublicationText(call.Fun)) {
						r.Violations = append(r.Violations, "record observer acquires business execution: "+rel+":"+name+":"+callee)
					}
				}
				if t, ok := n.(*ast.TypeSpec); ok && t.Name.Name == "commandRecord" {
					if st, ok := t.Type.(*ast.StructType); ok {
						for _, field := range st.Fields.List {
							value := rendered(token.NewFileSet(), field.Type)
							if len(field.Names) != 1 || ast.IsExported(field.Names[0].Name) || !slices.Contains([]string{"bool", "*operation.Store", "string", "[]byte", "map[uint64]int"}, value) {
								r.Violations = append(r.Violations, "record observer retains business capability: "+rel)
							}
						}
					} else {
						r.Violations = append(r.Violations, "record observer hides business capability: "+rel)
					}
				}
			}
			if t, ok := n.(*ast.TypeSpec); ok && t.Name.Name == "App" {
				if st, ok := t.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						for _, id := range field.Names {
							if id.Name == "action" {
								r.Violations = append(r.Violations, "retired App operation root: "+rel)
							}
						}
					}
				}
			}
			return true
		})
	}
}
