package app

// Cross-feature coordination. Capture live job slots and cancel the admitted generation with
// its page reads.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/tasks"
)

type commandJobRef struct {
	job   *cmdexec.Slot
	owner *session
	page  *page
	name  string
}

type taskCancelIntent struct {
	ref        commandJobRef
	actor      *page
	guard      cmdkernel.Guard
	generation uint64
	cascade    bool
}

func cancelOf(e *cmdexec.Execution) *taskCancelIntent { return cmdexec.ValueOf[taskCancelIntent](e) }

// The slot order is the historical ui.state order. Each consumer chooses its
// own visible subset and priority without defining its own name/owner binding.
const (
	pageSourceSlot = iota
	pageLocationSlot
	pageReferencesSlot
	pageHistorySlot
	pageDetailSlot
	pageMetadataSlot
	pageFileSlot
	pageTreeSlot
	pageSearchSlot
	pageStatisticsSlot
	pageAvatarsSlot
	pageJobCount
)

func (p *page) jobRefs(s *session) [pageJobCount]commandJobRef {
	return [pageJobCount]commandJobRef{
		pageSourceSlot:     {&p.sourceJob, s, p, "page-source"},
		pageLocationSlot:   {p.locationReadSlot(), s, p, "page-location"},
		pageReferencesSlot: {p.referenceReadSlot(), s, p, "references"},
		pageHistorySlot:    {&p.primaryJob, s, p, "history"},
		pageDetailSlot:     {p.detailReadSlot(), s, p, "detail"},
		pageMetadataSlot:   {p.metadataReadSlot(), s, p, "commit-info"},
		pageFileSlot:       {p.fileReadSlot(), s, p, "file"},
		pageTreeSlot:       {p.treeReadSlot(), s, p, "tree"},
		pageSearchSlot:     {p.searchReadSlot(), s, p, "search-context"},
		pageStatisticsSlot: {p.statsReadSlot(), s, p, "file-statistics"},
		pageAvatarsSlot:    {p.avatarReadSlot(), s, p, "avatars"},
	}
}

// Installation uses its own stage-aware cancellation and is intentionally absent.
func (a *App) scanCommandJobs(q *tasks.Inventory[commandJobRef]) {
	reading, follow := a.logs.Slots()
	program, server := a.connections.Slots()
	appJobs := [applicationJobCount]commandJobRef{
		{job: a.repositoryOpenSlot(), name: "open-repository"}, {job: a.chooserSlot(), name: "choose-repository"},
		{job: a.exports.Slot(), name: "export"}, {job: program, name: "git-configuration"},
		{job: server, name: "ssh-probe"}, {job: a.catalog.Slot(), name: "catalog-management"},
		{job: reading, name: "diagnostics"}, {job: follow, name: "diagnostics-live"},
	}

	if q.Add(appJobs[:]) {
		return
	}
	for _, s := range a.sessions.All() {
		if s.repo == nil {
			continue
		}
		repoJobs := [repositoryJobCount]commandJobRef{
			{s.worktreeReadSlot(), s, nil, "switch-worktree"},
			{s.locateReadSlot(), s, nil, "locate"},
			{s.recentReadSlot(), s, nil, "recent-page"},
			{s.versionFilesReadSlot(), s, nil, "version-files"},
			{s.moduleReadSlot(), s, nil, "submodules"}}

		if q.Add(repoJobs[:]) {
			return
		}
		for _, p := range s.pages.All() {
			slots := p.jobRefs(s)
			if q.Add(slots[:]) {
				return
			}
		}
	}
}

const applicationJobCount, repositoryJobCount = 8, 5

func (a *App) commandJobRefs() []commandJobRef {
	count := applicationJobCount
	for _, s := range a.sessions.All() {
		if s.repo != nil {
			count += repositoryJobCount + pageJobCount*s.pages.Len()
		}
	}
	inventory := tasks.SnapshotJobs[commandJobRef](count)
	a.scanCommandJobs(&inventory)
	return inventory.TakeSnapshot()
}

func (a *App) commandJobFor(slot *cmdexec.Slot) (commandJobRef, bool) {
	query := tasks.FindSlot(slot, func(ref commandJobRef) *cmdexec.Slot { return ref.job })
	a.scanCommandJobs(&query)
	return query.Match()
}

