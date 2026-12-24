package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"xggit/internal/cmdkernel"
)

var jobsFact = cmdkernel.NewFactWith(110, "jobs", slices.Clone[[]jobSummary], slices.Equal[[]jobSummary])

type jobSummary struct {
	Name        string `json:"name"`
	Owner       string `json:"owner,omitempty"`
	Generation  uint64 `json:"generation"`
	ExecutionID string `json:"executionId,omitempty"`
	Requested   bool   `json:"cancelRequested"`
}

var taskFact = cmdkernel.NewFact[jobSummary](370, "task")

type commandJobRef struct {
	job   *job
	owner *session
	page  *page
	name  string
}

type taskCancelIntent struct {
	updateCancel *updateCancelTarget
	related      []taskCancelTarget
	logScope     string
	logEpoch     uint64
	logLifetime  *diagnosticReadLifetime
	ref          commandJobRef
	actor        *page
	guard        cmdkernel.Guard
	generation   uint64
	cascade      bool
}

func cancelOf(e *uiCommandExecution) *taskCancelIntent { return valueOf[taskCancelIntent](e) }

type taskCancelTarget struct {
	ref        commandJobRef
	generation uint64
}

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
		pageLocationSlot:   {&p.locationJob, s, p, "page-location"},
		pageReferencesSlot: {&p.referenceJob, s, p, "references"},
		pageHistorySlot:    {&p.historyJob, s, p, "history"},
		pageDetailSlot:     {&p.detailJob, s, p, "detail"},
		pageMetadataSlot:   {&p.metadataJob, s, p, "commit-info"},
		pageFileSlot:       {&p.fileJob, s, p, "file"},
		pageTreeSlot:       {&p.treeJob, s, p, "tree"},
		pageSearchSlot:     {&p.searchReading.job, s, p, "search-context"},
		pageStatisticsSlot: {&p.statsJob, s, p, "file-statistics"},
		pageAvatarsSlot:    {&p.avatars.job, s, p, "avatars"},
	}
}

// Installation uses its own stage-aware cancellation and is intentionally absent.
func (a *App) commandJobRefs() []commandJobRef {
	appJobs := [...]commandJobRef{
		{job: &a.openJob, name: "open-repository"}, {job: &a.chooseJob, name: "choose-repository"},
		{job: &a.exportJob, name: "export"}, {job: &a.git.job, name: "git-configuration"},
		{job: &a.sshProbe, name: "ssh-probe"}, {job: &a.catalog.job, name: "catalog-management"},
		{job: &a.diagnostic.job, name: "diagnostics"}, {job: &a.diagnostic.liveJob, name: "diagnostics-live"},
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
			commandJobRef{&s.workJob, s, nil, "switch-worktree"},
			commandJobRef{&s.locateJob, s, nil, "locate"},
			commandJobRef{&s.recentJob, s, nil, "recent-page"},
			commandJobRef{&s.versionFilesJob, s, nil, "version-files"},
			commandJobRef{&s.moduleJob, s, nil, "submodules"})
		for _, p := range s.pages.All() {
			slots := p.jobRefs(s)
			out = append(out, slots[:]...)
		}
	}
	return out
}

func (a *App) cancelArguments(ref commandJobRef) uiCommandArgs {
	args := uiCommandArgs{Job: ref.name, Generation: strconv.FormatUint(ref.job.seq, 10)}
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
	if ref.job == nil || !ref.job.busy {
		return nil
	}
	if ref.owner == nil && ref.page == nil {
		scope := ""
		if ref.job == &a.diagnostic.job || ref.job == &a.diagnostic.liveJob {
			scope = "read"
		}
		if ref.job == &a.exportJob && a.diagnosticExportOwned() {
			scope = "export"
		}
		if scope != "" {
			return &UICommandRequest{Version: UICommandSchema, ID: "diagnostics.cancel", Arguments: commandArguments(uiCommandArgs{Target: scope, TaskToken: a.diagnosticCancelToken(scope)})}
		}
	}
	return &UICommandRequest{Version: UICommandSchema, ID: "task.cancel", Arguments: commandArguments(a.cancelArguments(ref))}
}

func (a *App) jobCancelRequest(j *job) *UICommandRequest {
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
		a.error = result.Error.Message
	}
}

