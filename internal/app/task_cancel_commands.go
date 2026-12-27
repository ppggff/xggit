package app

// Cross-feature coordination. Capture live job slots and cancel the admitted generation with
// its page reads.

import (
	"fmt"
	"slices"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/tasks"
	"xggit/internal/pagekind"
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
func (a *App) commandJobRefs() []commandJobRef {
	reading, follow := a.logs.Slots()
	program, server := a.connections.Slots()
	appJobs := [...]commandJobRef{
		{job: a.repositoryOpenSlot(), name: "open-repository"}, {job: a.chooserSlot(), name: "choose-repository"},
		{job: a.exports.Slot(), name: "export"}, {job: program, name: "git-configuration"},
		{job: server, name: "ssh-probe"}, {job: a.catalog.Slot(), name: "catalog-management"},
		{job: reading, name: "diagnostics"}, {job: follow, name: "diagnostics-live"},
	}
	count := len(appJobs)
	for _, s := range a.sessions.All() {
		if s.repo != nil {
			count += 5 + pageJobCount*s.pages.Len()
		}
	}
	out := make([]commandJobRef, 0, count)
	out = append(out, appJobs[:]...)
	for _, s := range a.sessions.All() {
		if s.repo == nil {
			continue
		}
		out = append(out,
			commandJobRef{s.worktreeReadSlot(), s, nil, "switch-worktree"},
			commandJobRef{s.locateReadSlot(), s, nil, "locate"},
			commandJobRef{s.recentReadSlot(), s, nil, "recent-page"},
			commandJobRef{s.versionFilesReadSlot(), s, nil, "version-files"},
			commandJobRef{s.moduleReadSlot(), s, nil, "submodules"})
		for _, p := range s.pages.All() {
			slots := p.jobRefs(s)
			out = append(out, slots[:]...)
		}
	}
	return out
}

func (a *App) cancelArguments(ref commandJobRef) jobCancelInput {
	args := jobCancelInput{Job: ref.name, Generation: strconv.FormatUint(ref.job.Seq, 10)}
	if ref.owner != nil {
		args.Repository = a.repositoryCommandKey(ref.owner)
	}
	if ref.page != nil {
		args.Page = ref.page.id
	}
	return args
}

// Capture the owner and generation while building the control. A delayed click
// must not resolve its target again against the current page or a newer read.
func (a *App) taskCancelRequest(ref commandJobRef) *UICommandRequest {
	if ref.job == nil || !ref.job.Busy {
		return nil
	}
	if ref.owner == nil && ref.page == nil {
		scope := ""
		if reading, follow := a.logs.Slots(); ref.job == reading || ref.job == follow {
			scope = "read"
		}
		if ref.job == a.exports.Slot() && logs.Exporting(a.logsHost()) {
			scope = "export"
		}
		if scope != "" {
			return &UICommandRequest{Version: UICommandSchema, ID: "diagnostics.cancel", Arguments: cmdexec.EncodeArgs(diagnosticCancelInput{Target: scope, TaskToken: a.logs.CancelToken(a.logsHost(), scope)})}
		}
	}
	return &UICommandRequest{Version: UICommandSchema, ID: "task.cancel", Arguments: cmdexec.EncodeArgs(a.cancelArguments(ref))}
}

func (a *App) jobCancelRequest(j *cmdexec.Slot) *UICommandRequest {
	for _, ref := range a.commandJobRefs() {
		if ref.job == j {
			return a.taskCancelRequest(ref)
		}
	}
	return nil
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
	if v == nil || v.ref.job == nil || !v.ref.job.Busy || v.ref.job.Seq != v.generation {
		return cmdkernel.Guard{}
	}
	found := false
	for _, ref := range a.commandJobRefs() {
		if ref.job == v.ref.job {
			found = true
			break
		}
	}
	if !found {
		return cmdkernel.Guard{}
	}
	g := cmdkernel.Guard{}
	if v.ref.owner != nil {
		g = a.liveHistoryGuard(v.ref.owner, v.actor)
	}
	g.Requests = []cmdkernel.RequestFence{{Lane: "cancel-job", Generation: v.generation}}
	return g
}

func taskCancelFact(ref commandJobRef, generation uint64) feature.TaskSummary {
	task := feature.TaskSummary{Name: ref.name, Generation: generation}
	if ref.page != nil {
		task.Owner = ref.page.id
	} else if ref.owner != nil {
		task.Owner = ref.owner.repo.Identity()
	}
	if c := ref.job.Command; c != nil {
		task.ExecutionID = c.Execution.Result.RequestID
	}
	return task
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
		if v.cascade && p != nil && (ref.name == "detail" || ref.name == "file" || ref.name == "tree") {
			cancelPageRead(p)
		} else {
			switch ref.name {
			case "history":
				cancelPageHistoryRead(p)
				if v.cascade {
					p.stopFileRead()
					p.stopSearchRead()
				}
			case "tree":
				cancelDirectoryRead(p)
			case "detail":
				cancelPageRead(p)
			case "file":
				p.stopFileRead()
				p.reportFileReadError("")
				if p.kind == pagekind.Artifact {
					p.installDetailState(p.info.WithNotice("读取已取消，请刷新重试"))
				}
			case "open-repository":
				a.discardPendingOpens()
				ref.job.Stop()
			default:
				ref.job.Stop()
			}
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
	return e.Kernel != nil && e.Kernel.Result.Target.Owner.PageID == p.id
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
	return a.commandRun() + ":" + cmdkernel.Key(struct {
		Slot, Name, Execution   string
		Epoch, Page, Generation uint64
	}{fmt.Sprintf("%p", ref.job), ref.name, execution, epoch, instance, ref.job.Seq})
}

// namedTask finds the running task with a name, and the request that cancels it.
func (a *App) namedTask(name string) (identity string, cancel *UICommandRequest) {
	for _, ref := range a.commandJobRefs() {
		if ref.name == name && ref.job.Busy {
			return a.jobIdentity(ref), a.taskCancelRequest(ref)
		}
	}
	return "", nil
}

func (a *App) taskRuns(identity string) bool {
	return slices.ContainsFunc(a.commandJobRefs(), func(ref commandJobRef) bool { return ref.job.Busy && a.jobIdentity(ref) == identity })
}

func cancelPageHistoryRead(p *page) {
	p.primaryJob.Stop()
	if p.restoring() || p.listWaiting() {
		p.primaryJob.ReportError("读取已取消，请刷新重试")
	}
}

func cancelPageRead(p *page) {
	if p.detail.next.mode != nil {
		p.stopDetailRead()
		p.stopStatsRead()
		p.dropDetailMode()
		return
	}
	if p.treeJob.Busy && !p.detailJob.Busy && !p.fileJob.Busy {
		cancelDirectoryRead(p)
		return
	}
	if p.kind == pagekind.Artifact {
		p.stopFileRead()
		p.reportFileReadError("")
		p.installDetailState(p.info.WithNotice("读取已取消，请刷新重试"))
		return
	}
	if p.fileJob.Busy && !p.detailJob.Busy {
		// A file selection applies only after success. Cancel just that job;
		// retain the last consistent file/list, including deferred large files.
		p.stopFileRead()
		p.reportFileReadError("")
		return
	}
	commit, comparison := p.commit, p.Comparison
	p.clearCommitDetails("读取已取消，请重新选择")
	if p.kind.Traits().StandaloneDetail() {
		p.pageState = p.withCommit(commit).withComparison(comparison)
		p.installDetailState(p.info.WithNotice("读取已取消，请刷新重试"))
	}
	p.installTimeline(p.timeline.Clearing())
	p.installTimeline(p.timeline.WithRow(-1))
}

func cancelDirectoryRead(p *page) {
	list := p.listedFiles()
	p.stopTreeRead()
	p.installFilesState(list.Canceled("读取已取消", p.mode == 1))
}

type jobCancelInput struct {
	cmdexec.Empty
	Job        string `json:"job,omitempty"`
	Generation string `json:"generation,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}

type diagnosticCancelInput struct {
	cmdexec.Empty
	TaskToken string `json:"taskToken,omitempty"`
	Target    string `json:"target,omitempty"`
}
