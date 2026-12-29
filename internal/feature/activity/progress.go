package activity

import (
	"time"
)

// ProgressDelay avoids flashing a cancel button for a quick read.
const ProgressDelay = 250 * time.Millisecond

// Progress keeps the original task witness as an opaque value. The window
// supplies only live page and repository candidates and their running times.
type Progress[T any] struct {
	Open, Export, Source, Location, Detail, File, Metadata, History, Tree, Search, Statistics, Recent, Locate, Worktree T
	HistoryLabel                                                                                                        string
	Restoring, InlineCancel                                                                                             bool
}
type Visible[T any] struct {
	Ref   T
	Label string
}

// Pick lists page work ahead of other repository tasks, except when the
// history editor already offers cancellation. Earlier, younger jobs still
// determine the next wakeup when an older job is currently displayed.
func (p *Progress[T]) Pick(now time.Time, started func(T) (time.Time, bool)) (Visible[T], time.Duration) {
	label := p.HistoryLabel
	if p.Restoring {
		label = "恢复页面"
	}
	var history T
	if !p.InlineCancel {
		history = p.History
	}
	var next time.Duration
	for _, task := range [...]Visible[T]{
		{p.Open, "正在读取仓库…"}, {p.Export, titles["export"]},
		{p.Source, titles["page-source"]}, {p.Location, titles["page-location"]},
		{p.Detail, titles["detail"]}, {p.File, titles["file"]}, {p.Metadata, titles["commit-info"]},
		{history, label}, {p.Tree, titles["tree"]}, {p.Search, titles["search-context"]},
		{p.Statistics, "补全改动文件信息"}, {p.Recent, titles["recent-page"]},
		{p.Locate, titles["locate"]}, {p.Worktree, titles["switch-worktree"]},
	} {
		start, busy := started(task.Ref)
		if !busy {
			continue
		}
		remaining := start.Add(ProgressDelay).Sub(now)
		if remaining <= 0 {
			return task, next
		}
		if next == 0 || remaining < next {
			next = remaining
		}
	}
	return Visible[T]{}, next
}

func (p Visible[T]) Job(name, identity string, page *string, generation uint64, repository func() string, tr func(string) string, cancel *Request) *Job {
	owner := ""
	if page != nil {
		owner = *page
	} else if repository != nil {
		owner = repository()
	}
	return &Job{Identity: identity, Icon: Icon(name), Name: name, Title: tr(p.Label), Owner: owner, Generation: generation, Cancel: cancel}
}

func WaitForProgress(now, start time.Time, wake time.Duration) (time.Duration, bool) {
	d := ProgressDelay - now.Sub(start)
	if d <= 0 {
		return wake, true
	}
	if wake == 0 || wake > d {
		return d, false
	}
	return wake, false
}
