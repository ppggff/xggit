package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func pageRestoreSource(r *Report, rel string, file *ast.File) {
	if rel == "internal/feature/catalog/execution.go" {
		sharedSource(r, rel, file, map[string][]string{
			"xggit/internal/gitread":     {"Executor", "SSHConfig", "ParseLocation"},
			"xggit/internal/repocatalog": {"Reference", "Catalog"}, "xggit/internal/sourceaccess": {"Executor"},
		})
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			allowed := map[string][]string{
				"Independent": {"lookup", "e.Snapshot", "sourceaccess.Executor", "c.endpoint"},
				"ForTask":     {"lookup", "e.Snapshot", "sourceaccess.Executor", "c.endpoint"},
				"endpoint":    {"gitread.ParseLocation", "parent.SSH.ID", "endpoint.ID"},
			}
			if _, ok := allowed[fn.Name.Name]; !ok {
				r.Violations = append(r.Violations, "page restore executor adds authority: "+rel)
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok && !slices.Contains(allowed[fn.Name.Name], nodePublicationText(call.Fun)) {
					r.Violations = append(r.Violations, "page restore executor invokes unowned helper: "+rel+":"+nodePublicationText(call.Fun))
				}
				if fn.Name.Name == "Independent" {
					if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"parent", "taskExecutor", "taskSourceID", "taskBinding", "ForTask"}, id.Name) {
						r.Violations = append(r.Violations, "page restore preparation borrows ambient execution: "+rel)
					}
					if call, ok := n.(*ast.CallExpr); ok && nodePublicationText(call.Fun) == "c.endpoint" && (len(call.Args) != 2 || nodePublicationText(call.Args[1]) != "nil") {
						r.Violations = append(r.Violations, "page restore preparation borrows ambient execution: "+rel)
					}
				}
				return true
			})
		}
		return
	}
	if rel == "internal/feature/pages/restore.go" {
		checkRestoreIdentity(r, file)
		return
	}
	if !application(rel) {
		return
	}
	const owner, blameOwner = "internal/app/page_restore_read.go", "internal/app/blame_read_result.go"
	allowed := map[string][]string{
		"maintainPageRestores":           {"internal/app/workspace_frame.go:beginWorkspaceFrame"},
		"readRestoredPage":               {"internal/app/workspace_commands.go:applyWorkspace", "internal/app/read_lifecycle.go:activateLifecyclePage", "internal/app/reading_reuse.go:whenReadingReady", owner + ":maintainPageRestores"},
		"restoreCommandPage":             {"internal/app/catalog_activation_commands.go:applyCatalogActivation", "internal/app/catalog_activation_commands.go:installCatalogActivation", "internal/app/catalog_reload_commands.go:beginCatalogReloadReading", "internal/app/undo_commands.go:commitInverse", "internal/app/fixed_file_commands.go:beginCachedFixedFileRestore", "internal/app/page_visits.go:applyVisit", "internal/app/app.go:switchWorktree", "internal/app/pages.go:refreshPage"},
		"snapshotReadResources":          {"internal/app/external_pages.go:maintainExternalReads", "internal/app/external_pages.go:readExternalPage", "internal/app/directory_derived_read.go:maintainDirectoryReads", "internal/app/comparison_pages.go:maintainComparisonHistoryRead", owner + ":readRestoredPage", owner + ":restoreCommandPage", "internal/app/repository_snapshot_read.go:readRepositorySnapshot"},
		"beginPageRestore":               {owner + ":readRestoredPage", owner + ":restoreCommandPage"},
		"pageRestoreReadCurrent":         {owner + ":publishSnapshotPageRead", owner + ":publishCommandPageRestore"},
		"restoredPageKind":               {owner + ":continueRestoredPageRead", owner + ":pageRestoreContinuationCurrent"},
		"pageRestoreContinuationCurrent": {"internal/app/history_read_result.go:readRestoredHistory", "internal/app/detail_read_result.go:readRestoredDetail", "internal/app/filebody_result.go:readSnapshotFileBody", "internal/app/search_read_result.go:readRestoredSearch", "internal/app/tag_read_result.go:readRestoredTag"},
		"pageRestoreResultMatches":       {owner + ":publishSnapshotPageRead", owner + ":publishCommandPageRestore"},
		"discardPageRestoreRead":         {owner + ":publishSnapshotPageRead", owner + ":publishCommandPageRestore", owner + ":continueRestoredPageRead"},
		"installRestoredPageRead":        {owner + ":publishSnapshotPageRead", owner + ":publishCommandPageRestore"},
		"publishSnapshotPageRead":        {owner + ":beginPageRestore"},
		"publishCommandPageRestore":      {owner + ":beginPageRestore"},
		"continueRestoredPageRead":       {owner + ":beginPageRestore"},
		"beginBlameRead":                 {blameOwner + ":loadBlame", owner + ":beginPageRestore"},
		"publishBlameResult":             {blameOwner + ":beginBlameRead"},
		"showBlame":                      {blameOwner + ":publishBlameResult", "internal/app/fixed_file_commands.go:applyFixedFileNavigation"},
		"configuredExecutionForLocation": {"internal/app/collaboration_index.go:collaborationIndexKeyForProjection", "internal/app/collaboration_index.go:maintainCollaborationIndex", "internal/app/directory_derived_read.go:directoryConfiguration", "internal/app/comparison_pages.go:wantedComparisonHistory", owner + ":snapshotReadResources", "internal/app/navigation_menus.go:navigationMenuToken", "internal/app/sidebar_reference_read.go:sidebarReferenceKey", "internal/app/versions_pages.go:Configuration"},
		"newExecutionBinding":            {owner + ":snapshotReadResources", "internal/app/execution_binding.go:bindingForTask", "internal/app/sidebar_reference_read.go:maintainSidebarReferenceReads", "internal/app/cli_source.go:queryCLISource", "internal/app/object_git.go:planObjectGit", "internal/app/cli_ui_show.go:prepareShowIntent", "internal/app/cli_composite.go:queryCLICompositeExcerpt"},
	}
	helperCalls := map[string][]string{
		"configuredExecutionForLocation": {"a.gitExecutor", "a.catalog.Independent"},
		"newExecutionBinding":            {"gitread.NewBindingFactory", "a.bindingFactory.Bind", "a.bindingFactory.Transport"},
		"snapshotReadResources":          {"a.catalogLookup", "a.configuredExecutionForLocation", "a.newExecutionBinding", "r.binding.Executor"},
		"readRestoredPage":               {"a.beginPageRestore", "a.snapshotReadResources", "err.Error", "a.reportError", "pages.MayRestoreSnapshot", "p.restoreLocation"},
		"restoreCommandPage":             {"contract.Admit", "pages.RestoreSource", "a.taskOwnerAllowed", "a.catalogLookup", "a.snapshotReadResources", "a.beginPageRestore", "resources.binding.Executor", "e.Fail", "err.Error", "a.reportError", "p.restorePending", "p.restoreLocation"},
		"beginPageRestore":               {"p.primary.Next", "p.installPageState", "p.primaryReadSlot", "cloneCatalogPageReading", "fmt.Errorf", "pages.ReaderForRestore", "applyPageInputs", "v.target", "target.Request", "a.newPageRead", "s.repo.Identity", "plan.start", "historyread.Restore", "p.blame.Restoring", "a.beginBlameRead", "p.beginPrimary", "p.endPrimary", "a.publishSnapshotPageRead", "a.publishCommandPageRestore", "a.continueRestoredPageRead", "p.WithKind"},
		"pageRestoreReadCurrent":         {"plan.current", "plan.page.primary.Reading"},
		"restoredPageKind":               {"plan.handoff.current", "p.restorePending", "readtarget.SameComparison", "p.RestoredKind", "p.fileBody.ArtifactKind"},
		"pageRestoreContinuationCurrent": {"a.restoredPageKind"},
		"pageRestoreResultMatches":       {"pages.RestoreMatches"},
		"discardPageRestoreRead":         {"plan.ownsSlot", "plan.page.invalidatePrimaryRead"},
		"installRestoredPageRead":        {"p.installPageState", "p.installDetailState", "p.installFilesState", "p.files.RebindTree", "readPageFilesFields", "readPageFilesFields(v).Visit", "p.Mode", "p.Comparison", "resumePageContent", "plan.restoredWorktree", "p.clearPrimaryTarget", "p.bindPageRepository", "p.WithCommit", "p.WithCommit(result.Commit).WithNotice", "p.info.WithParts"},
		"publishSnapshotPageRead":        {"a.pageRestoreReadCurrent", "plan.page.settlePrimaryRead", "discardPageRestoreRead", "pageRestoreResultMatches", "a.installRestoredPageRead", "hasHistory", "a.reconcileNavigationPage"},
		"publishCommandPageRestore":      {"a.pageRestoreReadCurrent", "plan.page.invalidatePrimaryRead", "discardPageRestoreRead", "pageRestoreResultMatches", "plan.execution.Fail", "a.lifecycleValue", "a.typedTaskGuard", "len", "plan.task.Kernel.Commit", "p.primaryReadSlot", "a.installRestoredPageRead", "a.uiStateToken", "e.Fail", "err.Error"},
		"continueRestoredPageRead":       {"a.restoredPageKind", "discardPageRestoreRead", "func() {\n\tplan.handoff = nil\n}", "behaviorOf", "behaviorOf(kind).restore"},
		"restoreHistoryPage":             {"a.readRestoredHistory"},
		"restoreTagPage":                 {"a.readRestoredTag"},
		"restoreArtifactPage":            {"a.prepareArtifactName", "a.readSnapshotFileBody", "a.loadArtifact"},
		"restoreSearchPage":              {"plan.snapshot.savedSearch.ShouldRestore", "a.readRestoredSearch"},
		"restoreDetailPage":              {"p.Mode", "p.ReadingTarget", "p.installFilesState", "p.ReadingTarget().StandaloneWorktreeFile", "a.readRestoredDetail", "p.listedFiles", "p.listedFiles().WithFiles", "p.files.First", "a.readSnapshotFileBody", "a.loadFile"},
		"restoreTodoPage":                {},
	}
	aliases := map[string]bool{}
	selectorNames := map[*ast.Ident]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		if selector, ok := n.(*ast.SelectorExpr); ok {
			selectorNames[selector.Sel] = true
		}
		return true
	})
	for _, imp := range file.Imports {
		if literal(imp.Path) == "xggit/internal/historyread" {
			alias := "historyread"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			aliases[alias] = true
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		key := rel + ":"
		if fn != nil {
			key += fn.Name.Name
		}
		calls := map[ast.Expr]*ast.CallExpr{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				calls[c.Fun] = c
			}
			return true
		})
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.SelectorExpr:
				if x, ok := v.X.(*ast.Ident); ok && aliases[x.Name] && v.Sel.Name == "Restore" {
					if key != owner+":beginPageRestore" && key != blameContentFile+":Read" || calls[v] == nil {
						r.Violations = append(r.Violations, "page restore reader escapes owned worker: "+key)
					}
				}
				if nodePublicationText(v) == "blame.Read" && (key != blameOwner+":beginBlameRead" || calls[v] == nil) {
					r.Violations = append(r.Violations, "page restore reader escapes owned worker: "+key)
				}
				if owners, protected := allowed[v.Sel.Name]; protected {
					if !slices.Contains(owners, key) || calls[v] == nil {
						r.Violations = append(r.Violations, "page restore capability escapes concrete owner: "+key+":"+v.Sel.Name)
					}
				}
			case *ast.Ident:
				if selectorNames[v] {
					return true
				}
				if v.Name == "pageRestoreRead" && rel != owner && rel != pageKindFile && key != "internal/app/history_read_result.go:readRestoredHistory" && key != "internal/app/detail_read_result.go:readRestoredDetail" && key != "internal/app/filebody_result.go:readSnapshotFileBody" && key != "internal/app/search_read_result.go:readRestoredSearch" && key != "internal/app/tag_read_result.go:readRestoredTag" {
					r.Violations = append(r.Violations, "page restore runtime leaks through projection or alias: "+key)
				}
				if owners, protected := allowed[v.Name]; protected {
					if fn != nil && fn.Name == v {
						return true
					}
					if !slices.Contains(owners, key) || calls[v] == nil {
						r.Violations = append(r.Violations, "page restore capability captured through alias: "+key+":"+v.Name)
					}
				}
			}
			return true
		})
		if fn == nil {
			continue
		}
		if rel == owner {
			if fn.Name.Name == "beginPageRestore" && !restoreInputsBeforeRead(fn) {
				r.Violations = append(r.Violations, "page restore captures an owner before installing the saved page ID: "+key)
			}
			body := nodePublicationText(fn.Body)
			required := map[string][]string{
				"pageRestoreReadCurrent":         {"plan.handoff == nil", "plan.current(a)", "plan.page.primary.Reading(plan.generation)"},
				"installRestoredPageRead":        {"p.bindPageRepository(result.Repo)", "plan.handoff = plan.restoredWorktree(a)"},
				"restoredPageKind":               {"plan.handoff == nil", "!plan.handoff.current(a)", "p.restorePending() || !readtarget.SameComparison(p.repo, plan.handoff.repo, saved.Comparison, saved.Scope)", "return p.RestoredKind(pages.RestoreIdentity{", "Kind: saved.Kind", "Comparison: saved.Comparison", "Path: saved.CurrentPath", "Source: saved.SourceRev", "Mode: saved.Mode", "Side: saved.Side", "Scope: saved.Scope", "Artifact: saved.ArtifactKind", "p.fileBody.ArtifactKind()"},
				"pageRestoreContinuationCurrent": {"_, current := a.restoredPageKind(plan)", "return current"},
				"pageRestoreResultMatches":       {"return plan != nil && pages.RestoreMatches(plan.request, result)"},
				"readRestoredPage":               {"!pages.MayRestoreSnapshot(a.closing, p != nil, p.restoreParked)"},
				"restoreCommandPage":             {"a.taskOwnerAllowed(e, parent) && !a.closing", "s != nil && p != nil && p.restorePending()", "contract.Admit(", "if !check.Proceed"},
				"beginPageRestore":               {"pages.ReaderForRestore(waiting, p.primary.Next().unverified)", "target.Request(s.repo.Identity())", "a.newPageRead(s, p, p.primaryReadSlot(), e)", "read.resources = resources", "a.beginBlameRead(read, parent, next)", "pageRead: read", "if !plan.start(a, parent, saved.Path, \"restore-page\","},
				"continueRestoredPageRead":       {"kind, current := a.restoredPageKind(plan)", "if !current", "plan.handoff = nil", "behaviorOf(kind).restore(a, plan)"},
				"restoreDetailPage":              {"v.Kind != pagekind.Compare || !p.ReadingTarget().StandaloneWorktreeFile(v.CurrentPath)"},
			}
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(body, guard) {
					r.Violations = append(r.Violations, "page restore concrete continuation guard missing: "+key+":"+guard)
				}
			}
		}
		if helpers, protected := helperCalls[fn.Name.Name]; protected {
			appAliases := map[string]bool{"a": true}
			for changed := true; changed; {
				changed = false
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if spec, ok := n.(*ast.ValueSpec); ok {
						for i, value := range spec.Values {
							if i < len(spec.Names) && pageRestoreAppAlias(value, appAliases) && !appAliases[spec.Names[i].Name] {
								appAliases[spec.Names[i].Name], changed = true, true
							}
						}
					}
					if loop, ok := n.(*ast.RangeStmt); ok && pageRestoreAppAlias(loop.X, appAliases) {
						for _, value := range []ast.Expr{loop.Key, loop.Value} {
							if id, ok := value.(*ast.Ident); ok && !appAliases[id.Name] {
								appAliases[id.Name], changed = true, true
							}
						}
					}
					if assign, ok := n.(*ast.AssignStmt); ok {
						for i, rhs := range assign.Rhs {
							if i < len(assign.Lhs) && pageRestoreAppAlias(rhs, appAliases) {
								if id, ok := assign.Lhs[i].(*ast.Ident); ok && !appAliases[id.Name] {
									appAliases[id.Name], changed = true, true
								}
							}
						}
					}
					return true
				})
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if increment, ok := n.(*ast.IncDecStmt); ok && pageRestoreAppAlias(increment.X, appAliases) {
					r.Violations = append(r.Violations, "page restore writes App state through increment alias: "+key)
				}
				if call, ok := n.(*ast.CallExpr); ok {
					if !executionLookupCall(call) && !receiptFactRead(call) && !slices.Contains(helpers, nodePublicationText(call.Fun)) {
						r.Violations = append(r.Violations, "page restore calls unbounded authority helper: "+key+":"+nodePublicationText(call.Fun))
					}
				}
				if assign, ok := n.(*ast.AssignStmt); ok {
					for _, lhs := range assign.Lhs {
						if _, local := lhs.(*ast.Ident); local && nodePublicationText(lhs) != "a" {
							continue
						}
						if !pageRestoreAppAlias(lhs, appAliases) {
							continue
						}
						name := nodePublicationText(lhs)
						allowedWrite := fn.Name.Name == "newExecutionBinding" && slices.Contains([]string{"a.bindingFactory", "a.sshTransport"}, name)
						if !allowedWrite {
							r.Violations = append(r.Violations, "page restore writes App state through direct or shared alias: "+key)
						}
					}
				}
				return true
			})
		}
		if _, protected := allowed[fn.Name.Name]; protected {
			expected := owner
			if slices.Contains([]string{"configuredExecutionForLocation", "newExecutionBinding"}, fn.Name.Name) {
				expected = "internal/app/execution_binding.go"
			}
			if slices.Contains([]string{"beginBlameRead", "publishBlameResult"}, fn.Name.Name) {
				expected = blameOwner
			}
			if fn.Name.Name == "showBlame" {
				expected = "internal/app/blame_pages.go"
			}
			if rel != expected {
				r.Violations = append(r.Violations, "page restore authority declared outside owner: "+key)
			}
		}
		if slices.Contains([]string{"snapshotReadResources", "readRestoredPage", "restoreCommandPage", "beginPageRestore", "beginBlameRead", "configuredExecutionForLocation", "newExecutionBinding"}, fn.Name.Name) {
			ast.Inspect(fn, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"active", "activeTask", "taskExecutor", "taskBinding", "taskSourceID"}, id.Name) {
					r.Violations = append(r.Violations, "page restore preparation borrows ambient execution: "+key)
				}
				return true
			})
		}
		if slices.Contains([]string{"publishSnapshotPageRead", "publishCommandPageRestore", "installRestoredPageRead"}, fn.Name.Name) {
			if fn.Type.Params == nil || len(fn.Type.Params.List) != 2 || nodePublicationText(fn.Type.Params.List[0].Type) != "*pageRestoreRead" || nodePublicationText(fn.Type.Params.List[1].Type) != "historyread.RestoreResult" {
				r.Violations = append(r.Violations, "page restore publication loses concrete payload: "+key)
			}
		}
		if fn.Name.Name == "publishSnapshotPageRead" || fn.Name.Name == "publishCommandPageRestore" {
			condition := "plan == nil || plan.execution != nil || plan.task != nil || !a.pageRestoreReadCurrent(plan)"
			if fn.Name.Name == "publishCommandPageRestore" {
				condition = "plan == nil || plan.execution == nil || plan.task == nil || !a.pageRestoreReadCurrent(plan)"
			}
			if fn.Body == nil || len(fn.Body.List) < 2 {
				r.Violations = append(r.Violations, "page restore publication lacks origin admission: "+key)
				continue
			}
			check, ok := fn.Body.List[0].(*ast.IfStmt)
			payload, ok2 := fn.Body.List[1].(*ast.IfStmt)
			if !ok || nodePublicationText(check.Cond) != condition || !ok2 || nodePublicationText(payload.Cond) != "!pageRestoreResultMatches(plan, result)" {
				r.Violations = append(r.Violations, "page restore publication lacks origin or payload admission: "+key)
			}
		}
	}
}