func (a *App) resolveTaskCancel(args uiCommandArgs) (*taskCancelIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	var candidates []commandJobRef
	for _, ref := range a.commandJobRefs() {
		if ref.name != args.Job {
			continue
		}
		if ref.owner == nil {
			if args.Repository != "" || args.Page != "" {
				continue
			}
		} else {
			if args.Repository != "" {
				if !a.catalogSessionMatches(ref.owner, args.Repository) {
					continue
				}
			} else if args.Page == "" && ref.owner != a.current() {
				continue
			}
			if ref.page != nil {
				if args.Page == "" {
					continue
				}
				if args.Page != "" {
					if ref.page.id != args.Page {
						continue
					}
				} else if ref.page != ref.owner.current() {
					continue
				}
			} else if args.Page != "" {
				continue
			}
		}
		candidates = append(candidates, ref)
	}
	if len(candidates) != 1 {
		return nil, fmt.Errorf("任务目标不唯一或已变化，请重新查询")
	}
	ref := candidates[0]
	if !ref.job.busy {
		return nil, fmt.Errorf("当前没有可取消的读取")
	}
	if args.Generation != "" {
		n, err := strconv.ParseUint(args.Generation, 10, 64)
		if err != nil || n != ref.job.seq {
			return nil, fmt.Errorf("任务已变化，请重新查询")
		}
	}
	v := &taskCancelIntent{ref: ref, generation: ref.job.seq}
	if ref.owner != nil {
		v.actor = ref.page
		if v.actor == nil {
			v.actor = ref.owner.current()
		}
		if v.actor == nil {
			return nil, fmt.Errorf("目标页面已关闭，请重新选择")
		}
		v.guard = a.historyOwnerGuard(ref.owner, v.actor)
	}
	v.guard.Requests = []cmdkernel.RequestFence{{Lane: "cancel-job", Generation: v.generation}}
	return v, nil
}

func (a *App) resolvePageCancel(args uiCommandArgs) (*taskCancelIntent, error) {
	s := a.current()
	if s == nil || s.current() == nil {
		return nil, fmt.Errorf("请先打开仓库")
	}
	p := s.current()
	if args.Repository != "" || args.Page != "" {
		var err error
		s, p, err = a.commandOwnerPage(args, func(p *page) bool { return p != nil })
		if err != nil {
			return nil, err
		}
	}
	name := ""
	switch args.Target {
	case "tag":
		if p.kind == "tag" && p.historyJob.busy {
			name = "history"
		}
	case "tree":
		if p.treeJob.busy {
			name = "tree"
		}
	default:
		if s.locateJob.busy && jobBelongsToPage(&s.locateJob, p) {
			name = "locate"
		} else if s.recentJob.busy && jobBelongsToPage(&s.recentJob, p) {
			name = "recent-page"
		} else if p.locationJob.busy {
			name = "page-location"
		} else if p.sourceJob.busy {
			name = "page-source"
		} else if p.historyJob.busy {
			name = "history"
		} else if p.detailJob.busy {
			name = "detail"
		} else if p.fileJob.busy {
			name = "file"
		} else if p.statsJob.busy {
			name = "file-statistics"
		} else if p.treeJob.busy {
			name = "tree"
		}
	}
	if name == "" {
		return nil, fmt.Errorf("当前没有可取消的读取")
	}
	request := uiCommandArgs{Job: name, Repository: a.repositoryCommandKey(s)}
	if name != "locate" && name != "recent-page" {
		request.Page = p.id
	}
	v, err := a.resolveTaskCancel(request)
	if err == nil {
		v.cascade = args.Target == ""
	}
	return v, err
}

func (a *App) taskCancelGuard(v *taskCancelIntent) cmdkernel.Guard {
	if v != nil && v.updateCancel != nil {
		return a.updateCancelGuard(v)
	}
	if v == nil || v.ref.job == nil || !v.ref.job.busy || v.ref.job.seq != v.generation {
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
		g = a.liveHistoryGuard(&historySelectionIntent{owner: v.ref.owner, page: v.actor})
	}
	g.Requests = []cmdkernel.RequestFence{{Lane: "cancel-job", Generation: v.generation}}
	for _, target := range v.related {
		if target.ref.job == nil || !target.ref.job.busy || target.ref.job.seq != target.generation {
			return cmdkernel.Guard{}
		}
		found := false
		for _, ref := range a.commandJobRefs() {
			if ref.job == target.ref.job && ref.name == target.ref.name && ref.owner == target.ref.owner && ref.page == target.ref.page {
				found = true
				break
			}
		}
		if !found {
			return cmdkernel.Guard{}
		}
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "cancel-job:" + target.ref.name, Generation: target.generation})
	}
	if v.logScope == "read" {
		if a.diagnostic.lifetime != v.logLifetime {
			return cmdkernel.Guard{}
		}
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "log-console", Generation: a.diagnostic.consoleEpoch})
	}
	return g
}

func taskCancelFact(ref commandJobRef, generation uint64) jobSummary {
	task := jobSummary{Name: ref.name, Generation: generation}
	if ref.page != nil {
		task.Owner = ref.page.id
	} else if ref.owner != nil {
		task.Owner = ref.owner.repo.Identity()
	}
	if c := ref.job.command; c != nil {
		task.ExecutionID = c.execution.result.RequestID
	}
	return task
}