func (a *App) cancelArguments(ref commandJobRef) tasks.Input {
	var repository, id string
	if ref.owner != nil {
		repository = a.repositoryCommandKey(ref.owner)
	}
	if ref.page != nil {
		id = ref.page.ID()
	}
	return tasks.Arguments(ref.name, ref.job.Seq, repository, id)
}

// Capture the owner and generation while building the control. A delayed click
// must not resolve its target again against the current page or a newer read.
func (a *App) taskCancelRequest(ref commandJobRef) *UICommandRequest {
	if ref.job == nil || !ref.job.Busy {
		return nil
	}
	// A control with just a slot needs a live owner only for a busy job.
	// A full status projection already has that same owner's job reference.
	if ref.name == "" {
		live, known := a.commandJobFor(ref.job)
		if !known {
			return nil
		}
		ref = live
	}
	if ref.owner == nil && ref.page == nil {
		if args, ok := logs.Cancellation(a.logsHost(), ref.job); ok {
			return &UICommandRequest{Version: UICommandSchema, ID: "diagnostics.cancel", Arguments: cmdexec.EncodeArgs(args)}
		}
	}
	return &UICommandRequest{Version: UICommandSchema, ID: "task.cancel", Arguments: cmdexec.EncodeArgs(a.cancelArguments(ref))}
}

func (a *App) jobCancelRequest(j *cmdexec.Slot) *UICommandRequest {
	return a.taskCancelRequest(commandJobRef{job: j})
}

func (a *App) cancelTaskFromUI(request *UICommandRequest) {
	if request == nil {
		return
	}
	v := *request
	v.Source = "button"
	if result := a.ExecuteUICommand(v); result.Error != nil {
		a.reportError(result.Error.Message)
	}
}

func (a *App) taskCancelGuard(v *taskCancelIntent) cmdkernel.Guard {
	if v == nil || v.ref.job == nil {
		return cmdkernel.Guard{}
	}
	j := v.ref.job
	return tasks.CancelGuard(v.generation, j.Seq, j.Busy, func() bool {
		_, ok := a.commandJobFor(j)
		return ok
	}, func() cmdkernel.Guard {
		if v.ref.owner == nil {
			return cmdkernel.Guard{}
		}
		return a.liveHistoryGuard(v.ref.owner, v.actor)
	})
}

func taskCancelFact(ref commandJobRef, generation uint64) feature.TaskSummary {
	var pageID, execution string
	var repo func() string
	if ref.page != nil {
		pageID = ref.page.ID()
	} else if ref.owner != nil {
		repo = ref.owner.repo.Identity
	}
	if c := ref.job.Command; c != nil {
		execution = c.Execution.Result.RequestID
	}
	return tasks.Fact(ref.name, generation, execution, pageID, ref.page != nil, repo)
}

func (a *App) beginTaskCancel(v *taskCancelIntent) (feature.Start, error) {
	if v == nil || v.ref.job == nil {
		return feature.Start{}, fmt.Errorf("缺少正式任务取消合同")
	}
	task := taskCancelFact(v.ref, v.generation)
	facts := []feature.TaskSummary{task}
	target := cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{feature.TaskFact.Of(&task), feature.TasksFact.Of(&facts)}}
	return feature.Start{Target: target, Guard: v.guard, Release: func() {
		v.ref.job = nil
		v.ref.page = nil
		v.ref.owner = nil
		v.actor = nil
	}}, nil
}

