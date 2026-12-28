package app

// Cross-feature coordination. Bind task cancellation to a live slot in this window.

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/tasks"
	"xggit/internal/pagekind"
)

// taskHost keeps the concrete references only for this admission. The feature
// can name the selected row, never retain or stop a task.
type taskHost struct {
	featureHost
	owner *session
	page  *page
	refs  []commandJobRef
}

func (h *taskHost) Running() bool {
	for _, ref := range h.a.commandJobRefs() {
		if ref.job.Busy {
			return true
		}
	}
	return false
}
func (h *taskHost) PageCancellationTarget() tasks.Page {
	s, p := h.owner, h.page
	if s == nil || p == nil {
		return tasks.Page{}
	}
	return tasks.Page{
		ID: p.ID(), Repository: h.a.repositoryCommandKey(s), Tag: p.Kind() == pagekind.Tag,
		Locate:   s.locateJob.Busy && jobBelongsToPage(s.locateReadSlot(), p),
		Recent:   s.recentJob.Busy && jobBelongsToPage(s.recentReadSlot(), p),
		Location: p.locationJob.Busy, Source: p.sourceJob.Busy, History: p.primaryJob.Busy,
		Detail: p.detailJob.Busy, File: p.fileJob.Busy, Statistics: p.statsJob.Busy, Tree: p.treeJob.Busy,
	}
}
func (h *taskHost) TaskCandidates(job, repository string) []tasks.Job {
	h.refs = h.a.commandJobRefs()
	var jobs []tasks.Job
	for i, ref := range h.refs {
		if ref.name != job {
			continue
		}
		v := tasks.Job{Ref: i, Application: ref.owner == nil, Busy: ref.job.Busy, Generation: ref.job.Seq}
		if ref.owner != nil {
			v.Front = ref.owner == h.a.current()
			v.MatchesRepository = repository != "" && h.a.catalogSessionMatches(ref.owner, repository)
		}
		if ref.page != nil {
			v.PageScoped = true
			v.Page = ref.page.ID()
		}
		jobs = append(jobs, v)
	}
	return jobs
}
func (h *taskHost) BindCancellation(choice tasks.Selection) (feature.Intent[tasks.Host], error) {
	i := choice.Index()
	if i < 0 || i >= len(h.refs) {
		return nil, fmt.Errorf("任务目标不唯一或已变化，请重新查询")
	}
	ref := h.refs[i]
	h.refs = nil
	if !ref.job.Busy || ref.job.Seq != choice.Generation() {
		return nil, fmt.Errorf("任务已变化，请重新查询")
	}
	v := &taskCancelIntent{ref: ref, generation: choice.Generation(), cascade: choice.Cascade()}
	if ref.owner != nil {
		v.actor = ref.page
		if v.actor == nil {
			v.actor = ref.owner.current()
		}
		if v.actor == nil {
			return nil, fmt.Errorf("目标页面已关闭，请重新选择")
		}
		v.guard = h.a.historyOwnerGuard(ref.owner, v.actor)
	}
	v.guard.Requests = []cmdkernel.RequestFence{{Lane: "cancel-job", Generation: v.generation}}
	return coordinateCancellation[tasks.Host](h.a, v), nil
}
