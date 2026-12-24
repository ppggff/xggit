package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

// Function values are execution capabilities. The registered typed binding is
// their sole owner; UI, restoration and new Core helpers cannot retain a route.
func commandRouteSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	routes := rel == "internal/app/command_routes.go"
	typedBridge := rel == "internal/app/command_domain_route.go"
	registry := rel == "internal/app/command_registry.go"
	execution := rel == "internal/app/ui_command_execution.go"
	contracts := rel == "internal/app/command_contracts.go"
	availability := rel == "internal/app/command_availability.go"
	issue := func(message string) { r.Violations = append(r.Violations, "registered route "+message+": "+rel) }
	for _, imp := range file.Imports {
		if imp.Name != nil && (literal(imp.Path) == kernelPackage || literal(imp.Path) == executionPackage) {
			issue("package is reviewed by its own name")
		}
		// Features know the kernel and the execution. Neither knows a feature, only
		// the binding a Git command runs with.
		if path := literal(imp.Path); path != "xggit/internal/gitread" && (strings.HasPrefix(path, "xggit/") || strings.Contains(path, ".")) {
			if kernelSource(rel) {
				issue("command kernel depends on another package")
			} else if executionSource(rel) && path != kernelPackage {
				issue("command execution depends on another package")
			}
		}
	}
	if kernelSource(rel) || featureSupport(rel) {
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok {
				for _, spec := range gen.Specs {
					if typ, ok := spec.(*ast.TypeSpec); ok && (typ.Name.Name == "ResultContract" || typ.Name.Name == "StateContract") {
						contractShape(typ, issue)
						// A named type could carry the same shape from another file.
						ast.Inspect(typ.Type, func(n ast.Node) bool {
							if field, ok := n.(*ast.Field); ok {
								switch strings.TrimPrefix(nodePublicationText(field.Type), "[]") {
								case "string", "bool", "int":
								default:
									issue("state/result contract leaks mutable or callable shape")
								}
							}
							return true
						})
					}
				}
			}
		}
	}
	globals := map[string][]string{
		"formalCommandRoutes":         {"internal/app/command_routes.go", "internal/app/command_registry.go"},
		"commandAvailabilityProfiles": {"internal/app/command_availability.go", "internal/app/command_registry.go", "internal/app/command_contracts.go"},
		"commandStateContracts":       {"internal/app/command_contracts.go"},
		"commandResultContracts":      {"internal/app/command_contracts.go"},
		"commandAncillaryEffects":     {"internal/app/command_contracts.go"},
	}
	constructors := []string{"newCollaborationExecution", "newFileSelectionExecution", "newUndoReplayExecution", "newTaskCancelExecution", "newAuxiliaryExecution", "newSharedProfileExecution", "newThemeImportExecution", "newHistorySelectionExecution", "newReaderExecution", "newSidebarInteractionExecution", "newHistoryLocationExecution", "newRepositoryPreferenceExecution", "newExecutionConfigurationExecution", "newDirectoryExecution", "newFileExportExecution", "newClipboardExecution", "newWorkspaceExecution", "newFilesViewExecution", "newTagExecution", "newReadLifecycleExecution"}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		domainFactory := fn != nil && (rel == "internal/app/settings_draft_commands.go" && fn.Name.Name == "settingsDraftRoute" || rel == "internal/app/activity_panel_commands.go" && fn.Name.Name == "activityPanelRoute")
		routeOwner := routes || typedBridge || domainFactory
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if slices.Contains(constructors, id.Name) && !routeOwner && (fn == nil || fn.Name != id) {
					issue("helper captures formal constructor outside registry")
				}
				if paths, ok := globals[id.Name]; ok && !slices.Contains(paths, rel) {
					issue("private registry authority escapes")
				}
				if id.Name == "validateCommandTarget" {
					issue("retired generic target fallback returns")
				}
				if slices.Contains([]string{"preparedCommand", "commandInvocation", "prepareTypedCommand", "typedCommandRoute", "argumentCommandRoute", "requestCommandRoute"}, id.Name) && !routeOwner && !execution {
					issue("helper retains typed execution preparation")
				}
				if id.Name == "commandRoute" && !routeOwner && !registry && rel != "internal/app/ui_commands.go" {
					issue("route type escapes declaration owner")
				}
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if slices.Contains(constructors, sel.Sel.Name) && !routeOwner {
					issue("helper captures formal constructor outside registry")
				}
				if sel.Sel.Name == "formalRoute" && !registry && !execution {
					issue("formal route escapes admitted invocation")
				}
				if sel.Sel.Name == "EffectContract" && !(execution && fn != nil && slices.Contains([]string{"ExecuteUICommand", "executeUICommand"}, fn.Name.Name)) && rel != "internal/cmdkernel/execution.go" && !(rel == "internal/app/app.go" && fn != nil && fn.Name.Name == "runTask") && !(rel == "internal/app/command_sequence_execution.go" && fn != nil && fn.Name.Name == "newSequenceFrame") {
					issue("helper captures result contract authority")
				}
			}
			if execution && fn != nil && fn.Name.Name == "executeUICommand" {
				if sw, ok := n.(*ast.SwitchStmt); ok && handlerSelector(sw.Tag) {
					issue("parallel handler switch returns")
				}
				if bin, ok := n.(*ast.BinaryExpr); ok && handlerSelector(bin.X) {
					if id, ok := bin.Y.(*ast.Ident); !ok || id.Name != "handleUndo" {
						issue("parallel handler selection returns")
					}
				}
			}
			return true
		})
	}
	if routes || typedBridge || availability || contracts {
		allowed := map[string][]string{
			"internal/app/command_routes.go":       {"fmt", "reflect", kernelPackage, executionPackage, featurePackage, pageKindPackage, "xggit/internal/collaboration"},
			"internal/app/command_domain_route.go": {"context", "fmt", "reflect", kernelPackage, executionPackage, featurePackage},
			"internal/app/command_availability.go": {"xggit/internal/gitread", executionPackage, featurePackage, pageKindPackage},
			"internal/app/command_contracts.go":    {"fmt", "reflect", "slices", "strings", kernelPackage, featurePackage},
		}
		for _, imp := range file.Imports {
			if imp.Name != nil || !slices.Contains(allowed[rel], literal(imp.Path)) {
				issue("binding imports hidden execution dependency")
			}
		}
	}
	if routes {
		ast.Inspect(file, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok || key.Name != "query" {
				return true
			}
			fn, ok := kv.Value.(*ast.FuncLit)
			if !ok {
				issue("query hides callable implementation")
				return false
			}
			parents := map[ast.Node]ast.Node{}
			var stack []ast.Node
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return true
				}
				if len(stack) > 0 {
					parents[n] = stack[len(stack)-1]
				}
				stack = append(stack, n)
				return true
			})
			calls := map[*ast.SelectorExpr]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if s, ok := call.Fun.(*ast.SelectorExpr); ok {
						calls[s] = true
					}
				}
				return true
			})
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if !slices.Contains([]string{"a.queryCollaborationCommand", "a.UICommands", "a.automationState", "a.commandAutomationContext", "a.UICommandResult", "a.actions.ReceiptSnapshot", "v.Summary", "a.sequenceResult", "a.definitionValidation"}, nodePublicationText(call.Fun)) {
						issue("query invokes non-observation authority")
					}
				}
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if !slices.Contains([]string{"DomainRaw", "Commands", "actions", "Error", "Code", "Message", "RequestID", "Target"}, sel.Sel.Name) && !calls[sel] {
						issue("query retains a method value or non-projection authority")
					}
					if nodePublicationText(sel) == "a.actions" {
						switch p := parents[sel].(type) {
						case *ast.BinaryExpr:
						case *ast.SelectorExpr:
							if p.Sel.Name != "ReceiptSnapshot" || !calls[p] {
								issue("query retains operation store")
							}
						default:
							issue("query retains operation store")
						}
					}
				}
				if id, ok := n.(*ast.Ident); ok && id.Name == "a" {
					if s, ok := parents[id].(*ast.SelectorExpr); !ok || s.X != id {
						issue("query returns or captures writable owner")
					}
				}
				if assign, ok := n.(*ast.AssignStmt); ok {
					for _, lhs := range assign.Lhs {
						switch lhs.(type) {
						case *ast.SelectorExpr, *ast.IndexExpr:
							issue("query writes nonlocal state")
						}
					}
				}
				switch n.(type) {
				case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt:
					issue("query retains callbacks or asynchronous work")
				}
				return true
			})
			return false
		})
	}
	if routes || typedBridge || availability || contracts {
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok.String() == "var" {
				for _, spec := range gen.Specs {
					v := spec.(*ast.ValueSpec)
					for _, name := range v.Names {
						expected := routes && name.Name == "formalCommandRoutes" || availability && name.Name == "commandAvailabilityProfiles" || contracts && slices.Contains([]string{"commandStateContracts", "commandResultContracts", "commandAncillaryEffects"}, name.Name)
						if !expected {
							issue("binding retains extra global authority")
						}
					}
				}
			}
		}
	}
	if contracts {
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"App", "session", "page", "prefs", "Store", "cmdexec"}, id.Name) {
				issue("state/result metadata captures business authority")
			}
			if typ, ok := n.(*ast.TypeSpec); ok {
				contractShape(typ, issue)
			}
			return true
		})
	}
	if contracts {
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				name := ""
				switch f := call.Fun.(type) {
				case *ast.Ident:
					name = f.Name
				case *ast.SelectorExpr:
					name = f.Sel.Name
				case *ast.IndexExpr:
					if s, ok := f.X.(*ast.SelectorExpr); ok {
						name = s.Sel.Name
					}
				}
				if !slices.Contains([]string{"Errorf", "Kind", "Elem", "NumField", "Field", "Get", "Split", "Clone", "Contains", "HasSuffix", "HasPrefix", "TrimSuffix", "stableBuiltinCommandID", "validCommandEffectRule", "clone", "commandStateFieldExists", "string", "len", "append", "panic", "StateID", "TypeFor"}, name) {
					issue("metadata invokes non-observation helper")
				}
			}
			switch n.(type) {
			case *ast.GoStmt, *ast.DeferStmt:
				issue("metadata retains asynchronous work")
			}
			return true
		})
	}

	if availability {
		localFunctions := map[string]bool{}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				localFunctions[fn.Name.Name] = true
			}
		}
		allowedCalls := []string{"registeredFeatures", "available", "panic", "string", "jobBelongsToPage", "restorePending", "restoreUnfinished", "dynamicReferences", "availabilityCheck", "availabilityFinish", "base", "terminal", "append", "len", "can", "current", "Capability", "preparePageCreation", "Error", "contentCommandDisabled", "updateCommandDisabled", "catalogClosureDisabled", "sharedProfileDisabled", "catalogPanelDisabled", "executionConfigurationDisabled", "themeFileDisabled", "themeEditDisabled", "commandJobRefs", "historyFoldDisabled", "historyLoadDisabled", "comparisonSwapDisabled", "resultPageDisabled", "readingPageDisabled", "retryQueryDisabled", "readingPresentationAvailability", "closingPageTargets", "undoReady", "restartDisabled", "versionFileCommandDisabled", "diagnosticCommandDisabled", "readingPage", "hasHistory", "hasDiff", "workspaceModalOpen", "sequenceDisabled", "tr"}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					name := ""
					switch f := call.Fun.(type) {
					case *ast.Ident:
						name = f.Name
					case *ast.SelectorExpr:
						name = f.Sel.Name
					}
					ownerPageList := fn.Name.Name == "buildCommandAvailabilityProfiles" && slices.Contains([]string{"a.owner.pages.Len", "a.owner.pages.At"}, nodePublicationText(call.Fun))
					catalogBrowser := fn.Name.Name == "buildCommandAvailabilityProfiles" && nodePublicationText(call.Fun) == "a.catalogBrowserAvailable"
					filterState := fn.Name.Name == "buildCommandAvailabilityProfiles" && nodePublicationText(call.Fun) == "p.historyFilter" && len(call.Args) == 0
					if !ownerPageList && !catalogBrowser && !filterState && !localFunctions[name] && !slices.Contains(allowedCalls, name) && name != "check" {
						issue("availability invokes non-observation helper")
					}
				}
				if assign, ok := n.(*ast.AssignStmt); ok {
					for _, lhs := range assign.Lhs {
						if sel, ok := lhs.(*ast.SelectorExpr); ok && !(fn.Name.Name == "buildCommandAvailabilityProfiles" && sel.Sel.Name == "allowUnavailable") {
							issue("availability writes nonlocal business state")
						}
						if _, ok := lhs.(*ast.IndexExpr); ok && fn.Name.Name != "buildCommandAvailabilityProfiles" {
							issue("availability writes shared container")
						}
					}
				}
				return true
			})
		}
	}

}

func contractShape(typ *ast.TypeSpec, issue func(string)) {
	ast.Inspect(typ.Type, func(n ast.Node) bool {
		leaks := false
		switch v := n.(type) {
		case *ast.FuncType, *ast.InterfaceType, *ast.ChanType, *ast.StarExpr, *ast.MapType:
			leaks = true
		case *ast.SelectorExpr:
			leaks = !slices.Contains([]string{"feature.AvailabilityID", "feature.StateID", "feature.ResultID", "feature.StateContract", "cmdkernel.ResultContract"}, nodePublicationText(v))
		}
		if leaks {
			issue("state/result contract leaks mutable or callable shape")
		}
		return true
	})
}
