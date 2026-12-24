package app

import "xggit/internal/cmdexec"

import "time"

const shellProgressDelay = 250 * time.Millisecond

type shellProgressTask struct {
	ref   commandJobRef
	label string
}

func (a *App) shellProgressCurrent(ref commandJobRef, identity string) bool {
	if ref.job == nil || !ref.job.Busy || identity != a.activityJobIdentity(ref) {
		return false
	}
	if ref.owner == nil {
		return true
	}
	return ref.owner == a.current() && (ref.page == nil || ref.page == ref.owner.current()) &&
		(ref.name != "recent-page" || jobBelongsToPage(ref.job, ref.owner.current()))
}

func (a *App) shellProgress(now time.Time) (shellProgressTask, time.Duration) {
	tasks := []shellProgressTask{
		{commandJobRef{job: &a.openJob, name: "open-repository"}, "正在读取仓库…"},
		{commandJobRef{job: &a.exportJob, name: "export"}, "正在导出…"},
	}
	if s := a.current(); s != nil && s.repo != nil {
		if p := s.current(); p != nil {
			history := "读取历史"
			switch {
			case p.restoring():
				history = "恢复页面"
			case p.kind == "search":
				history = "代码搜索"
			case p.kind == "blame":
				history = "读取 Blame"
			case p.kind == "tag":
				history = "读取标签"
			}
			slots := p.jobRefs(s)
			// Suppress only the duplicate cancel button. In locate mode
			// the search bar belongs to the locate operation.
			if filter := p.historyFilter(); filter.inline && filter.action == "cancel" {
				slots[pageHistorySlot].job = &cmdexec.Slot{}
			}
			tasks = append(tasks,
				shellProgressTask{slots[pageSourceSlot], "读取页面来源"},
				shellProgressTask{slots[pageLocationSlot], "定位提交"},
				shellProgressTask{slots[pageDetailSlot], "读取提交详情"},
				shellProgressTask{slots[pageFileSlot], "读取文件"},
				shellProgressTask{slots[pageMetadataSlot], "读取完整提交信息"},
				shellProgressTask{slots[pageHistorySlot], history},
				shellProgressTask{slots[pageTreeSlot], "读取目录"},
				shellProgressTask{slots[pageSearchSlot], "读取搜索结果"},
				shellProgressTask{slots[pageStatisticsSlot], "补全改动文件信息"},
			)
			if jobBelongsToPage(&s.recentJob, p) {
				tasks = append(tasks, shellProgressTask{commandJobRef{&s.recentJob, s, nil, "recent-page"}, "重新打开最近页面"})
			}
		}
		tasks = append(tasks,
			shellProgressTask{commandJobRef{&s.locateJob, s, nil, "locate"}, "定位引用或提交"},
			shellProgressTask{commandJobRef{&s.workJob, s, nil, "switch-worktree"}, "切换工作区"},
		)
	}
	var next time.Duration
	for _, task := range tasks {
		if !task.ref.job.Busy {
			continue
		}
		remaining := task.ref.job.Started.Add(shellProgressDelay).Sub(now)
		if remaining <= 0 {
			return task, next
		}
		if next == 0 || remaining < next {
			next = remaining
		}
	}
	return shellProgressTask{}, next
}

func (a *App) shellProgressUIState(now time.Time) *UIActivityJob {
	task, _ := a.shellProgress(now)
	ref := task.ref
	if ref.job == nil {
		return nil
	}
	owner := ""
	if ref.page != nil {
		owner = ref.page.id
	} else if ref.owner != nil {
		owner = ref.owner.repo.Identity()
	}
	return &UIActivityJob{Identity: a.activityJobIdentity(ref), Icon: activityJobIcon(ref.name), Name: ref.name, Title: a.tr(task.label), Owner: owner, Generation: ref.job.Seq, Cancel: a.taskCancelRequest(ref)}
}
