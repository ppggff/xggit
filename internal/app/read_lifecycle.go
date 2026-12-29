package app

// Cross-feature coordination. Preserve a single reading execution, guard, task lineage and
// publication across features.

import (
	"fmt"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/history"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/export"
	"xggit/internal/feature/search"
	"xggit/internal/feature/versions"
	"xggit/internal/gitread"
)

type bodySummary = feature.BodySummary

// Repository discovery owns the application's open collection. Reads in an
// already known source retain the stricter repository/page root owner.
type readLifecycleIntent struct {
	display           *displayChange
	pageAction        pages.Step
	artifact          *export.Artifact
	sshOpen           *sshOpening
	inputs            *historyInputIntent
	message           *auxiliaryIntent
	catalogSource     *catalogSourceIntent
	catalogReload     *catalogReloadIntent
	catalogWrite      *catalogWriteIntent
	catalogActivation *catalogActivationIntent
	fixedFile         *fixedFileNavigationIntent
	recentPage        *navVisit
	startFocus        navigationFocus
	commentLocation   *commentLocationIntent
	cliShow           *cli.ShowTicket
	id, location      string
	route, sideKey    string
	operation         readOperation
	inline            bool
	historyPlan       history.Plan
	noteTarget        string
	newTodo           bool
	record            *search.Record
	referenceScope    *referenceScopeIntent
	reading           *readingTransitionIntent
	presentation      *feature.PresentationSummary
	load              *historyLoadIntent
	fold              *historyFoldIntent
	activate          bool
	fence             readingFence
	focusJobs         pages.FocusJobs
	application       bool
	owner             *session
	origin            *page
	focus             *page
	guard             cmdkernel.Guard
	originGuard       cmdkernel.Guard
	binding           *gitread.Binding
	state             feature.LifecycleSummary
}

func lifecycleOf(e *cmdexec.Execution) *readLifecycleIntent {
	return cmdexec.ValueOf[readLifecycleIntent](e)
}

func (a *App) beginReadLifecycle(v *readLifecycleIntent) (feature.Start, error) {
	var facts pages.RequestFacts
	if v.artifact != nil {
		facts.Artifact = v.artifact.Comparison.New
	}
	if v.message != nil {
		facts.Message = &v.message.after
	}
	if source := v.catalogSource; source != nil {
		target := source.change.Target()
		facts.Source = &target
	}
	if w := v.catalogWrite; w != nil {
		target := w.saving.Target()
		facts.Write = &target
	}
	target := facts.Target(v.guard.Owner, &v.state, v.presentation)
	if file := v.fixedFile; file != nil {
		versions.SetReadingTarget(&target, file.target.Target, file.target.Path, file.chosen)
	}
	var graph *history.GraphSummary
	if v.fold != nil {
		value := v.origin.timeline.GraphSummary()
		graph = &value
	}
	history.SetReadingTarget(&target, graph, v.historyPlan.Target, v.load, v.referenceScope)
	return feature.Start{Target: target, Guard: v.guard, Binding: v.binding, Release: func() {
		if source := v.catalogSource; source != nil {
			source.change, source.binding = nil, nil
			for _, owner := range source.owners {
				owner.owner, owner.active, owner.unavailable = nil, nil, unavailableSession{}
				owner.pages, owner.workPages, owner.fences = nil, nil, nil
			}
			source.owners = nil
			source.foreground, source.owner, source.page = nil, nil, nil
			v.catalogSource = nil
		}
		if reading := v.catalogReload; reading != nil {
			for _, target := range reading.targets {
				target.owner, target.page, target.tasks = nil, nil, nil
			}
			reading.route, reading.targets = catalog.Route{}, nil
			v.catalogReload = nil
		}
		if w := v.catalogWrite; w != nil {
			w.saving, w.validationBinding = nil, nil
			w.foreground, w.origin = nil, nil
			for _, target := range w.reloads {
				target.owner, target.page = nil, nil
				target.tasks = nil
			}
			w.reloads = nil
			v.catalogWrite = nil
		}
		if c := v.catalogActivation; c != nil {
			c.source, c.owner, c.foreground, c.page, c.origin, c.saved = nil, nil, nil, nil, nil, nil
			c.placeholder, c.placeholderSnapshot = nil, unavailableSession{}
			v.catalogActivation = nil
		}

		v.pageAction = pages.Step{}
		v.operation = nil
		v.historyPlan = history.Plan{}
		v.display = nil
		v.artifact = nil
		v.message = nil
		v.commentLocation = nil
		v.owner, v.origin, v.focus, v.binding, v.record, v.referenceScope = nil, nil, nil, nil, nil, nil
		v.load, v.fold, v.inputs = nil, nil, nil
		if f := v.fixedFile; f != nil {
			f.owner = nil
			f.origin = nil
			f.chosen = nil
			f.cached = nil
			v.fixedFile = nil
		}
	}}, nil
}

