package app

import (
	"context"
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Applied expanded directories demand metadata. This is a page reading lifetime,
// never an execution wrapper, persisted action or replayed public command.
type directoryDerivedRead struct {
	focus                   navigationFocus
	intent                  *treeDirectoryIntent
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
	if read == nil || read.intent == nil {
		return false
	}
	v := read.intent
	p := v.page
	return p != nil && !a.closing && read.run == a.commandRun() && p.directoryRead == read && p.treeJob.Seq == read.generation && read.focus == a.navigationFocus() && a.foregroundPage(v.owner, p) && p.mode == 1 && p.directory != nil && !p.fileOptions.Whole() && !p.directoryReadPaused && !p.filesHidden && !p.detailsHidden && directoryExpanded(p, read.dir) && v.guard.Matches(a.directoryGuard(v, nil)) && read.configuration == a.directoryConfiguration(p)
}
func (a *App) installDirectoryDerivedRead(read *directoryDerivedRead, entries []gitread.File, err error) {
	if read == nil || read.intent == nil {
		return
	}
	p := read.intent.page
	if !a.directoryDerivedCurrent(read) {
		if p != nil && p.directoryRead == read && p.treeJob.Seq == read.generation {
			p.treeJob.Err = ""
			p.directoryLoading = ""
			p.directoryReadFull = false
			p.directoryRead = nil
		}
		return
	}
	p.directoryRead = nil
	p.directoryLoading = ""
	p.directoryReadFull = false
	next := p.directory.copy()
	if err != nil {
		next.failed[read.dir] = err.Error()
	} else {
		next.dirs[read.dir] = entries
		delete(next.failed, read.dir)
	}
	p.publishDirectory(next)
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
					p.directoryLoading = ""
					p.directoryReadFull = false
				}
				p.directoryRead = nil
			}
			if a.closing || owner != a.current() || owner.current() != p || p.loadingSnapshot || p.mode != 1 || p.directory == nil || p.fileOptions.Whole() || p.detailJob.Busy || p.detail.next.selected || p.restoreUnfinished() || p.filesHidden || p.detailsHidden {
				continue
			}
			if p.treeJob.Busy {
				if !p.directoryReadFull && !directoryExpanded(p, p.directoryLoading) {
					if command := p.treeJob.Command; command == nil || directoryOf(command.Execution) == nil || !directoryOf(command.Execution).retry {
						p.treeJob.Stop()
						p.directoryLoading = ""
						p.directoryRead = nil
					}
				}
				continue
			}
			if p.directoryReadPaused || a.win == nil && a.uiPost == nil {
				continue
			}
			dir := pendingDirectory(p)
			if dir == "" {
				continue
			}
			read := &directoryDerivedRead{focus: a.navigationFocus(), intent: a.directoryIntent(owner, p), run: a.commandRun(), configuration: a.directoryConfiguration(p), dir: dir}
			resources := a.snapshotReadResources(p.repo.Location())
			preparationErr := resources.err
			resources.err = nil
			if preparationErr == nil && resources.binding == nil {
				preparationErr = fmt.Errorf("目录补读缺少执行绑定")
			}
			p.directoryRead = read
			p.directoryLoading = dir
			p.directoryReadFull = false
			repo, revision := p.repo, p.Comparison.New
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
