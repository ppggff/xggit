package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// Workspace reads carry concrete data to one command publication or one
// installed-snapshot port. No arbitrary apply closure or ambient nil fallback.
func workspaceResultSource(r *Report, rel string, file *ast.File) {
	// Follow each gate to its concrete implementation. Calling a helper
	// with the right arguments is not sufficient if its checks are removed.
	if rel == "internal/feature/pages/admission.go" || rel == "internal/feature/history/window_dispatch.go" || rel == "internal/feature/detail/delivery.go" || rel == "internal/feature/detail/prepare.go" {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			want := map[string]string{
				"ReadAuthority":  "{ return guard.PageIncarnation != 0 && guard.SourceEpoch != 0 && snapshot != command && (!snapshot || !parent) }",
				"ContinueWindow": "{ return next != nil && published && installed && err == nil }",
				"ContinueMerge":  "{ return published && pending != nil && r.Failure == nil && r.ContentError == nil }",
				"CanBegin":       "{ return plan.Kind >= Changes && plan.Kind <= Shallow && (bound || setup != nil || !snapshot && plan.Kind == Shallow) }",
				"RetryHead":      "{ return external && errors.Is(err, gitread.ErrReadHeadChanged) && current() }",
			}[fn.Name.Name]
			if want != "" && (fn.Body == nil || strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") != want) {
				r.Violations = append(r.Violations, "workspace result loses read ownership or continuation guard: "+rel+":"+fn.Name.Name)
			}
		}
	}
	if rel == "internal/historyread/discover.go" {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "SameWorktree" && nodePublicationText(fn.Body) != "{\n\treturn current.Path == fresh.Repo.Path\n}" {
				r.Violations = append(r.Violations, "workspace result replaces metadata for another worktree: "+rel)
			}
		}
	}
	app := application(rel)
	if strings.HasPrefix(rel, "internal/feature/history/") {
		historyReadBoundary(r, rel, file)
		return
	}
	history := rel == "internal/app/history_read_result.go" || rel == "internal/app/history_requests.go"
	historyRange := rel == "internal/app/history_range.go"
	detail := rel == "internal/app/detail_read_result.go" || rel == "internal/app/detail_requests.go"
	domain := strings.HasPrefix(rel, "internal/detailread/") || rel == "internal/historyread/window.go"
	if !app && !domain {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "workspace result "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		alias := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		aliases[alias] = path
		payloadError := rel == "internal/detailread/payload.go" && (path == "io/fs" || path == "errors")
		if domain && (!payloadError && !slices.Contains([]string{"context", "fmt", "path", "slices", "maps", "time", "strings", "xggit/internal/gitread", "xggit/internal/graph"}, path) || alias == "." || alias == "_") {
			issue("domain imports authority or hidden dependency")
		}
	}
	// Read services may express a duration, but may not introduce timers,
	// callbacks or ambient clocks through the newly allowed time import.
	if domain {
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && aliases[id.Name] == "time" && sel.Sel.Name != "Second" {
					issue("domain time authority exceeds duration constant")
				}
			}
			return true
		})
	}
	h, d := "internal/app/history_read_result.go:", "internal/app/detail_read_result.go:"
	hr, dr := "internal/app/history_requests.go:", "internal/app/detail_requests.go:"
	owners := map[string][]string{
		"prepareHistoryRead":            {hr + "historyMode", h + "readRestoredHistory", h + "readRepositoryHistory"},
		"beginHistoryRead":              {h + "beginHistoryRead", "internal/app/external_pages.go:readExternalPage", hr + "historyMode", h + "readRestoredHistory", h + "readRepositoryHistory"},
		"readRestoredHistory":           {"internal/app/page_restore_read.go:restoreHistoryPage"},
		"readRepositoryHistory":         {"internal/app/repository_snapshot_read.go:publishRepositorySnapshotRead"},
		"publishCommandHistoryResult":   {h + "beginHistoryRead"},
		"installSnapshotHistoryResult":  {h + "beginHistoryRead"},
		"prepareHistoryInstallation":    {h + "publishCommandHistoryResult", h + "installSnapshotHistoryResult"},
		"installHistoryResult":          {h + "publishCommandHistoryResult", h + "installSnapshotHistoryResult"},
		"installHistoryRange":           {h + "installHistoryResult", "internal/app/history_location_execution.go:publishHistoryLocation"},
		"installPageMetadata":           {"internal/app/pages.go:refreshPage", "internal/app/history_location_execution.go:publishHistoryLocation"},
		"continueCommandHistoryResult":  {h + "publishCommandHistoryResult"},
		"continueSnapshotHistoryResult": {h + "installSnapshotHistoryResult"},
		"prepareDetailRead":             {"internal/app/external_pages.go:readExternalPage", dr + "readCommandDetail", d + "readRestoredDetail", dr + "readSnapshotHistoryDetail", d + "readFileSide"},
		"beginDetailRead":               {d + "beginDetailRead", "internal/app/external_pages.go:readExternalPage", dr + "readCommandDetail", d + "readRestoredDetail", dr + "readSnapshotHistoryDetail", d + "readFileSide"},
		"readRestoredDetail":            {"internal/app/page_restore_read.go:restoreDetailPage"},
		"readSnapshotHistoryDetail":     {hr + "continueSnapshotHistoryResult"},
		"readFileSide":                  {"internal/app/reading_transition.go:BeginTransition"},
		"publishCommandDetailResult":    {d + "beginDetailRead"},
		"installSnapshotDetailResult":   {d + "beginDetailRead"},
		"installDetailResult":           {d + "publishCommandDetailResult", d + "installSnapshotDetailResult"},
	}
	types := map[string][]string{
		"historyReadPlan": {"internal/app/external_pages.go:readExternalPage", h + "", hr + "history", hr + "historyMode", h + "prepareHistoryRead", h + "readRestoredHistory", h + "readRepositoryHistory", h + "beginHistoryRead", h + "sourceCurrent", h + "historyReadCurrent", h + "prepareHistoryInstallation", h + "publishCommandHistoryResult", h + "installSnapshotHistoryResult", h + "installHistoryResult", hr + "continueCommandHistoryResult", hr + "continueSnapshotHistoryResult", h + "discardHistoryRead", dr + "readSnapshotHistoryDetail"},
	}
	retired := []string{"publishPageBody", "pageBodyResult", "publishHistoryDetail", "publishDetailReading", "readingTransitionFailure", "loadDirectoryTree", "directoryFailure", "loadFiles", "publishReadingFile", "selectReadingFile", "readHistory", "readIndexedHistory", "selectionChanged", "selectCommit"}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		key := rel + ":"
		if fn != nil {
			key += fn.Name.Name
		}
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok != token.TYPE && (history || detail) {
			ast.Inspect(gen, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"historyReadPlan", "detailReadPlan", "historyReadResult", "detailReadResult"}, id.Name) {
					issue("global retains read lifetime or result authority")
				}
				return true
			})
		}
		calls := map[ast.Expr]bool{}
		selectors := map[*ast.Ident]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				calls[call.Fun] = true
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				selectors[sel.Sel] = true
			}
			return true
		})
		ast.Inspect(decl, func(n ast.Node) bool {
			if typ, ok := n.(*ast.TypeSpec); ok && (history || detail || domain) {
				ast.Inspect(typ.Type, func(n ast.Node) bool {
					switch n.(type) {
					case *ast.FuncType, *ast.InterfaceType, *ast.ChanType:
						issue("model hides callback, interface or channel authority")
					}
					return true
				})
			}
			var name string
			var expression ast.Expr
			switch x := n.(type) {
			case *ast.SelectorExpr:
				name, expression = x.Sel.Name, x
				if id, ok := x.X.(*ast.Ident); ok {
					if (history || detail) && aliases[id.Name] == "github.com/egoist/mygo/ui" && !slices.Contains([]string{"ListPosition", "Start", "Center"}, x.Sel.Name) {
						issue("result port retains native UI capability")
					}
					path := aliases[id.Name]
					if path == "xggit/internal/historyread" && x.Sel.Name == "ReadWindow" {
						issue("history reader escapes original worker")
					}
					if domain && (path == "io/fs" && name != "ErrNotExist" || path == "errors" && name != "Is") {
						issue("payload imports filesystem or unsupported error capability")
					}
					if path == "xggit/internal/detailread" {
						switch name {
						case "Files", "Tree":
							issue("detail listing escapes selection service")
						case "Select", "ReadFile":
							owner := "internal/filecontent/reader.go:Select"
							if name == "ReadFile" {
								owner = "internal/filecontent/cache.go:load"
							}
							if key != owner || !calls[x] {
								issue("detail reader escapes original worker")
							}
						}
					}
				}
			case *ast.Ident:
				if app && slices.Contains(retired, x.Name) {
					issue("retired generic body or detail chain returned")
				}
				if (history || detail || domain) && x.Name == "any" {
					issue("model hides untyped authority")
				}
				if allowed, ok := types[x.Name]; ok && !slices.Contains(allowed, key) {
					issue("plan leaks outside concrete owner")
				}
				if app && slices.Contains([]string{"detailReadPlan", "detailReadResult"}, x.Name) && !detail {
					issue("detail plan leaks outside concrete owner")
				}
				if !selectors[x] && !(fn != nil && fn.Name == x) {
					name, expression = x.Name, x
				}
			}
			if name == "commitFileSelection" && (key != "internal/app/file_selection_execution.go:BeginFile" || !calls[expression]) {
				issue("file publisher escapes original command")
			}
			if allowed, ok := owners[name]; ok && (!slices.Contains(allowed, key) || !calls[expression]) {
				issue("publisher or installer escapes concrete owner " + name)
			}
			return true
		})
		if fn != nil && rel == "internal/feature/detail/read.go" {
			checks := map[string][]string{
				"Load":    {"plan.MergeStats.Expand(ctx, repo, file.Comparison)", "plan.MergeCache.Complete(ctx, repo, file.Comparison, plan.MergeStats)", "!slices.Equal(full.Parents, selected.Parents)", "full.Shallow != selected.Shallow"},
				"Matches": {"plan.Kind == Tree && !treeMatches", "plan.Kind == Side && result.SelectedFile != plan.File", "target.SameHeadScopedTarget(base.Target)", "base.Target.Comparison.Old != repo.WorkingBase()", "base.Commit.OID != repo.Head", "result.Content.Repo != repo", "result.Content.Binding != binding", "result.Content.Revision != revision", "result.Content.Path != path"},
			}
			for _, guard := range checks[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					issue("detail request no longer checked: " + guard)
				}
			}
		}
		if fn != nil && rel == "internal/feature/body/selection.go" && fn.Name.Name == "CheckSelection" {
			body := nodePublicationText(fn.Body)
			for _, term := range []string{"g := v.live()", "!v.guard.Matches(g)", "!task || !validTask", "result.Selection.Dirs != nil && !validTree", "chosen.Path != v.path", "content.Repo != v.repo", "content.Binding != binding", "content.Revision != rev", "content.Path != path", "!v.ready || task"} {
				if !strings.Contains(body, term) {
					issue("file publication loses original target: " + term)
				}
			}
		}
		if fn != nil && fn.Name.Name == "commitFileSelection" {
			if rel != "internal/app/file_selection_execution.go" {
				issue("file publisher declared outside owner")
			}
			body := nodePublicationText(fn.Body)
			for _, term := range []string{"e == nil || cmdexec.ValueOf[body.Selection](e) == nil || a.commands.active != e", "task.Execution == e", "task.Slot == &p.fileJob", "task.Generation == p.fileJob.Seq", "a.taskBinding == e.Kernel.Binding", "cmdexec.ValueOf[body.Selection](e).CheckSelection(e.Kernel.Result.Target, e.Kernel.Binding, p.CurrentPath(), result, task != nil, valid, tree != nil && tree.Key() == treeKey(p))", "task.Kernel.Commit", "e.Kernel.Commit"} {
				if !strings.Contains(body, term) {
					issue("file publication loses original target: " + term)
				}
			}
		}
		if fn != nil {
			provider := ""
			if _, protected := owners[fn.Name.Name]; protected {
				provider = strings.TrimSuffix(d, ":")
				if strings.Contains(fn.Name.Name, "History") {
					provider = strings.TrimSuffix(h, ":")
				}
			}
			switch fn.Name.Name {
			case "history", "historyMode", "continueCommandHistoryResult", "continueSnapshotHistoryResult":
				provider = strings.TrimSuffix(hr, ":")
			case "readCommandDetail", "readSnapshotHistoryDetail":
				provider = strings.TrimSuffix(dr, ":")
			case "receivePageMetadata", "installReferences", "installPlaceholder":
				if application(rel) {
					provider = "internal/app/repository_session.go"
				}
			case "installPageMetadata":
				provider = "internal/app/page_values.go"
			}
			if provider != "" && rel != provider {
				issue("entry or publisher declared outside owner")
			}
			if domain {
				for _, field := range fn.Type.Params.List {
					switch field.Type.(type) {
					case *ast.FuncType, *ast.InterfaceType, *ast.ChanType:
						issue("domain accepts execution callback or hidden interface")
					}
				}
			}
		}
		if fn == nil || (!history && !detail && !historyRange && fn.Name.Name != "installPageMetadata" && !(rel == "internal/app/repository_session.go" && (fn.Name.Name == "installReferences" || fn.Name.Name == "receivePageMetadata" || fn.Name.Name == "installPlaceholder"))) {
			continue
		}
		if historyRange && slices.Contains([]string{"resolve", "historyRangeFor", "appliedHistoryRange"}, fn.Name.Name) {
			issue("retired history range adapter " + fn.Name.Name)
		}
		for _, field := range fn.Type.Params.List {
			switch field.Type.(type) {
			case *ast.FuncType, *ast.InterfaceType, *ast.ChanType:
				issue("port accepts callback, interface or channel authority")
			}
		}
		if signature, checked := map[string][]string{
			"publishCommandHistoryResult": {"*historyReadPlan", "historyReadResult"}, "installSnapshotHistoryResult": {"*historyReadPlan", "historyReadResult"},
			"installHistoryResult": {"*historyReadPlan", "historyInstallation"}, "prepareHistoryInstallation": {"*historyReadPlan", "historyReadResult"},
			"continueCommandHistoryResult": {"*historyReadPlan", "historyFollowup"}, "continueSnapshotHistoryResult": {"*historyReadPlan", "historyFollowup"},
			"publishCommandDetailResult": {"*detailReadPlan", "detailReadResult"}, "installSnapshotDetailResult": {"*detailReadPlan", "detailReadResult"}, "installDetailResult": {"*detailReadPlan", "detailReadResult"},
		}[fn.Name.Name]; checked {
			params := []string{}
			for _, field := range fn.Type.Params.List {
				for range max(1, len(field.Names)) {
					params = append(params, nodePublicationText(field.Type))
				}
			}
			if !slices.Equal(params, signature) {
				issue("publisher lost concrete data-only signature")
			}
		}
		body := nodePublicationText(fn.Body)
		guards := map[string][]string{
			"historyMode":                   {"execution == nil", "!history.CommandRead(lifecycleOf(execution) != nil, undoOf(execution) != nil)", "!a.taskOwnerAllowed(execution, a.commands.activeTask)", "missing_history_contract"},
			"beginHistoryRead":              {"!pages.ReadAuthority(plan.guard, plan.snapshot, plan.execution != nil, parent != nil)", "plan.resources", "cmdkernel.DiscardCanceledRead", "history.ContinueWindow(next, published, plan.installed, err)", "a.beginHistoryRead(&fill, plan.task)", "p.timeline.PrepareRead(plan.repo, plan.window.Request, opts)", "worker.Load(ctx)", "start.WorkerPlan(plan.window.Request.Query, p.historyIndex, len(plan.owner.refs))", "fill.window = plan.window.Expanded(next, windows != nil, plan.repo.Endpoint.Host != \"\", p.CommitID(), p.timeline.Selected().Revision())"},
			"sourceCurrent":                 {"readtarget.SameRepository(plan.page.repo, plan.repo)", "check := plan.window.SourceCheck()", "plan.page.timeline.AcceptsSource(check, plan.page.Kind(), plan.page.historyIndex, plan.page.repo, plan.owner.refs, plan.owner.worktrees)"},
			"prepareHistoryRead":            {"a.liveOpenPageGuard(s, p)", "p.restorePending()", "p.timeline.ReadFilters(origin, p.filterOwner(), p.queries)", "p.timeline.PrepareWindow(input, p.repo, s.refs, s.worktrees)", "window.StopDetail()"},
			"installHistoryRange":           {"history.InstalledFilter(q, scope)", "p.timeline, p.historyIndex = p.timeline.Installed(q, applied, started), index"},
			"installPlaceholder":            {`s.pages = workspacenav.Of(newPage(s.repo, "历史", pagekind.History))`},
			"receivePageMetadata":           {"fresh.SameWorktree(s.repo)", "s.repo = fresh.Repo", "s.installReferences(fresh)"},
			"installReferences":             {"s.refs, s.worktrees, s.stashes = fresh.Refs, fresh.Worktrees, fresh.Stashes"},
			"installPageMetadata":           {"s.receivePageMetadata(fresh)", "page.invalidateMembership()", "p.bindPageRepository(fresh.Repo)"},
			"historyReadCurrent":            {"plan.installed", "a.closing", "plan.sourceCurrent()", "plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p))", "p.primaryJob.Seq == plan.generation", "p.primary.Owns(plan.generation)", "a.commands.active == plan.execution", "a.commands.activeTask == plan.task", "a.taskBinding == plan.resources.binding"},
			"readRestoredHistory":           {"!a.pageRestoreContinuationCurrent(origin)", "plan.resources = origin.resources"},
			"readRepositoryHistory":         {"origin.generation != a.openJob.Seq", "a.taskBinding != origin.resources.binding", "s.pages.At(0) != p", "plan.snapshot = true"},
			"publishCommandHistoryResult":   {"!history.ValidResult(result.failure, result.data.Index, plan.repo, plan.window.Request.Query)", "publication.Effects(", "plan.window.FilterChange(publication.Failed,", "undoProjectionOf(e) == nil", "!a.historyReadCurrent(plan)", "plan.snapshot", "plan.task == nil", "plan.task.Kernel.Commit", "a.prepareUndoHistoryPublication", "a.persistUndoPublication"},
			"installSnapshotHistoryResult":  {"history.SnapshotResult(result.failure, result.data.Index, plan.repo, plan.window.Request.Query, plan.external != nil)", "history.InvalidSnapshot", "!a.historyReadCurrent(plan)", "!plan.snapshot", "plan.execution != nil", "plan.task != nil", "a.installHistoryResult"},
			"continueCommandHistoryResult":  {"plan.snapshot", "plan.execution == nil", "a.commands.active != plan.execution"},
			"continueSnapshotHistoryResult": {"plan.snapshot", "plan.execution == nil", "a.readSnapshotHistoryDetail"},
			"readCommandDetail":             {"e == nil", "lifecycleOf(e) == nil && selectionOf(e) == nil && undoOf(e) == nil", "a.commands.active != e", "missing_detail_contract"},
			"beginDetailRead":               {"!pages.ReadAuthority(plan.guard, plan.snapshot, plan.execution != nil, parent != nil)", "cmdkernel.DiscardCanceledRead", "result.ContinueMerge(published, pending)", "!plan.Read.CanBegin(plan.snapshot, plan.resources.binding != nil, plan.resources.err)", "detail.RetryHead(plan.external != nil, err,", "fill.job = &p.statsJob", "a.beginDetailRead(&fill, plan.task)", "mergeSelection = plan.execution.Kernel.Ctx", "input.Load(ctx, repo, reader, selected, mergeSelection)", "result.Verified(ctx, repo)"},
			"detailReadCurrent":             {"plan.installed", "a.closing", "readtarget.SameComparison(p.repo, plan.repo, plan.Comparison, plan.Scope)", "plan.guard.Matches(a.liveOpenPageGuard(plan.owner, p))", "plan.job.Seq == plan.generation", "fileBodyPoseKey(p) == plan.sourceKey", "p.timeline.Selected().Revision() == plan.selection", "p.detail.Next().Mode == plan.pendingMode", "plan.job != &p.detailJob || p.detail.Owns(plan.generation)", "return owned && ", "p.detail.Next().Side == plan.pendingSide", "a.commands.active == plan.execution", "a.commands.activeTask == plan.task", "direct || a.taskBinding == plan.resources.binding"},
			"readRestoredDetail":            {"!a.pageRestoreContinuationCurrent(origin)", "plan.resources = origin.resources"},
			"readSnapshotHistoryDetail":     {"!origin.sourceCurrent()", "!origin.snapshot", "!origin.installed", "origin.execution != nil", "origin.task != nil", "origin.page.primaryJob.Seq != origin.generation", "origin.guard.Matches(a.liveOpenPageGuard(origin.owner, origin.page))"},
			"publishCommandDetailResult":    {"!a.detailReadCurrent(plan)", "plan.snapshot", "!a.detailResultMatches(plan, result)", "plan.task.Kernel.Commit", "e.Kernel.Commit(guard"},
			"installSnapshotDetailResult":   {"!a.detailReadCurrent(plan)", "!plan.snapshot", "plan.execution != nil", "plan.task != nil", "!a.detailResultMatches(plan, result)"},
		}
		for _, required := range guards[fn.Name.Name] {
			if !strings.Contains(body, required) {
				issue("original owner/lifecycle guard missing " + fn.Name.Name + ":" + required)
			}
		}
		snapshot := slices.Contains([]string{"installSnapshotHistoryResult", "continueSnapshotHistoryResult", "installSnapshotDetailResult", "readRestoredHistory", "readRepositoryHistory", "readRestoredDetail", "readSnapshotHistoryDetail"}, fn.Name.Name)
		if snapshot {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains([]string{"ExecuteUICommand", "userOperation", "requestWorkspaceFocus", "rememberSearch", "rememberNavigator", "recent", "stepHistory", "historyMode", "history", "readCommandDetail"}, sel.Sel.Name) {
					issue("snapshot replays user action or recent/focus")
				}
				return true
			})
		}
	}
}