// Each coordinator supplies a concrete operation when it binds the original
// request. Invoking the read never consults a command ID or reconstructs inputs.
type readOperation func(*App, *cmdexec.Execution) error

func readValue(run func(*App, *readLifecycleIntent) error) readOperation {
	return func(a *App, e *cmdexec.Execution) error { return run(a, lifecycleOf(e)) }
}

func (a *App) applyReadLifecycle(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	if v == nil || v.operation == nil {
		return fmt.Errorf("missing formal reading execution contract")
	}
	if v.focus != nil && !v.inline {
		v.fence = a.readingFence(v.owner, v.focus)
		v.focusJobs = v.owner.focusJobs()
	}
	if v.sideKey != "" {
		if err := a.applyPageSidebarCursor(e); err != nil {
			return err
		}
	}

	return v.operation(a, e)
}

// Each actual job is resolved again on the owner thread. Cached worktree pages
// are intentionally excluded by commandJobRefs. Foreground selection is not an
// ownership check: background reads can finish without taking focus.
func (a *App) readLifecycleGuard(e *cmdexec.Execution, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	v := lifecycleOf(e)
	if v != nil && v.catalogSource != nil {
		source := v.catalogSource
		g, done, stale := catalog.BeforeReading(source.installed,
			func() cmdkernel.Guard { return a.catalogSourceTaskGuard(source, j, generation) },
			func() error { return a.catalogSourceValid(source) })
		if done {
			return g
		}
		if stale {
			return pages.InvalidGuard()
		}
	}
	if v != nil && v.catalogWrite != nil {
		w := v.catalogWrite
		g, done, stale := catalog.BeforeReading(w.saving.Saved(),
			func() cmdkernel.Guard { return a.catalogWriteTaskGuard(w, j, generation) },
			func() error { return a.catalogWriteValid(w) })
		if done {
			return g
		}
		if stale {
			return pages.InvalidGuard()
		}
	}
	if v != nil && v.catalogReload != nil {
		reading := v.catalogReload
		target := catalogReloadTaskTarget(reading, j)
		if !a.catalogReloadTargetValid(reading, target) || j == target.owner.worktreeReadSlot() && generation != target.generation {
			return pages.InvalidGuard()
		}
	}
	if v != nil && v.catalogActivation != nil && !a.catalogActivationValid(v.catalogActivation) {
		return pages.InvalidGuard()
	}
	if v != nil && v.fixedFile != nil && !v.fixedFile.published {
		if !a.fixedFileFence(v.fixedFile) {
			return pages.InvalidGuard()
		}
		if v.fixedFile.owner != nil && j == v.fixedFile.owner.recentReadSlot() {
			return a.fixedFileReadGuard(v.fixedFile, generation)
		}
	}
	if v == nil || a.closing || v.reading != nil && !v.reading.matches(v.origin) {
		return pages.InvalidGuard()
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
		return pages.InvalidGuard()
	}
	job := pages.ReadJob{Name: ref.name, Operation: j.Operation, Generation: generation, Application: v.application}
	original, ok := job.Origin(ref.owner != nil, v.recentPage != nil, func() bool { return a.navigationFocus() == v.startFocus })
	if !ok {
		return pages.InvalidGuard()
	}
	if original {
		ref.owner, ref.page = v.owner, v.origin
	}
	var live *cmdkernel.Guard
	var target *pages.JobPage
	if s := ref.owner; s != nil {
		p := ref.page
		if p == nil {
			p = s.current()
		}
		if p == nil {
			return pages.InvalidGuard()
		}
		observed := a.liveOpenPageGuard(s, p)
		if observed.SourceEpoch == 0 {
			return pages.InvalidGuard()
		}
		if ref.page == nil {
			var sourceID string
			if source, ok := a.catalogLookup(s.repo.Location()); ok {
				sourceID = source.SourceID
			}
			observed = pages.RepositoryGuard(observed, s.repo.Identity(), s.repo.Path, sourceID)
		} else {
			target = &pages.JobPage{Kind: p.Kind(), Revision: p.SourceRevision(), Path: p.CurrentPath(), Comparison: p.Comparison(),
				QueryPath: p.timeline.Criteria().Path, Mode: p.Mode(), Side: p.Side(), Parent: p.info.Parent()}
		}
		live = &observed
	}
	g, valid := job.Guard(v.guard, live, target)
	if !valid {
		return g
	}
	if v.catalogActivation != nil && v.catalogActivation.page != nil && ref.page != nil {
		p := v.catalogActivation.page
		g = catalog.ReadingGuard(g, false, p.timeline.Selected().Revision(), p.timeline.Query())
	}
	if v.catalogReload != nil && ref.page != nil {
		p := ref.page
		g = catalog.ReadingGuard(g, true, p.timeline.Selected().Revision(), p.timeline.Query())
	}
	return g
}