func (a *App) applyTaskCancel(e *cmdexec.Execution) error {
	if e == nil || e.Kernel == nil || cancelOf(e) == nil {
		return fmt.Errorf("缺少正式任务取消合同")
	}
	v := cancelOf(e)
	effects, err := tasks.Effects(e.Kernel.Result.Target, v.guard.Owner)
	if err != nil {
		return err
	}
	return e.Kernel.Commit(a.taskCancelGuard(v), effects, func() cmdkernel.StateToken {
		ref, p := v.ref, v.ref.page
		action := tasks.Cancellation(ref.name, v.cascade, p != nil)
		switch action {
		case tasks.StopPage:
			cancelPageRead(p)
		case tasks.StopHistory, tasks.StopHistoryAndFiles:
			cancelPageHistoryRead(p)
			if action == tasks.StopHistoryAndFiles {
				p.stopFileRead()
				p.stopSearchRead()
			}
		case tasks.StopTree:
			cancelDirectoryRead(p)
		case tasks.StopFile:
			p.stopFileRead()
			p.reportFileReadError("")
			if notice := tasks.FileNotice(p.Kind()); notice != "" {
				p.installDetailState(p.info.WithNotice(notice))
			}
		case tasks.StopOpening:
			a.discardPendingOpens()
			ref.job.Stop()
		case tasks.StopJob:
			ref.job.Stop()
		}
		return a.uiStateToken()
	})
}

// A shared discovery slot is cancelable through a page only by its captured actor.
func jobBelongsToPage(j *cmdexec.Slot, p *page) bool {
	if j == nil || j.Command == nil || j.Command.Execution == nil || p == nil {
		return false
	}
	e := j.Command.Execution
	return e.Kernel != nil && e.Kernel.Result.Target.Owner.PageID == p.ID()
}

// Opaque native component identity includes the actual runtime owner, not just
// a saved page ID or a list row. It is never persisted or given back as authority.
func (a *App) jobIdentity(ref commandJobRef) string {
	if ref.job == nil {
		return ""
	}
	epoch, instance := uint64(0), uint64(0)
	if ref.owner != nil {
		epoch = ref.owner.commandEpoch
	}
	if ref.page != nil {
		instance = ref.page.commandInstance
	}
	execution := ""
	if ref.job.Command != nil && ref.job.Command.Execution != nil {
		execution = ref.job.Command.Execution.Result.RequestID
	}
	return tasks.Identity(a.commandRun(), fmt.Sprintf("%p", ref.job), ref.name, execution, epoch, instance, ref.job.Seq)
}

// namedTask finds the running task with a name, and the request that cancels it.
func (a *App) namedTask(name string) (identity string, cancel *UICommandRequest) {
	query := tasks.Named(name, func(ref commandJobRef) (string, bool) { return ref.name, ref.job != nil && ref.job.Busy })
	a.scanCommandJobs(&query)
	ref, ok := query.Match()
	if !ok {
		return "", nil
	}
	return a.jobIdentity(ref), a.taskCancelRequest(ref)
}

func (a *App) taskRuns(identity string) bool {
	query := tasks.FindJob(func(ref commandJobRef) bool { return ref.job.Busy && a.jobIdentity(ref) == identity })
	a.scanCommandJobs(&query)
	_, ok := query.Match()
	return ok
}

func cancelPageHistoryRead(p *page) {
	p.primaryJob.Stop()
	if notice := tasks.HistoryNotice(p.restoring(), p.listWaiting()); notice != "" {
		p.primaryJob.ReportError(notice)
	}
}

func cancelPageRead(p *page) {
	stop := (tasks.PageJobs{Kind: p.Kind(), Mode: p.detail.Next().Mode != nil, Tree: p.treeJob.Busy, Detail: p.detailJob.Busy, File: p.fileJob.Busy}).Stop()
	switch {
	case stop.DropMode:
		p.stopDetailRead()
		p.stopStatsRead()
		p.installPendingDetail(p.detail.DropMode())
		return
	case stop.Directory:
		cancelDirectoryRead(p)
		return
	case stop.File:
		p.stopFileRead()
		p.reportFileReadError("")
		if stop.Notice != "" {
			p.installDetailState(p.info.WithNotice(stop.Notice))
		}
		return
	}
	commit, comparison := p.Commit(), p.Comparison()
	p.clearCommitDetails(tasks.ReselectNotice)
	if stop.KeepIdentity {
		p.installPageState(p.WithCommit(commit).WithComparison(comparison))
		p.installDetailState(p.info.WithNotice(stop.Notice))
	}
	p.installTimeline(p.timeline.AfterDetailCancellation())
}

func cancelDirectoryRead(p *page) {
	list := p.listedFiles()
	p.stopTreeRead()
	p.installFilesState(list.Canceled(tasks.DirectoryNotice, p.Mode() == 1))
}
