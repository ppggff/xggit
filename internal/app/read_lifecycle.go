package app

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
	"xggit/internal/versionfiles"
)

// Applied content identity/counts only. Never retain code, matches or errors in
// the result cache, nor treat a ready model as a persistence/Undo payload.
type bodySummary struct {
	SourceRevision string `json:"sourceRevision,omitempty"`
	SourcePath     string `json:"sourcePath,omitempty"`
	Kind           string `json:"kind"`
	Status         string `json:"status"`
	Revision       string `json:"revision,omitempty"`
	Path           string `json:"path,omitempty"`
	Count          int    `json:"count,omitempty"`
	Bytes          int    `json:"bytes,omitempty"`
}

var bodyFact = cmdkernel.NewFact[bodySummary](340, "body")

// A bounded publication summary, never a payload, saved command or Undo state.
type lifecycleSummary struct {
	Operation  string `json:"operation"`
	Phase      string `json:"phase"`
	Location   string `json:"location,omitempty"`
	SourceID   string `json:"sourceId,omitempty"`
	Repository string `json:"repository,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	PageID     string `json:"pageId,omitempty"`
	PageKind   string `json:"pageKind,omitempty"`
	Head       string `json:"head,omitempty"`
	Revision   string `json:"revision,omitempty"`
	Path       string `json:"path,omitempty"`
	References int    `json:"referenceCount"`
	Worktrees  int    `json:"worktreeCount"`
	Stashes    int    `json:"stashCount"`
}

var lifecycleFact = cmdkernel.NewFact[lifecycleSummary](350, "lifecycle")

// Repository discovery owns the application's open collection. Reads in an
// already known source retain the stricter repository/page root owner.
type readLifecycleIntent struct {
	artifact                            *artifactSource
	sshOpen                             *sshOpening
	inputs                              *historyInputIntent
	message                             *auxiliaryIntent
	catalogSource                       *catalogSourceIntent
	catalogReload                       *catalogReloadIntent
	catalogWrite                        *catalogWriteIntent
	catalogActivation                   *catalogActivationIntent
	versionFilesLoad                    *versionFilesLoadIntent
	fixedFile                           *fixedFileNavigationIntent
	recentPage                          *navVisit
	startFocus                          navigationFocus
	commentLocation                     *commentLocationIntent
	cliShow                             *cliShowAdmission
	id, location                        string
	route, sideKey                      string
	args                                cmdexec.Args
	record                              *searchRecord
	referenceScope                      *referenceScopeIntent
	reading                             *readingTransitionIntent
	result                              *resultSelectionIntent
	presentation                        *presentationSummary
	diff                                *diffReadingIntent
	focusRequest                        *workspaceFocusIntent
	load                                *historyLoadIntent
	fold                                *historyFoldIntent
	swap                                *readingConfigurationSummary
	inspected                           gitread.Commit
	activate                            bool
	fence                               readingFence
	focusLocate, focusWork, focusRecent uint64
	application                         bool
	owner                               *session
	origin                              *page
	focus                               *page
	guard                               cmdkernel.Guard
	originGuard                         cmdkernel.Guard
	binding                             *gitread.Binding
	state                               lifecycleSummary
}

func lifecycleOf(e *cmdexec.Execution) *readLifecycleIntent {
	return cmdexec.ValueOf[readLifecycleIntent](e)
}

func readLifecycleCommand(id string) bool {
	if catalogWriteCommand(id) || catalogSourceCommand(id) {
		return true
	}
	if id == "history.fold" {
		return true
	}
	if readingPresentationCommand(id) {
		return true
	}
	if pageCreationCommand(id) {
		return true
	}
	switch id {
	case "repo.open", "repo.ssh.open", "catalog.activate", "page.refresh", "page.query.retry", "navigation.recent.open", "navigation.files.activate", "navigation.files.load", "worktree.activate", "history.main", "navigation.back", "navigation.forward", "history.order", "history.condition.remove", "comparison.configure", "comparison.swap", "comparison.inspect", "history.load", "history.filter.add", "history.filters.clear", "search.select", "search.navigate", "history.scope", "detail.mode", "file.side", "blame.select", "blame.move", "file.history.configure", "file.load":
		return true
	}
	return false
}

func (a *App) resolveReadLifecycle(id string, args cmdexec.Args) (*readLifecycleIntent, error) {
	if !readLifecycleCommand(id) && id != "history.search" {
		return nil, fmt.Errorf("missing formal reading resolver: %s", id)
	}
	if id == "repo.open" || id == "repo.ssh.open" {
		if err := a.validateRepositoryOpen(id, args); err != nil {
			return nil, err
		}
	}
	if catalogSourceCommand(id) {
		return a.resolveCatalogSourceLifecycle(id, args)
	}
	if catalogWriteCommand(id) {
		return a.resolveCatalogWrite(id, args)
	}
	if id == "catalog.activate" {
		return a.resolveCatalogActivation(args)
	}
	if id == "ui.show" {
		return a.resolveCLIShow(args)
	}
	if id == "todo.item.open" {
		return a.resolveTodoItemOpen(args)
	}
	if id == "navigation.files.load" {
		return a.resolveVersionFilesLoad(args)
	}
	if id == "navigation.files.activate" {
		return a.resolveVersionFileActivation(args)
	}
	var recent *navVisit
	if id == "navigation.recent.open" {
		s, _, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
		if err != nil {
			return nil, err
		}
		target, err := a.recentPageVisit(s, args.Target)
		if err != nil {
			return nil, err
		}
		if target.TargetVersion == 0 && target.PageKind.Traits().ByPath {
			return a.resolveFixedFileNavigation(id, args, target, s)
		}
		recent = &target
	}
	if id == "editor.configure" && args.Scope == "page" && args.Page == "" {
		return nil, fmt.Errorf("本页显示设置需要明确页面 ID")
	}
	v := &readLifecycleIntent{id: id, location: args.Path, route: id, args: args, recentPage: recent, startFocus: a.navigationFocus()}
	v.application = id == "repo.open" || id == "repo.ssh.open" || id == "catalog.activate" || globalReadingPresentation(id, args)
	if (resultSelectionCommand(id) || readingPresentationCommand(id) || id == "file.history.configure" || id == "file.load" || id == "history.fold") && a.workspaceModalOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if !v.application {
		s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
		if err != nil {
			return nil, err
		}
		focus := s.current()
		actor := p
		visible := false
		for _, candidate := range s.pages.All() {
			visible = visible || candidate == p
		}
		if !visible {
			return nil, fmt.Errorf("目标仓库或页面已关闭，请重新选择")
		}
		if s.unavailable != nil && id != "page.refresh" {
			return nil, fmt.Errorf("仓库暂不可用，请重试")
		}
		if id == "page.query.retry" {
			if hasHistory(p) && p.historyFilter().reading {
				return nil, historyReadNotReady()
			}
			if reason := retryQueryDisabled(p); reason != "" {
				return nil, fmt.Errorf("%s", reason)
			}
		}
		v.owner, v.origin, v.location = s, p, p.repo.Location()
		if id == "comparison.inspect" {
			if !a.foregroundPage(s, p) || a.workspaceModalOpen() {
				return nil, fmt.Errorf("比较需要在当前页面查看")
			}
			v.inspected, err = prepareComparisonInspection(p, args.Target)
			if err != nil {
				return nil, err
			}
		}
		if id == "worktree.activate" {
			if err := validateWorktreeActivation(s, p, args); err != nil {
				return nil, err
			}
		}
		if id == "history.load" {
			v.load, err = prepareHistoryLoad(p, args)
			if err != nil {
				return nil, err
			}
		}
		if id == "history.fold" {
			v.fold, err = prepareHistoryFold(p, args)
			if err != nil {
				return nil, err
			}
		}
		if err := validateReadingConfiguration(id, args, s, p); err != nil {
			return nil, err
		}
		if id == "comparison.swap" {
			value := readingConfiguration(p)
			v.swap = &value
		}
		v.inputs, err = prepareHistoryInputs(id, args, p)
		if err != nil {
			return nil, err
		}
		if v.inputs != nil && id == "history.search" && v.inputs.after.Kind == "版本代码" && p.kind != pagekind.Search {
			v.route = "code.search"
			v.args.Query, v.args.Regexp = cmdexec.Text(v.inputs.after.Text), cmdexec.Bool(v.inputs.after.Regexp)
			v.args, v.record, err = a.preparePageCreation(v.route, v.args, s, p)
			if err != nil {
				return nil, err
			}
		}
		v.referenceScope, err = prepareReferenceScope(id, args, s, p)
		if err != nil {
			return nil, err
		}
		v.reading, err = prepareReadingTransition(id, args, p)
		if err != nil {
			return nil, err
		}
		v.result, err = prepareResultSelection(id, args, s, p)
		if err != nil {
			return nil, err
		}
		if err := validateFileReadingOptions(id, args, p); err != nil {
			return nil, err
		}
		v.originGuard = a.historyOwnerGuard(s, p)
		v.focus = focus
		v.activate = a.current() == s && (args.Page == "" || focus == actor)
		if pageCreationCommand(id) {
			v.args, v.record, err = a.preparePageCreation(id, args, s, p)
			if err != nil {
				return nil, err
			}
		}
		if id == "artifact.open" {
			v.artifact, err = prepareArtifactSource(p, v.args.Target)
			if err != nil {
				return nil, err
			}
		}
		if id == "search.open" && p.kind != pagekind.Search {
			v.message, err = a.resolveMessageOpen(cmdexec.Args{Repository: a.repositoryCommandKey(s), Page: p.id, Target: p.graph.Rows[p.row].Commit.OID})
			if err != nil {
				return nil, err
			}
		}
		restore := p.restorePending()
		if restore {
			v.location = p.restoreLocation()
		}
		if s.unavailable != nil || restore && p.restoreLocation() != p.repo.Location() {
			// A saved cross-worktree page still has its placeholder repo until
			// discovery succeeds. Coordinate that requested source explicitly.
			v.application = true
		} else {
			v.guard = a.historyOwnerGuard(s, p)
		}
		if id == "worktree.activate" || id == "navigation.back" || id == "navigation.forward" || v.record != nil && v.record.Worktree != p.repo.Path {
			v.application, v.guard = true, cmdkernel.Guard{}
		}
		if id == "comment.locate" {
			v.commentLocation, err = a.prepareCommentLocation(s, p, v.args.Target)
			if err != nil {
				return nil, err
			}
			target := v.commentLocation.page
			v.guard, v.location = a.liveOpenPageGuard(s, target), target.repo.Location()
		}
	}
	if v.origin != nil {
		v.origin.captureBodyComponentPose()
	}
	if id == "ui.focus" {
		var err error
		v.focusRequest, err = a.prepareWorkspaceFocus(v)
		if err != nil {
			return nil, err
		}
		v.presentation = &v.focusRequest.after
	} else if diffReadingCommand(id) {
		var err error
		v.diff, err = a.prepareDiffReading(id, args, v.origin)
		if err != nil {
			return nil, err
		}
		v.presentation = &v.diff.after
	} else if readingPresentationCommand(id) {
		_, after, _, _, err := a.readingPresentationPlan(id, args, v.origin)
		if err != nil {
			return nil, err
		}
		v.presentation = &after
	}
	if a.win == nil && a.uiPost == nil && id != "history.main" && v.presentation == nil && v.fold == nil && (v.result == nil || v.result.needsContext(v.origin)) {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if source := lifecycleCommentHandoffPage(v); source != nil {
		if err := a.handoffCollaborationInput(v.owner, source); err != nil {
			return nil, err
		}
	}
	v.state = lifecycleSummary{Operation: id, Phase: "requested", Location: v.location}
	return v, nil
}

func (a *App) newReadLifecycleExecution(result cmdexec.Result, v *readLifecycleIntent) (*cmdexec.Execution, error) {
	target := cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{lifecycleFact.Of(&v.state), presentationFact.Of(v.presentation)}}
	if v.artifact != nil {
		target.Revision = v.artifact.comparison.New
	}
	if v.message != nil {
		feature.PanelFact.Set(&target, feature.PanelFact.In(v.message.after))
		target.Revision = v.message.after.Revision
	}
	if source := v.catalogSource; source != nil {
		target = catalogClosureTarget(source.before, source.base, source.id, "prepared")
		lifecycleFact.Set(&target, &v.state)
	}
	if w := v.catalogWrite; w != nil {
		target = catalogWriteTarget(w.before, w.ref, w, "prepared")
		lifecycleFact.Set(&target, &v.state)
	}
	if v.versionFilesLoad != nil {
		versionFilesFact.Set(&target, &v.versionFilesLoad.before)
	}
	if v.fixedFile != nil {
		target.Revision, target.Path = v.fixedFile.target.Target, v.fixedFile.target.Path
		versionFilesFact.Set(&target, v.fixedFile.picker)
	}
	if v.fold != nil {
		value := historyGraphSummary(v.origin)
		graphFact.Set(&target, &value)
		target.Revision = v.args.Target
	}
	if v.load != nil {
		value := v.load.window
		historyWindowFact.Set(&target, &value)
	}
	if v.swap != nil {
		value := *v.swap
		configurationFact.Set(&target, &value)
	}
	if v.reading != nil {
		value := v.reading.target()
		readingFact.Set(&target, &value)
	}
	if v.result != nil {
		value := v.result.after
		resultSelectionFact.Set(&target, &value)
	}
	if v.referenceScope != nil {
		target.Reference = v.referenceScope.target
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: target, Guard: v.guard, Binding: v.binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() {
		if source := v.catalogSource; source != nil {
			source.store, source.binding = nil, nil
			source.before = repocatalog.Catalog{}
			source.args = cmdexec.Args{}
			for _, owner := range source.owners {
				owner.owner, owner.active, owner.unavailable = nil, nil, nil
				owner.pages, owner.workPages, owner.fences = nil, nil, nil
			}
			source.owners = nil
			source.foreground, source.origin, source.owner, source.page = nil, nil, nil, nil
			source.installation = nil
			v.catalogSource = nil
		}
		if reading := v.catalogReload; reading != nil {
			for _, target := range reading.targets {
				target.owner, target.page, target.tasks = nil, nil, nil
			}
			reading.store, reading.targets = nil, nil
			v.catalogReload = nil
		}
		if w := v.catalogWrite; w != nil {
			w.store, w.validationBinding = nil, nil
			w.foreground, w.origin = nil, nil
			w.before, w.next = repocatalog.Catalog{}, repocatalog.Catalog{}
			w.args = cmdexec.Args{}
			for _, target := range w.reloads {
				target.owner, target.page = nil, nil
				target.tasks = nil
			}
			w.reloads = nil
			v.catalogWrite = nil
		}
		if c := v.catalogActivation; c != nil {
			c.store, c.owner, c.foreground, c.page, c.origin, c.saved = nil, nil, nil, nil, nil, nil
			c.placeholder, c.placeholderSnapshot = nil, nil
			v.catalogActivation = nil
		}
		if v.reading != nil {
			v.reading.clearPending(v.origin)
		}
		if v.result != nil {
			v.result.rows = nil
		}
		v.artifact = nil
		v.message = nil
		v.commentLocation = nil
		v.owner, v.origin, v.focus, v.binding, v.record, v.referenceScope = nil, nil, nil, nil, nil, nil
		v.load, v.swap, v.fold, v.diff, v.focusRequest, v.inputs = nil, nil, nil, nil, nil, nil
		if p := v.versionFilesLoad; p != nil {
			p.owner = nil
			p.origin = nil
			p.initial = versionfiles.State{}
			v.versionFilesLoad = nil
		}
		if f := v.fixedFile; f != nil {
			f.owner = nil
			f.origin = nil
			f.picker = nil
			f.cached = nil
			v.fixedFile = nil
		}
	}
	return e, nil
}

func (a *App) applyReadLifecycle(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	if v == nil {
		return fmt.Errorf("missing formal reading execution contract")
	}
	if v.catalogSource != nil {
		return a.applyCatalogSource(e)
	}
	args := v.args
	if catalogSourceCommand(v.id) {
		return fmt.Errorf("缺少正式仓库来源合同")
	}
	if v.catalogWrite != nil {
		return a.applyCatalogWrite(e)
	}
	if catalogWriteCommand(v.id) {
		return fmt.Errorf("缺少正式仓库保存合同")
	}
	if v.catalogActivation != nil {
		return a.applyCatalogActivation(e)
	}
	if v.id == "catalog.activate" {
		return fmt.Errorf("缺少正式仓库激活合同")
	}
	if v.versionFilesLoad != nil {
		return a.applyVersionFilesLoad(e)
	}
	if v.fixedFile != nil {
		return a.applyFixedFileNavigation(e)
	}
	if v.presentation != nil {
		return a.applyReadingPresentation(e, v)
	}
	if v.id == "file.history.configure" || v.id == "file.load" {
		return a.applyFileReadingOptions(v)
	}
	if v.fold != nil {
		return a.applyHistoryFold(v)
	}
	if v.focus != nil {
		v.fence = a.readingFence(v.owner, v.focus)
		v.focusLocate, v.focusWork, v.focusRecent = v.owner.locateJob.Seq, v.owner.workJob.Seq, v.owner.recentJob.Seq
	}
	if v.sideKey != "" {
		if err := a.applyPageSidebarCursor(e); err != nil {
			return err
		}
	}
	if v.inputs != nil {
		return a.applyHistoryInputs(e)
	}
	if v.message != nil {
		if v.route != "search.open" || v.origin == nil || v.origin.kind == pagekind.Search {
			return fmt.Errorf("消息准备目标无效")
		}
		if v.message.messageRead != nil {
			return a.loadMessageIntent(e, v.message)
		}
		if err := a.publishAuxiliary(e, v.message); err != nil {
			return err
		}
		return a.coordinatePanelClose(e, "commands")
	}
	if pageCreationCommand(v.route) {
		return a.applyPageCreation(v)
	}
	if v.referenceScope != nil {
		return a.applyReferenceScope(v)
	}
	if v.reading != nil {
		return a.applyReadingTransition(v)
	}
	if v.result != nil {
		return a.applyResultSelection(v)
	}
	switch v.route {
	case "repo.open":
		if v.location == "" {
			a.choose(e)
		} else {
			if err := a.finishRepositoryBrowserSelection(e, v.route, v.args); err != nil {
				return err
			}
			a.openConfigured(e, v.location, nil)
		}
	case "repo.ssh.open":
		cfg, location, err := sshAddress(v.args).Resolve()
		if err != nil {
			return err
		}
		if err := a.finishRepositoryBrowserSelection(e, v.route, v.args); err != nil {
			return err
		}
		a.openConfigured(e, location, &cfg)
	case "comparison.inspect":
		return a.applyComparisonInspection(e)
	case "history.order", "history.condition.remove", "comparison.configure", "comparison.swap":
		return a.applyReadingConfiguration(v)
	case "history.load":
		return a.applyHistoryLoad(v)
	case "search.navigate":
		delta := 1
		if args.Direction == "previous" {
			delta = -1
		}
		return a.stepHistory(e, v.owner, v.origin, delta)
	case "navigation.back":
		return a.stepVisit(e, v.owner, -1)
	case "navigation.forward":
		return a.stepVisit(e, v.owner, 1)
	case "worktree.activate":
		a.switchWorktree(v.owner, v.args.Path, v.activate)
	case "history.main":
		cancelResultOpen(v.owner)
		a.openJob.Stop()
		v.owner.locateJob.Stop()
		v.owner.workJob.Stop()
		a.activateLifecyclePage(v.owner, v.owner.pages.At(0))
	case "page.refresh":
		a.refreshPage(e, v.owner, v.origin)
	case "page.query.retry":
		return a.retryQuery(v.owner, v.origin)
	case "navigation.recent.open":
		a.openRecentPage(e, v.owner, *v.recentPage)
	default:
		return fmt.Errorf("missing formal reading execution contract: %s", v.route)
	}
	return nil
}

// Each actual job is resolved again on the owner thread. Cached worktree pages
// are intentionally excluded by commandJobRefs. Foreground selection is not an
// ownership check: background reads can finish without taking focus.
func (a *App) readLifecycleGuard(e *cmdexec.Execution, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	v := lifecycleOf(e)
	if v != nil && v.catalogSource != nil {
		source := v.catalogSource
		if !source.installed {
			return a.catalogSourceTaskGuard(source, j, generation)
		}
		if a.catalogSourceValid(source) != nil {
			return invalidLifecycleGuard()
		}
	}
	if v != nil && v.catalogWrite != nil {
		w := v.catalogWrite
		if !w.saved {
			return a.catalogWriteTaskGuard(w, j, generation)
		}
		if a.catalogWriteValid(w) != nil {
			return invalidLifecycleGuard()
		}
	}
	if v != nil && v.catalogReload != nil {
		reading := v.catalogReload
		target := catalogReloadTaskTarget(reading, j)
		if !a.catalogReloadTargetValid(reading, target) || j == &target.owner.workJob && generation != target.generation {
			return invalidLifecycleGuard()
		}
	}
	if v != nil && v.catalogActivation != nil && !a.catalogActivationValid(v.catalogActivation) {
		return invalidLifecycleGuard()
	}
	if v != nil && v.versionFilesLoad != nil {
		return a.versionFilesLoadGuard(v.versionFilesLoad, generation)
	}
	if v != nil && v.fixedFile != nil && !v.fixedFile.published {
		if !a.fixedFileFence(v.fixedFile) {
			return invalidLifecycleGuard()
		}
		if v.fixedFile.owner != nil && j == &v.fixedFile.owner.recentJob {
			return a.fixedFileReadGuard(v.fixedFile, generation)
		}
	}
	if v == nil || a.closing || v.reading != nil && !v.reading.matches(v.origin) || v.result != nil && !v.result.matches(v.origin) {
		return invalidLifecycleGuard()
	}
	var ref commandJobRef
	found := false
	for _, candidate := range a.commandJobRefs() {
		if candidate.job == j {
			ref, found = candidate, true
			break
		}
	}
	if !found {
		return invalidLifecycleGuard()
	}
	if v.recentPage != nil && ref.name == "recent-page" && a.navigationFocus() != v.startFocus {
		return invalidLifecycleGuard()
	}
	if ref.owner == nil && !v.application || ref.name == "recent-page" {
		ref.owner, ref.page = v.owner, v.origin
	}
	g := cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "lifecycle-job", Generation: generation}}}
	if ref.owner != nil {
		s, p := ref.owner, ref.page
		if p == nil {
			p = s.current()
		}
		if p == nil {
			return invalidLifecycleGuard()
		}
		live := a.liveOpenPageGuard(s, p)
		if live.SourceEpoch == 0 {
			return invalidLifecycleGuard()
		}
		if ref.page == nil {
			live.Owner = cmdkernel.Owner{RepoIdentity: s.repo.Identity(), Worktree: s.repo.Path}
			live.PageIncarnation = 0
			if source, ok := a.catalogLookup(s.repo.Location()); ok {
				live.Owner.SourceID = source.SourceID
			}
		}
		if !v.application {
			root := v.guard
			if live.Owner.SourceID != root.Owner.SourceID || live.Owner.RepoIdentity != root.Owner.RepoIdentity || live.Owner.Worktree != root.Owner.Worktree || live.SourceEpoch != root.SourceEpoch {
				return invalidLifecycleGuard()
			}
			g.Owner, g.SourceEpoch = live.Owner, live.SourceEpoch
			if ref.page != nil {
				g.PageIncarnation = live.PageIncarnation
			} else {
				g.Owner.PageID = ""
			}
		} else {
			// This is an application publication into a discovered source, not
			// permission to rebind a known-source kernel task to another source.
			g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "source:" + fmt.Sprint(live.Owner.SourceID, live.Owner.RepoIdentity, live.Owner.Worktree), Generation: live.SourceEpoch})
			if ref.page != nil {
				g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "page:" + live.Owner.PageID, Generation: live.PageIncarnation})
			}
		}
		if ref.page != nil {
			// A staged history window owns its query, not the revision of the
			// displayed file. The first detail can arrive before the next batch.
			// Keep the source revision fence for restores, search, blame and tags.
			target := "page-target:" + string(p.kind) + ":" + p.sourceRev
			if ref.name == "history" && j.Operation == "load-history" && hasHistory(p) {
				target = "history-target:" + string(p.kind) + ":" + p.query.Path
			}
			g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: target})
			if ref.name != "history" {
				g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: fmt.Sprint("content:", p.currentPath, p.Comparison, p.mode, p.Side, p.parent)})
			}
		}
	}
	if v.catalogActivation != nil && v.catalogActivation.page != nil && ref.page != nil {
		p := v.catalogActivation.page
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "catalog-reading-choice", Generation: p.selected.revision}, cmdkernel.RequestFence{Lane: "catalog-reading-query:" + cmdkernel.Key(p.query)})
	}
	if v.catalogReload != nil && ref.page != nil {
		p := ref.page
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "catalog-reload-choice", Generation: p.selected.revision}, cmdkernel.RequestFence{Lane: "catalog-reload-query:" + cmdkernel.Key(p.query)})
	}
	return g
}

func invalidLifecycleGuard() cmdkernel.Guard {
	return cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "unavailable"}}
}

func (a *App) liveOpenPageGuard(s *session, p *page) cmdkernel.Guard {
	for _, candidate := range a.sessions.All() {
		if candidate == s {
			for _, q := range s.pages.All() {
				if q == p {
					return a.historyOwnerGuard(s, p)
				}
			}
		}
	}
	return cmdkernel.Guard{}
}

func (a *App) lifecycleValue(s *session, p *page, r *gitread.Repo, phase string) lifecycleSummary {
	v := lifecycleSummary{Phase: phase}
	if r != nil {
		v.Location, v.Repository, v.Worktree, v.Head = r.Location(), r.Identity(), r.Path, r.Head
		if ref, ok := a.catalogLookup(r.Location()); ok {
			v.SourceID = ref.SourceID
		}
	}
	if s != nil {
		v.References, v.Worktrees, v.Stashes = len(s.refs), len(s.worktrees), len(s.stashes)
	}
	if p != nil {
		v.PageID, v.PageKind = p.id, string(p.kind)
		v.Revision, v.Path = p.sourceRev, p.currentPath
		if p.relatedOrigin != "" && phase == "created" {
			v.Revision = p.relatedOrigin
			v.References = len(p.included)
		}
		if v.Revision == "" {
			v.Revision = p.Comparison.New
		}
		if v.Path == "" {
			v.Path = p.query.Path
		}
		if p.kind == pagekind.Working {
			v.Revision = "WORKTREE"
		}
	}
	return v
}

// Only the model swap belongs in apply. Callers prepare values and keep disk
// writes, cancellation and required follow-on registration outside the commit.
func (a *App) publishReadLifecycle(e *cmdexec.Execution, kind string, before, after lifecycleSummary, apply func(), config ...readingConfigurationSummary) bool {
	b := cmdkernel.Target{Facts: cmdkernel.Facts{lifecycleFact.Of(&before)}}
	z := cmdkernel.Target{Facts: cmdkernel.Facts{lifecycleFact.Of(&after)}}
	if len(config) == 2 {
		configurationFact.Set(&b, &config[0])
		configurationFact.Set(&z, &config[1])
	}
	return a.publishReadModel(e, kind, b, z, apply)
}

func (a *App) publishReadModel(e *cmdexec.Execution, kind string, b, z cmdkernel.Target, apply func()) bool {
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil && undoOf(e) == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		a.error = "阅读发布缺少原执行合同"
		if e != nil && e.Kernel != nil {
			e.Fail("missing_read_contract", a.error)
		}
		return false
	}
	g := e.Kernel.Guard
	if lifecycleOf(e) != nil {
		g = lifecycleOf(e).guard
	}
	task := a.commands.activeTask
	if task != nil {
		g = task.Kernel.Guard
	}
	b.Owner, z.Owner = g.Owner, g.Owner
	if lifecycleFact.In(b) != nil {
		lifecycleFact.In(b).Operation = e.Result.CommandID
	}
	if lifecycleFact.In(z) != nil {
		lifecycleFact.In(z).Operation = e.Result.CommandID
	}
	commit := func() cmdkernel.StateToken {
		apply()
		if lifecycleFact.In(z) != nil && lifecycleOf(e) != nil {
			lifecycleOf(e).state = *lifecycleFact.In(z)
		}
		return a.uiStateToken()
	}
	var err error
	if task != nil {
		err = task.Kernel.Commit(g, []cmdkernel.Effect{{Kind: kind, Before: b, After: z}}, commit)
	} else {
		err = e.Kernel.Commit(g, []cmdkernel.Effect{{Kind: kind, Before: b, After: z}}, commit)
	}
	if err != nil {
		e.Fail("publication_failed", err.Error())
		return false
	}
	return true
}

func (a *App) activateLifecyclePage(s *session, p *page) {
	origin := s.current()
	plan, err := a.preparePageOpen(s, origin, pageOpenPlan{destination: p, activate: true})
	if err != nil {
		if e := a.commands.active; e != nil && e.Kernel != nil && e.Kernel.Result.Error == nil {
			e.Fail("invalid_target", err.Error())
		}
		return
	}
	before, after := a.lifecycleValue(s, origin, origin.repo, "reading"), a.lifecycleValue(s, p, p.repo, "activated")
	if a.publishReadLifecycle(a.commands.active, "page.activated", before, after, plan.install) {
		if p.restoreParked() && (a.win != nil || a.uiPost != nil) {
			a.readRestoredPage(s, p)
		}
	}
}

func validateWorktreeActivation(s *session, p *page, args cmdexec.Args) error {
	if p.restoreUnfinished() {
		return fmt.Errorf("请等待页面恢复完成")
	}
	for _, w := range s.worktrees {
		if w.Path == args.Path {
			return nil
		}
	}
	return fmt.Errorf("工作区已不存在：%s", args.Path)
}