func pageRestoreAppAlias(expr ast.Expr, aliases map[string]bool) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if _, ok := n.(*ast.CallExpr); ok {
			return false // admitted helpers return their concrete detached values
		}
		if id, ok := n.(*ast.Ident); ok && aliases[id.Name] {
			found = true
		}
		return true
	})
	return found
}

// Follow the concrete snapshot checks across their package boundary.
// A helper with the right name but an unconditional return is insufficient.
func checkRestoreIdentity(r *Report, file *ast.File) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		steps := fn.Body.List
		valid := false
		switch fn.Name.Name {
		case "RestoreMatches":
			valid = len(steps) == 1 && nodePublicationText(steps[0]) == `return result.Repo != nil && result.Request == request && result.Repo.Identity() == request.Common && (request.Commit == "" || result.Commit.OID == request.Commit)`
		case "RestoredKind":
			if len(steps) == 3 {
				reject, ok := steps[1].(*ast.IfStmt)
				valid = ok && reject.Init == nil && reject.Else == nil && len(reject.Body.List) == 2 && nodePublicationText(reject.Cond) == "live != saved" && nodePublicationText(reject.Body.List[1]) == "return zero, false" &&
					nodePublicationText(steps[0]) == "live := RestoreIdentity{Kind: s.kind, Comparison: s.target.Comparison, Path: s.currentPath, Source: s.sourceRev, Scope: s.target.Scope, Artifact: artifact, Mode: s.mode, Side: s.target.Side}" && nodePublicationText(steps[2]) == "return saved.Kind, true"
			}
		default:
			continue
		}
		if !valid {
			r.Violations = append(r.Violations, "page restore identity check missing: "+fn.Name.Name)
		}
	}
}

// Applying saved page inputs installs the persisted ID. A task tied to the
// temporary shell will reject its own successful result as a late arrival.
func restoreInputsBeforeRead(fn *ast.FuncDecl) bool {
	prepared := false
	for _, stmt := range fn.Body.List {
		if _, ok := stmt.(*ast.AssignStmt); ok && nodePublicationText(stmt) == "read := a.newPageRead(s, p, p.primaryReadSlot(), e)" {
			return prepared
		}
		if branch, ok := stmt.(*ast.IfStmt); ok && nodePublicationText(branch.Cond) == "reader == pages.ReadSavedPage" {
			for _, step := range branch.Body.List {
				if install, ok := step.(*ast.IfStmt); ok && nodePublicationText(install.Cond) == "!p.inputsRestored" && len(install.Body.List) == 1 && nodePublicationText(install.Body.List[0]) == "applyPageInputs(p, v)" {
					prepared = true
				}
			}
		}
	}
	return false
}
