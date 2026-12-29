package app

// Cross-feature coordination. Bind task cancellation to a live slot in this window.

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/tasks"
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
		ID: p.ID(), Repository: h.a.repositoryCommandKey(s),
		Locate:   s.locateJob.Busy,
		Recent:   s.recentJob.Busy,
		Location: p.locationJob.Busy, Source: p.sourceJob.Busy, History: p.primaryJob.Busy,
		Detail: p.detailJob.Busy, File: p.fileJob.Busy, Statistics: p.statsJob.Busy, Tree: p.treeJob.Busy,
	}.ForPage(p.Kind(), func() bool { return jobBelongsToPage(s.locateReadSlot(), p) }, func() bool { return jobBelongsToPage(s.recentReadSlot(), p) })
}
func (h *taskHost) TaskCandidates(job, repository string) []tasks.Job {
	h.refs = h.a.commandJobRefs()
	return tasks.Candidates(job, repository, len(h.refs), func(i int) string { return h.refs[i].name },
		func(i int) tasks.Job {
			ref := h.refs[i]
			v := tasks.Job{Application: ref.owner == nil, Busy: ref.job.Busy, Generation: ref.job.Seq, Front: ref.owner != nil && ref.owner == h.a.current()}
			if ref.page != nil {
				v.PageScoped, v.Page = true, ref.page.ID()
			}
			return v
		}, func(i int, key string) bool { return h.a.catalogSessionMatches(h.refs[i].owner, key) })
}
func (h *taskHost) BindCancellation(choice tasks.Selection) (feature.Intent[tasks.Host], error) {
	var ref commandJobRef
	if err := choice.Validate(len(h.refs), func(i int) (bool, uint64) {
		ref = h.refs[i]
		h.refs = nil
		return ref.job.Busy, ref.job.Seq
	}); err != nil {
		return nil, err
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
