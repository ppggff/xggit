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
	focus      navigationFocus
	owner      *session
	page       *page
	query      files.FolderQuery
	generation uint64
	run        string
}

func (a *App) directoryConfiguration(p *page) string {
	executor, err := a.configuredExecutionForLocation(p.repo.Location())
	return files.DirectoryConfiguration(p.repo, executor, err)
}
func (a *App) directoryDerivedCurrent(read *directoryDerivedRead) bool {
	if read == nil || read.page == nil {
		return false
	}
	p := read.page
	return !a.closing && read.run == a.commandRun() && p.directoryRead == read && p.treeJob.Seq == read.generation && read.focus == a.navigationFocus() && a.foregroundPage(read.owner, p) && read.query.Current(p.files, p.Mode(), p.info.Hidden(), func() string { return a.directoryConfiguration(p) })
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
	next := read.query.Result(p.files.Directory(), entries, err)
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
			if a.closing || owner != a.current() || owner.current() != p {
				continue
			}
			plan := p.files.NextFolder(files.FolderDemand{
				Mode: p.Mode(), Loading: p.loadingSnapshot, Detail: p.detailJob.Busy, Selection: p.detail.Next().Selected,
				Restoring: p.restoreUnfinished(), PanelHidden: p.info.Hidden(), Busy: p.treeJob.Busy, Window: a.win != nil || a.uiPost != nil,
			})
			if plan.Stop {
				p.treeJob.Stop()
				p.endDirectoryRead()
				p.directoryRead = nil
				continue
			}
			dir := plan.Folder
			if dir == "" {
				continue
			}
			host := availabilityContext{App: a, owner: owner, page: p}.filesHost()
			read := &directoryDerivedRead{focus: a.navigationFocus(), owner: owner, page: p, query: plan.Query(host, a.directoryConfiguration(p)), run: a.commandRun()}
			resources := a.snapshotReadResources(p.repo.Location())
			preparationErr := resources.err
			resources.err = nil
			if preparationErr == nil && resources.binding == nil {
				preparationErr = fmt.Errorf("目录补读缺少执行绑定")
			}
			p.directoryRead = read
			p.files = p.files.WithRead(dir)
			source := host.Entries()
			a.runTask(nil, nil, &p.treeJob, source.Location, "rebuild-directory", resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
				if preparationErr != nil {
					return func() { a.installDirectoryDerivedRead(read, nil, preparationErr) }, preparationErr
				}
				entries, err := source.Folder(ctx, dir)
				return func() { a.installDirectoryDerivedRead(read, entries, err) }, err
			})
			read.generation = p.treeJob.Seq
		}
	}
}