// The feature owns the Git worker, but only the two guarded application
// publication paths may install its result. Keep the frozen input, cache
// generation and dynamic reference checks at the functions that use them.
func historyReadBoundary(r *Report, rel string, file *ast.File) {
	checks := map[string][]string{
		"continuation.go:CommandRead":    {"return command || undo"},
		"publication.go:ValidResult":     {"err != nil || index.Matches(repo, q)"},
		"publication.go:SnapshotResult":  {"!ValidResult(err, index, repo, q)", "return InvalidSnapshot"},
		"publication.go:Effects":         {"HistoryWindowFact.Set(&fact.Before, current)", "HistoryWindowFact.Set(&fact.After, &next)", "feature.BodyFact.Of(&body)", "v.Configures()"},
		"dispatch.go:WorkerPlan":         {"v.HasLifecycle", "!v.Saved", "!v.External", "!v.Dirty", "q.MessageTraversal()", "v.More && !v.Replacing"},
		"window_dispatch.go:Passive":     {"w.Record, w.RecordPage, w.RecordUndo, w.Advance = false, false, false, false"},
		"window_dispatch.go:Expanded":    {"w.More, w.Continuing, w.ReplaceWindow = true, true, true", "w.Record, w.RecordPage, w.RecordUndo = false, false, false", "w.Request = ExpansionRequest(w.Request, shared, remote)", "w.Expansion, w.SelectedID, w.ExpansionSelection = next, selected, revision"},
		"window_dispatch.go:SourceCheck": {"Request: w.Request", "Requested: w.Requested", "More: w.More", "Expanding: w.Expansion != nil", "ObservedTips: w.ObservedTips"},
		"window_dispatch.go:Update":      {"More: w.More", "Replace: w.ReplaceWindow", "External: external", "Expansion: w.Expansion != nil", "Advance: w.Advance", "Continuing: w.Continuing", "Live: w.Live", "Saved: saved", "Record: w.Record"},
		"dispatch.go:ExpansionRequest":   {"!shared || remote || !r.Query.BranchTraversal()", "r.Previous = historyread.PreviousWindow{}"},
		"admission.go:AcceptsSource":     {"v.Request.Query.Tips", "v.More && !v.Expanding", "index != v.Request.Index", "slices.Equal(s.Tips(), tips)", "tips = v.ObservedTips", "s.RangeFor(v.Request.Query, &v.Requested, kind == pagekind.File)", "scope.Resolve(repo, refs, trees)", "scope.Dynamic()", "slices.Equal(sorted, current)"},
		"admission.go:PrepareWindow":     {"s.AppliedRange(file).Resolve(repo, refs, trees).Tips", "v.Queries.EditBase(s)", "req.Index = v.Index", "InstalledFilter(q, r.Requested)", "req.Query = q.Clone()"},
		"range.go:traversal":             {"scope.ReferenceMode", "scope.Included", "scope.Hidden"},
		"range.go:Resolve":               {"r.Dynamic()", "ReferenceTips(repo, refs, worktrees, r.mode, r.included, r.hidden)"},
		"read.go:PrepareRead":            {"v.Index.CanReuseSummaries(repo, v.Binding)", "v.Expansion == nil", "s.Previous()", "!v.Dirty", "req.CanStage(repo)"},
		"read.go:Load":                   {"v.progress.WithContext(ctx)", "v.expansion.Advance(ctx, v.repo, v.request)", "historyread.ReadWindow(ctx, v.repo, v.request)"},
		"read.go:Installed":              {"s.draft.Follow(started, s.query, q)", "s.WithQuery(q).WithAppliedFilter(&applied)"},
		"location.go:Read":               {"fresh.Identity() != r.Identity()", "scope.Refreshed(ctx, fresh)"},
	}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		key := strings.TrimPrefix(rel, "internal/feature/history/") + ":"
		if ok {
			key += fn.Name.Name
			for _, guard := range checks[key] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					r.Violations = append(r.Violations, "history read guard missing "+key+": "+guard)
				}
			}
		}
		ast.PreorderStack(d, nil, func(n ast.Node, stack []ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "ReadWindow" {
				return true
			}
			call, direct := stack[len(stack)-1].(*ast.CallExpr)
			if key != "read.go:Load" || !direct || call.Fun != sel {
				r.Violations = append(r.Violations, "history reader escapes original worker: "+rel)
			}
			return true
		})
	}
}
