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
		return key == "internal/feature/operations/observation.go:RetainPublication"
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
	recordObservationSource(r, rel, file)
	// Exact calls only. The native binding supplies live identities and
	// installs callbacks. Store effects belong to the operation observer.
	permitted := map[string][]string{
		"recordOf":                 {"cmdexec.ValueOf[operations.Observation]"},
		"beginCommandRecord":       {"a.operationStore", "repoName", "owner.repo.Location", "a.operationState", "operations.BeginObservation", "e.Attach", "record.Describe", "r.Settle", "a.finishCommandRecord", "terminal"},
		"finishCommandRecord":      {"record.Finish", "cmdexec.Detach[operations.Observation]"},
		"observeCommandTask":       {"record.Track"},
		"recordCommandRepository":  {"record.Repository", "repoName", "s.repo.Location"},
		"retainCommandPublication": {"run.driver.Stopped", "len", "append", "operations.RetainPublication"},
		"commandPublicationState":  {"operations.ReceiptOwner", "operations.PublicationOwner", "a.sessions.All", "s.repo.Identity", "operations.MissingSnapshot", "operations.PublicationPage", "owner.pages.All", "p.ID", "a.operationState"},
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
			if !slices.Contains([]string{kernelPackage, executionPackage, operationsFeature}, literal(imp.Path)) || imp.Name != nil {
				r.Violations = append(r.Violations, "record observer imports unrelated capability: "+rel)
			}
		}
	}
	capabilities := []string{"prepareCommandSteering", "prepareCommandInvocation", "beginCommandRecord", "finishCommandRecord", "recordCommandRepository", "recordOf", "commandRecord", "retainCommandPublication", "commandPublicationState", "observeCommandTask", "OnTask", "bindCommandRepository", "ObservePublication"}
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
		allowedRefs := map[ast.Node]bool{}
		ast.Inspect(declaration, func(n ast.Node) bool {
			if rel == "internal/app/command_record.go" {
				if call, ok := n.(*ast.CallExpr); ok && slices.Contains(permitted[name], nodePublicationText(call.Fun)) {
					allowedRefs[call.Fun] = true
					if nodePublicationText(call.Fun) == "operations.PublicationOwner" && len(call.Args) == 5 && nodePublicationText(call.Args[4]) == "a.catalogSessionMatches" {
						allowedRefs[call.Args[4]] = true
					}
				}
				if sel, ok := n.(*ast.SelectorExpr); ok && !allowedRefs[sel] {
					scope := nodePublicationText(sel.X)
					if scope == "operations" && sel.Sel.Name != "Observation" && !(name == "beginCommandRecord" && sel.Sel.Name == "Invocation") || sel.Sel.Name == "catalogSessionMatches" {
						r.Violations = append(r.Violations, "record observer retains unbound feature authority: "+rel+":"+name)
					}
				}
			}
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
				if call, ok := n.(*ast.CallExpr); ok && !executionLookupCall(call) && !slices.Contains(permitted[name], nodePublicationText(call.Fun)) {
					r.Violations = append(r.Violations, "record observer acquires business execution: "+rel+":"+name+":"+nodePublicationText(call.Fun))
				}
				if _, ok := n.(*ast.TypeSpec); ok {
					r.Violations = append(r.Violations, "record observer retains business capability: "+rel)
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

// Observation and routing have separate authority. Only the former can
// retain the record store. Neither may start tasks or retain live owners.
func recordObservationSource(r *Report, rel string, file *ast.File) {
	const observer = "internal/feature/operations/observation.go"
	const destination = "internal/feature/operations/destination.go"
	var allowed map[string][]string
	switch rel {
	case observer:
		sharedSource(r, rel, file, map[string][]string{
			"encoding/json": {"RawMessage"}, kernelPackage: {"Receipt", "TaskState"}, "xggit/internal/operation": {"Store"},
		})
		allowed = map[string][]string{
			"BeginObservation":  {"store.Begin"},
			"Describe":          {"r.store.Command", "CommandSource", "r.store.LinkCommand", "r.store.Capture"},
			"Track":             {"r.store.Task"},
			"Settle":            {"r.store.TaskResult"},
			"Repository":        {"r.store.Repository"},
			"Finish":            {"RecordStatus", "r.store.Finish"},
			"RetainPublication": {"append", "[]byte", "recipient.store.ObservePublication", "Publication"},
		}
	case destination:
		sharedSource(r, rel, file, map[string][]string{
			"encoding/json": {"Marshal"}, kernelPackage: {"Owner"}, "iter": {"Seq2"},
		})
		allowed = map[string][]string{
			"PublicationOwner": {"keys", "matches", "source"},
			"PublicationPage":  {"key"},
			"MissingSnapshot":  {"json.Marshal"},
		}
	default:
		return
	}
	issue := func(what string) { r.Violations = append(r.Violations, "record observer "+what+": "+rel) }
	for _, decl := range file.Decls {
		name := ""
		if fn, ok := decl.(*ast.FuncDecl); ok {
			name = fn.Name.Name
			if _, ok := allowed[name]; !ok {
				issue("adds unowned helper " + name)
			}
		}
		direct := map[ast.Node]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.CallExpr:
				if !slices.Contains(allowed[name], nodePublicationText(v.Fun)) {
					issue("acquires business execution " + name + " " + nodePublicationText(v.Fun))
				}
				direct[v.Fun] = true
			case *ast.SelectorExpr:
				if !direct[v] && slices.Contains([]string{"Begin", "Command", "LinkCommand", "Capture", "Task", "TaskResult", "Repository", "Finish", "ObservePublication"}, v.Sel.Name) && nodePublicationText(v) != "v.Command" {
					issue("retains store method")
				}
			case *ast.TypeSpec:
				st, ok := v.Type.(*ast.StructType)
				if rel != observer || !ok || v.Name.Name != "Observation" && v.Name.Name != "Invocation" {
					issue("adds unowned type")
					return false
				}
				for _, field := range st.Fields.List {
					fieldType := nodePublicationText(field.Type)
					if len(field.Names) == 0 {
						issue("embeds an authority")
					}
					for _, id := range field.Names {
						if v.Name.Name == "Observation" {
							expected := map[string]string{"hasReceipts": "bool", "store": "*operation.Store", "id": "string", "after": "[]byte", "tasks": "map[uint64]int"}
							if expected[id.Name] != fieldType {
								issue("retains business capability")
							}
						} else if !slices.Contains([]string{"string", "bool", "uint64", "json.RawMessage"}, fieldType) {
							issue("retains invocation capability")
						}
					}
				}
			}
			return true
		})
	}
}
