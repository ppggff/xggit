package app

// Cross-feature coordination. Choose the current repository or page task for progress and
// cancellation in the shell.

import (
	"time"
	"xggit/internal/feature/activity"
)

const shellProgressDelay = activity.ProgressDelay

func (a *App) shellProgressCurrent(ref commandJobRef, identity string) bool {
	if ref.job == nil || !ref.job.Busy || identity != a.jobIdentity(ref) {
		return false
	}
	if ref.owner == nil {
		return true
	}
	return ref.owner == a.current() && (ref.page == nil || ref.page == ref.owner.current()) &&
		(ref.name != "recent-page" || jobBelongsToPage(ref.job, ref.owner.current()))
}

func (a *App) shellProgress(now time.Time) (activity.Visible[commandJobRef], time.Duration) {
	jobs := activity.Progress[commandJobRef]{
		Open:   commandJobRef{job: &a.openJob, name: "open-repository"},
		Export: commandJobRef{job: a.exports.Slot(), name: "export"},
	}
	if s := a.current(); s != nil && s.repo != nil {
		if p := s.current(); p != nil {
			slots := p.jobRefs(s)
			jobs.Source, jobs.Location, jobs.Detail = slots[pageSourceSlot], slots[pageLocationSlot], slots[pageDetailSlot]
			jobs.File, jobs.Metadata, jobs.History = slots[pageFileSlot], slots[pageMetadataSlot], slots[pageHistorySlot]
			jobs.Tree, jobs.Search, jobs.Statistics = slots[pageTreeSlot], slots[pageSearchSlot], slots[pageStatisticsSlot]
			jobs.HistoryLabel, jobs.Restoring = p.Kind().Traits().Loading, p.restoring()
			filter := p.historyFilter()
			jobs.InlineCancel = filter.Inline && filter.Action == "cancel"
			if jobBelongsToPage(s.recentReadSlot(), p) {
				jobs.Recent = commandJobRef{s.recentReadSlot(), s, nil, "recent-page"}
			}
		}
		jobs.Locate = commandJobRef{s.locateReadSlot(), s, nil, "locate"}
		jobs.Worktree = commandJobRef{s.worktreeReadSlot(), s, nil, "switch-worktree"}
	}
	return jobs.Pick(now, func(ref commandJobRef) (time.Time, bool) {
		if ref.job == nil {
			return time.Time{}, false
		}
		return ref.job.Started, ref.job.Busy
	})
}

func (a *App) shellProgressUIState(now time.Time) *activity.Job {
	task, _ := a.shellProgress(now)
	ref := task.Ref
	if ref.job == nil {
		return nil
	}
	var page *string
	if ref.page != nil {
		id := ref.page.ID()
		page = &id
	}
	return task.Job(ref.name, a.jobIdentity(ref), page, ref.job.Seq, func() string {
		if ref.owner == nil {
			return ""
		}
		return ref.owner.repo.Identity()
	}, a.tr, activityRequest(a.taskCancelRequest(ref)))
}
