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
	hostContracts := rel == "internal/app/command_contracts.go"
	contracts := hostContracts || rel == "internal/feature/contract_validation.go"
	availability := rel == "internal/app/command_availability.go"
	checks := rel == "internal/feature/availability.go"
	issue := func(message string) { r.Violations = append(r.Violations, "registered route "+message+": "+rel) }
	for _, imp := range file.Imports {
		if imp.Name != nil && (literal(imp.Path) == kernelPackage || literal(imp.Path) == executionPackage) {
			issue("package is reviewed by its own name")
		}
		// Neither layer can import a feature or its schema. The transport
		// shares a value-only JSON reader with the schema. Its dependencies
		// are checked separately in sharedUses.
		if path := literal(imp.Path); path != "xggit/internal/gitread" && (strings.HasPrefix(path, "xggit/") || strings.Contains(path, ".")) {
			if kernelSource(rel) {
				issue("command kernel depends on another package")
			} else if executionSource(rel) && path != kernelPackage && path != "xggit/internal/commandjson" {
				issue("command execution depends on another package")
			}
		}
	}
	if featureSupport(rel) {
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok {
				for _, item := range gen.Specs {
					if typ, ok := item.(*ast.TypeSpec); ok && typ.Name.Name == "CommandContract" {
						contractShape(typ, issue)
					}
				}
			}
		}
	}
	if kernelSource(rel) || featureSupport(rel) {
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok {
				for _, spec := range gen.Specs {
					if typ, ok := spec.(*ast.TypeSpec); ok && (typ.Name.Name == "ResultContract" || typ.Name.Name == "StateContract" || kernelSource(rel) && (typ.Name.Name == "Related" || typ.Name.Name == "ResultSpec")) {
						contractShape(typ, issue)
						// A named type could carry the same shape from another file.
						ast.Inspect(typ.Type, func(n ast.Node) bool {
							if field, ok := n.(*ast.Field); ok {
								switch strings.TrimPrefix(nodePublicationText(field.Type), "[]") {
								case "string", "bool", "int":
								case "ResultContract":
									if !kernelSource(rel) || typ.Name.Name != "ResultSpec" || nodePublicationText(field.Type) != "ResultContract" {
										issue("unsafe result declaration")
									}
								case "Related":
									if !kernelSource(rel) || typ.Name.Name != "ResultContract" || nodePublicationText(field.Type) != "[]Related" {
										issue("nonlocal result authority")
									}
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
	// Declarations receive a write-only registration function. The map
	// itself stays private so a later group cannot patch an earlier policy.
	formGroups := []string{"internal/app/command_form_reading.go", "internal/app/command_form_workspace.go", "internal/app/command_form_tools.go"}
	globals := map[string][]string{
		"commandForms":                {"internal/app/command_forms.go"},
		"buildCommandForms":           {"internal/app/command_forms.go", "internal/app/ui_commands.go"},
		"addForm":                     append(slices.Clone(formGroups), "internal/app/command_forms.go"),
		"formalCommandRoutes":         {"internal/app/command_routes.go", "internal/app/command_registry.go"},
		"commandAvailabilityProfiles": {"internal/app/command_availability.go", "internal/app/command_registry.go", "internal/app/command_contracts.go"},
		"commandStateContracts":       {"internal/app/command_contracts.go"},
		"commandResultContracts":      {"internal/app/command_contracts.go"},
	}
	constructors := []string{"newFileSelectionExecution", "beginUndoReplay", "beginTaskCancel", "beginAuxiliary", "newThemeImportExecution", "newHistorySelectionExecution", "newReaderExecution", "newSidebarInteractionExecution", "newHistoryLocationExecution", "newRepositoryPreferenceExecution", "newDirectoryExecution", "newClipboardExecution", "beginWorkspace", "newFilesViewExecution", "newReadLifecycleExecution"}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		routeOwner := routes || typedBridge
		ast.Inspect(decl, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && (routes || typedBridge) && nodePublicationText(sel.X) == "pages" {
				permitted := fn != nil && (typedBridge && fn.Name.Name == "commandTarget" && sel.Sel.Name == "CommandTarget" || typedBridge && fn.Name.Name == "readingPage" && sel.Sel.Name == "ReadOwner" || routes && fn.Name.Name == "lifecycleInvocation" && sel.Sel.Name == "Opening")
				if !permitted {
					issue("binding reaches an unrelated page capability")
				}
			}
			// The host can adapt a registered feature and copy its metadata.
			// It no longer defines individual commands or query implementations.
			if call, ok := n.(*ast.CallExpr); ok {
				if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "def" {
					issue("uses a retired command declaration")
				}
			}
			if lit, ok := n.(*ast.CompositeLit); ok && len(lit.Elts) > 0 {
				if id, ok := lit.Type.(*ast.Ident); ok {
					switch id.Name {
					case "commandCapture":
						for _, field := range lit.Elts {
							if _, ok := field.(*ast.KeyValueExpr); !ok {
								issue("positional request authority")
							}
						}
					case "commandForm":
						if !slices.Contains(formGroups, rel) || fn == nil || fn.Recv != nil || !strings.HasSuffix(fn.Name.Name, "Forms") {
							issue("declares a form outside a registration group")
						}
					case "commandSummary":
						if fn == nil || !registry || fn.Name.Name != "summary" {
							issue("constructs a summary outside the registered catalog")
						}
					case "commandDefinition":
						if fn == nil || !(typedBridge && fn.Name.Name == "command") {
							issue("declares a command outside its feature")
						}
					case "commandRoute":
						if !typedBridge || fn == nil || fn.Recv != nil || fn.Name.Name != "bindFeature" {
							issue("constructs a handler outside the feature binding")
						}
					}
				}
			}
			if kv, ok := n.(*ast.KeyValueExpr); ok {
				if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "caller" && (rel != "internal/app/collaboration_query.go" || fn == nil || fn.Name.Name != "authenticatedCommand") {
					issue("constructs caller outside authenticated command")
				}
			}
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "caller" && (rel != "internal/app/discussion_commands.go" || fn == nil || !slices.Contains([]string{"discussionCommandHost", "Resources", "Lookup"}, fn.Name.Name)) {
				issue("escapes authenticated caller")
			}
			if routes {
				if kv, ok := n.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok && (key.Name == "query" || key.Name == "prepare") {
						issue("constructs a handler outside the feature binding")
					}
				}
			}
			if id, ok := n.(*ast.Ident); ok {
				if slices.Contains([]string{"buildFormalCommandRoutes", "typedCommandRoute", "argumentCommandRoute"}, id.Name) {
					issue("restores a retired route factory")
				}
				if slices.Contains(constructors, id.Name) && !routeOwner && (fn == nil || fn.Name != id) {
					issue("helper captures formal constructor outside registry")
				}
				if paths, ok := globals[id.Name]; ok && !slices.Contains(paths, rel) {
					issue("private registry authority escapes")
				}
				// Only actual submissions have a private intent or an authenticated
				// caller. A restore helper must not manufacture either capability.
				switch id.Name {
				case "asUserIntent", "authenticatedCommand", "userIntent", "IntentID", "intentID":
					if !commandIdentityOwner(rel, fn, id.Name) {
						issue("request identity escapes its owner")
					}
				}
				if id.Name == "validateCommandTarget" {
					issue("retired generic target fallback returns")
				}
				if slices.Contains([]string{"preparedCommand", "preparedAction", "commandInvocation", "prepareTypedCommand"}, id.Name) && !routeOwner && !execution {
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
				if sel.Sel.Name == "CommitRelated" || sel.Sel.Name == "RequireRelated" || sel.Sel.Name == "WithRelatedEffect" || sel.Sel.Name == "BeforeSuccess" {
					if !relatedPublisher(rel, fn, sel.Sel.Name) {
						issue("coordinator authority outside the registered publisher")
					}
				}
				if sel.Sel.Name == "EffectContract" && !(execution && fn != nil && slices.Contains([]string{"ExecuteUICommand", "executeUICommand"}, fn.Name.Name)) && rel != "internal/cmdkernel/execution.go" && !(rel == "internal/app/app.go" && fn != nil && fn.Name.Name == "runTask") && !(rel == "internal/app/command_sequence_execution.go" && fn != nil && fn.Name.Name == "newSequenceFrame") {
					issue("helper captures result contract authority")
				}
			}
			if execution && fn != nil && fn.Name.Name == "executeUICommand" {
				if sw, ok := n.(*ast.SwitchStmt); ok && handlerSelector(sw.Tag) {
					issue("parallel handler switch returns")
				}
				if bin, ok := n.(*ast.BinaryExpr); ok && (handlerSelector(bin.X) || handlerSelector(bin.Y)) {
					issue("parallel handler selection returns")
				}
			}
			return true
		})
	}
	if routes || typedBridge || availability || contracts || checks {
		allowed := map[string][]string{
			"internal/feature/availability.go":        {"fmt", "slices"},
			"internal/app/command_routes.go":          {"fmt", "reflect", kernelPackage, executionPackage, featurePackage, pageKindPackage, featurePackage + "/pages"},
			"internal/app/command_domain_route.go":    {"context", "fmt", "reflect", kernelPackage, executionPackage, featurePackage, featurePackage + "/pages"},
			"internal/app/command_availability.go":    {"xggit/internal/gitread", executionPackage, featurePackage, pageKindPackage},
			"internal/app/command_contracts.go":       {"fmt", "reflect", "slices", kernelPackage, featurePackage},
			"internal/feature/contract_validation.go": {"fmt", "reflect", "slices", "strings", "xggit/internal/commandschema", kernelPackage},
		}
		for _, imp := range file.Imports {
			if imp.Name != nil || !slices.Contains(allowed[rel], literal(imp.Path)) {
				issue("binding imports hidden execution dependency")
			}
		}
	}
	if routes || typedBridge || availability || contracts || checks {
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok.String() == "var" {
				for _, spec := range gen.Specs {
					v := spec.(*ast.ValueSpec)
					for _, name := range v.Names {
						expected := routes && name.Name == "formalCommandRoutes" || availability && name.Name == "commandAvailabilityProfiles" || hostContracts && slices.Contains([]string{"commandStateContracts", "commandResultContracts"}, name.Name)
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
				pure := slices.Contains([]string{"commandschema.BuiltinID", "feature.ValidateState", "feature.ValidateResult", "declared.Result", "declared.Result(id, commandResultContracts[result]).Freeze", "c.publications.Snapshot", "c.effectiveResult", "r.Related", "commandAvailabilityProfiles[c.availability].Validate"}, nodePublicationText(call.Fun))
				if !pure && !slices.Contains([]string{"Errorf", "Kind", "Elem", "NumField", "Field", "Get", "Split", "Clone", "Contains", "HasSuffix", "HasPrefix", "TrimSuffix", "bool", "clone", "StateFieldExists", "string", "len", "append", "panic", "StateID", "TypeFor"}, name) {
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

	if availability || checks {
		localFunctions := map[string]bool{}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				localFunctions[fn.Name.Name] = true
			}
		}
		allowedCalls := []string{"available", "panic", "string", "current", "searchHost", "Page", "Blocked", "workspaceModalOpen", "sequenceDisabled", "tr"}
		if checks {
			allowedCalls = []string{"panic", "len", "text", "Errorf", "Clone"}
		}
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
					placeholder := fn.Name.Name == "availableOwner" && nodePublicationText(call.Fun) == "s.unavailable.Present" && len(call.Args) == 0
					output := fn.Name.Name == "buildCommandAvailabilityProfiles" && nodePublicationText(call.Fun) == "a.commandPanel.OutputDisabled" && len(call.Args) == 0
					pageKind := fn.Name.Name == "buildCommandAvailabilityProfiles" && nodePublicationText(call.Fun) == "a.page.Kind" && len(call.Args) == 0
					historyResults := fn.Name.Name == "buildCommandAvailabilityProfiles" && slices.Contains([]string{`historyConditionsFor(a.page)`, `historyConditionsFor(a.page).Disabled(d.ID, "")`}, nodePublicationText(call))
					registered := false
					switch fn.Name.Name {
					case "buildCommandAvailabilityProfiles":
						registered = slices.Contains([]string{"feature.Checks", "rule.id.PerRow", "rows.AddRule", "order.ForRule", "rows.Require"}, nodePublicationText(call.Fun))
					case "availableOwner":
						registered = slices.Contains([]string{"owner.Reason", "commandAvailabilityProfiles[d.availability].AllowsOffline"}, nodePublicationText(call.Fun))
					case "reason":
						registered = nodePublicationText(call.Fun) == "commandAvailabilityProfiles[d.availability].Reason"
					}
					if !registered && !historyResults && !pageKind && !output && !placeholder && !localFunctions[name] && !slices.Contains(allowedCalls, name) && name != "check" {
						issue("availability invokes non-observation helper")
					}
				}
				if assign, ok := n.(*ast.AssignStmt); ok {
					for _, lhs := range assign.Lhs {
						if _, ok := lhs.(*ast.SelectorExpr); ok {
							issue("availability writes nonlocal business state")
						}
						if index, ok := lhs.(*ast.IndexExpr); ok && !(availability && fn.Name.Name == "buildCommandAvailabilityProfiles" && nodePublicationText(index.X) == "profiles" || checks && (fn.Name.Name == "AddRule" || fn.Name.Name == "Require") && nodePublicationText(index.X) == "r") {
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
			if typ.Name.Name == "UICommandContract" && typ.Assign.IsValid() && v == typ.Type && nodePublicationText(v) == "feature.CommandContract" {
				return true
			}
			leaks = !slices.Contains([]string{"feature.AvailabilityID", "feature.StateID", "feature.ResultID", "feature.StateContract", "cmdkernel.ResultContract", "cmdkernel.ResultSpec", "feature.EffectPlan"}, nodePublicationText(v))
		}
		if leaks {
			issue("state/result contract leaks mutable or callable shape")
		}
		return true
	})
}

func commandIdentityOwner(rel string, fn *ast.FuncDecl, name string) bool {
	if !strings.HasPrefix(rel, "internal/app/") {
		return name == "IntentID" && (fn == nil && (rel == "internal/feature/admission.go" || rel == "internal/feature/discussion/publication.go") ||
			fn != nil && rel == "internal/feature/discussion/prepare.go" && fn.Name.Name == "Resolve")
	}
	file := strings.TrimPrefix(rel, "internal/app/")
	if fn == nil {
		return name == "userIntent" && file == "ui_command_types.go" || name == "intentID" && file == "command_availability.go"
	}
	key := file + ":" + fn.Name.Name
	switch name {
	case "asUserIntent":
		return key == "ui_command_types.go:asUserIntent" || key == "collaboration_commands.go:submitCollaboration" || key == "ui_command_panel.go:executePanelRequest"
	case "authenticatedCommand":
		return key == "collaboration_query.go:authenticatedCommand" || key == "cli_todo.go:submitCLITodo" || key == "collaboration_query.go:executeCollaborationAutomation"
	case "userIntent":
		return key == "ui_command_types.go:asUserIntent" || key == "ui_command_execution.go:executeUICommand"
	}
	return key == "command_domain_route.go:bindFeature" || key == "discussion_commands.go:discussionCommandHost" || key == "ui_command_execution.go:executeUICommand"
}

// Closures may run after the initiating action returned. They must still
// publish on that execution, through the reviewed coordinator for the phase.
func relatedPublisher(rel string, fn *ast.FuncDecl, member string) bool {
	if fn == nil {
		return false
	}
	owner := strings.TrimPrefix(rel, "internal/") + ":" + fn.Name.Name
	switch member {
	case "BeforeSuccess":
		return owner == "app/panel_coordination.go:preparePanelCoordination" || owner == "cmdkernel/execution.go:finishIfReady" || owner == "cmdkernel/execution.go:Terminate"
	case "WithRelatedEffect":
		return owner == "feature/panels/follow.go:Result"
	case "RequireRelated":
		return owner == "app/toolbar_use.go:coordinateToolbarUse"
	case "CommitRelated":
		return slices.Contains([]string{"app/toolbar_use.go:coordinateToolbarUse", "app/auxiliary_commands.go:publishAuxiliary", "app/panel_coordination.go:closeReplayedSearchRecords", "feature/versions/engine.go:Follow", "feature/catalog/window.go:Apply", "feature/browse/engine.go:HandOver", "feature/logs/console.go:Apply"}, owner)
	}
	return false
}
