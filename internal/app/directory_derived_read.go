package app

// Cross-feature coordination. Bind derived directory reads to the current list configuration
// and settle obsolete work.

import (
	"context"
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature/files"
	"xggit/internal/gitread"
)

// Applied expanded directories demand metadata. This is a page reading lifetime,
// never an execution wrapper, persisted action or replayed public command.
type directoryDerivedRead struct {
	focus                   navigationFocus
	owner                   *session
	page                    *page
	browsed                 files.Browsed
	generation              uint64
	run, configuration, dir string
}

func (a *App) directoryConfiguration(p *page) string {
	executor, err := a.configuredExecutionForLocation(p.repo.Location())
	message := ""
	if err != nil {
		message = err.Error()
	}
	return cmdkernel.Key([]any{fmt.Sprintf("%p", p.repo), p.repo.Location(), executor, message})
}
func (a *App) directoryDerivedCurrent(read *directoryDerivedRead) bool {
	if read == nil || read.page == nil {
		return false
	}
	p := read.page
	list := p.files
	return !a.closing && read.run == a.commandRun() && p.directoryRead == read && p.treeJob.Seq == read.generation && read.focus == a.navigationFocus() && a.foregroundPage(read.owner, p) && p.Mode() == 1 && list.Directory() != nil && !list.Options().Whole() && !list.Reading().Paused && !p.files.Hidden() && !p.info.Hidden() && list.Expanded(read.dir) && read.browsed.Current() && read.configuration == a.directoryConfiguration(p)
}

func (p *page) endDirectoryRead() { p.files = p.files.WithoutRead() }

func (a *App) installDirectoryDerivedRead(read *directoryDerivedRead, entries []gitread.File, err error) {
	if read == nil || read.page == nil {
		return
	}
	p := read.page
	if !a.directoryDerivedCurrent(read) {
		if p.directoryRead == read && p.treeJob.Seq == read.generation {
			p.treeJob.ReportError("")
			p.endDirectoryRead()
			p.directoryRead = nil
		}
		return
	}
	p.directoryRead = nil
	p.endDirectoryRead()
	next := p.files.Directory()
	if err != nil {
		next = next.WithFailure(read.dir, err.Error())
	} else {
		next = next.WithFolder(read.dir, entries)
	}
	p.files = p.listedFiles().WithDirectory(next, true)
	rememberDetail(p)
}
func (a *App) maintainDirectoryReads() {
	for _, owner := range a.sessions.All() {
		pages := owner.pages.Snapshot()
		for _, p := range owner.workPages {
			if p != nil {
				pages = append(pages, p)
			}
		}
		for _, p := range pages {
			if read := p.directoryRead; read != nil && !a.directoryDerivedCurrent(read) {
				if p.treeJob.Seq == read.generation {
					p.treeJob.Stop()
					p.endDirectoryRead()
				}
				p.directoryRead = nil
			}
			list := p.files
			if a.closing || owner != a.current() || owner.current() != p || p.loadingSnapshot || p.Mode() != 1 || list.Directory() == nil || list.Options().Whole() || p.detailJob.Busy || p.detail.Next().Selected || p.restoreUnfinished() || p.files.Hidden() || p.info.Hidden() {
				continue
			}
			if p.treeJob.Busy {
				if reading := list.Reading(); !reading.All && !reading.Retry && !list.Expanded(reading.Folder) {
					p.treeJob.Stop()
					p.endDirectoryRead()
					p.directoryRead = nil
				}
				continue
			}
			if list.Reading().Paused || a.win == nil && a.uiPost == nil {
				continue
			}
			dir := list.Unread()
			if dir == "" {
				continue
			}
			browsed := files.Browse(availabilityContext{App: a, owner: owner, page: p}.filesHost())
			read := &directoryDerivedRead{focus: a.navigationFocus(), owner: owner, page: p, browsed: browsed, run: a.commandRun(), configuration: a.directoryConfiguration(p), dir: dir}
			resources := a.snapshotReadResources(p.repo.Location())
			preparationErr := resources.err
			resources.err = nil
			if preparationErr == nil && resources.binding == nil {
				preparationErr = fmt.Errorf("目录补读缺少执行绑定")
			}
			p.directoryRead = read
			p.files = p.files.WithRead(dir)
			repo, revision := p.repo, p.Comparison().New
			a.runTask(nil, nil, &p.treeJob, repo.Location(), "rebuild-directory", resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
				if preparationErr != nil {
					return func() { a.installDirectoryDerivedRead(read, nil, preparationErr) }, preparationErr
				}
				entries, err := repo.TreeDirectory(ctx, revision, dir)
				return func() { a.installDirectoryDerivedRead(read, entries, err) }, err
			})
			read.generation = p.treeJob.Seq
		}
	}
}