func (a *App) lifecycleValue(s *session, p *page, r *gitread.Repo, phase string) feature.LifecycleSummary {
	v := feature.LifecycleSummary{Phase: phase}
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
		return (pages.Reading{ID: p.ID(), Kind: p.Kind(), Revision: p.SourceRevision(), Path: p.CurrentPath(), ComparisonRevision: p.Comparison().New,
			QueryPath: p.timeline.Criteria().Path, Related: p.relatedOrigin, Included: p.timeline.IncludedCount()}).Describe(v)
	}
	return v
}

// Only the model swap belongs in apply. Callers prepare values and keep disk
// writes, cancellation and required follow-on registration outside the commit.
func (a *App) publishReadLifecycle(e *cmdexec.Execution, kind string, before, after feature.LifecycleSummary, apply func()) bool {
	b := cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}
	z := cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after)}}
	return a.publishReadModel(e, kind, b, z, apply)
}

// readsPages reports a command that may replace what a page has read.
func readsPages(e *cmdexec.Execution) bool {
	return pages.MayPublish(lifecycleOf(e) != nil, undoOf(e) != nil, selectsMatches(e))
}

func (a *App) publishReadModel(e *cmdexec.Execution, kind string, b, z cmdkernel.Target, apply func()) bool {
	if e == nil || e.Kernel == nil || !readsPages(e) || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		a.reportError("阅读发布缺少原执行合同")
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
	if feature.LifecycleFact.In(b) != nil {
		feature.LifecycleFact.In(b).Operation = e.Result.CommandID
	}
	if feature.LifecycleFact.In(z) != nil {
		feature.LifecycleFact.In(z).Operation = e.Result.CommandID
	}
	commit := func() cmdkernel.StateToken {
		apply()
		if feature.LifecycleFact.In(z) != nil && lifecycleOf(e) != nil {
			lifecycleOf(e).state = *feature.LifecycleFact.In(z)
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