func (a *App) newTaskCancelExecution(result UICommandResult, v *taskCancelIntent) (*uiCommandExecution, error) {
	if v == nil || v.ref.job == nil || v.updateCancel != nil && result.CommandID != "updates.cancel" || len(v.related) > 0 && v.logScope != "read" || result.CommandID == "diagnostics.cancel" && !a.diagnosticCancelValid(v) || result.CommandID == "updates.cancel" && !a.updateCancelValid(v) {
		return nil, fmt.Errorf("缺少正式任务取消合同")
	}
	facts := []jobSummary{taskCancelFact(v.ref, v.generation)}
	for _, target := range v.related {
		facts = append(facts, taskCancelFact(target.ref, target.generation))
	}
	task := facts[0]
	target := cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{taskFact.Of(&task), jobsFact.Of(&facts)}}
	if v.updateCancel != nil {
		fact := v.updateCancel.fact
		updateFact.Set(&target, &fact)
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Target: target})
	if err != nil {
		return nil, err
	}
	e := &uiCommandExecution{result: result, kernel: k, intent: v}
	k.OnTerminal = func() {
		releaseUpdateCancel(v)
		v.ref.job = nil
		v.ref.page = nil
		v.ref.owner = nil
		v.actor = nil
		v.related = nil
		v.logLifetime = nil
	}
	return e, nil
}

func (a *App) applyTaskCancel(e *uiCommandExecution) error {
	if e == nil || e.kernel == nil || cancelOf(e) == nil || cancelOf(e).updateCancel != nil && e.result.CommandID != "updates.cancel" || len(cancelOf(e).related) > 0 && cancelOf(e).logScope != "read" || e.result.CommandID == "diagnostics.cancel" && !a.diagnosticCancelValid(cancelOf(e)) || e.result.CommandID == "updates.cancel" && !a.updateCancelValid(cancelOf(e)) {
		return fmt.Errorf("缺少正式任务取消合同")
	}
	v := cancelOf(e)
	if v.updateCancel != nil {
		unlock, err := a.lockUpdateCancellation(v)
		if err != nil {
			return err
		}
		defer unlock()
	}
	jobs := jobsFact.In(e.kernel.Result.Target)
	if jobs == nil || len(*jobs) != 1+len(v.related) {
		return fmt.Errorf("缺少取消目标合同")
	}
	effects := make([]cmdkernel.Effect, 0, len(*jobs))
	for _, before := range *jobs {
		after := before
		after.Requested = true
		effect := cmdkernel.Effect{Kind: "task.cancel.requested", Before: cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{taskFact.Of(&before)}}, After: cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{taskFact.Of(&after)}}}
		if v.updateCancel != nil {
			fact := v.updateCancel.fact
			updateFact.Set(&effect.Before, &fact)
			updateFact.Set(&effect.After, &fact)
		}
		effects = append(effects, effect)
	}
	return e.kernel.Commit(a.taskCancelGuard(v), effects, func() cmdkernel.StateToken {
		if v.updateCancel != nil {
			a.applyUpdateCancelRequest(v, e.result.RequestID)
			return a.uiStateToken()
		}
		ref, p := v.ref, v.ref.page
		if v.cascade && p != nil && (ref.name == "detail" || ref.name == "file" || ref.name == "tree") {
			cancelPageRead(p)
		} else {
			switch ref.name {
			case "history":
				cancelPageHistoryRead(p)
				if v.cascade {
					p.fileJob.stop()
					p.searchReading.job.stop()
				}
			case "tree":
				cancelDirectoryRead(p)
			case "detail":
				cancelPageRead(p)
			case "file":
				p.fileJob.stop()
				p.fileJob.err = ""
				if p.kind == "artifact" {
					p.message = "读取已取消，请刷新重试"
				}
			case "open-repository":
				a.openQueue = nil
				ref.job.stop()
			default:
				ref.job.stop()
			}
		}
		for _, target := range v.related {
			if target.ref.job.busy && target.ref.job.seq == target.generation {
				target.ref.job.stop()
			}
		}
		if v.logScope == "read" && a.diagnostic.lifetime == v.logLifetime {
			a.releaseDiagnosticLifetime()
		}
		return a.uiStateToken()
	})
}

// A shared discovery slot is cancelable through a page only by its captured actor.
func jobBelongsToPage(j *job, p *page) bool {
	if j == nil || j.command == nil || j.command.execution == nil || p == nil {
		return false
	}
	e := j.command.execution
	return e.kernel != nil && e.kernel.Result.Target.Owner.PageID == p.id
}
