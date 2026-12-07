package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"xggit/internal/gitread"
)

type sidebarReferenceRead struct {
	focus                       navigationFocus
	owner                       *session
	page                        *page
	repository                  *gitread.Repo
	epoch, instance, generation uint64
	key, run                    string
	query                       gitread.Query
	refs                        []gitread.Ref
}

func sidebarReferenceTarget(owner *session) *page {
	if owner == nil {
		return nil
	}
	p := owner.current()
	if p != nil && !hasHistory(p) {
		return nil
	}
	return p
}
func (a *App) sidebarReferenceKey(owner *session) (string, gitread.Executor, error) {
	p := sidebarReferenceTarget(owner)
	if p == nil {
		return "", gitread.Executor{}, fmt.Errorf("引用阅读缺少所属页面")
	}
	query := cloneUIQuery(p.query)
	query.Skip, query.Limit = 0, 0
	executor, err := a.configuredExecutionForLocation(p.repo.Location())
	errorKey := ""
	if err != nil {
		errorKey = err.Error()
	}
	return preferenceKey([]any{a.commandRun(), fmt.Sprintf("%p:%d:%p:%d:%p", owner, owner.commandEpoch, p, p.commandInstance, p.repo), p.repo.Location(), query, owner.refs, executor, errorKey}), executor, err
}
func (a *App) sidebarReferenceReadCurrent(read *sidebarReferenceRead) bool {
	if read == nil || read.page == nil || read.owner == nil || a.closing || !a.foregroundPage(read.owner, read.page) || read.focus != a.navigationFocus() || a.commandRun() != read.run || read.owner.commandEpoch != read.epoch || sidebarMode(read.owner) != "仅引用" || sidebarReferenceTarget(read.owner) != read.page || read.page.commandInstance != read.instance || read.page.repo != read.repository || read.page.restore != nil || read.page.restoreIdentity != nil || read.page.referenceJob.seq != read.generation || read.page.referenceKey != read.key {
		return false
	}
	key, _, _ := a.sidebarReferenceKey(read.owner)
	return key == read.key
}

// A derived reading has no user execution root. Only this concrete result port
// can install membership for its original applied query, references and task.
func (a *App) installSidebarReferenceRead(read *sidebarReferenceRead, visible map[string]bool, err error) {
	if !a.sidebarReferenceReadCurrent(read) {
		if read != nil && read.page != nil && read.page.referenceJob.seq == read.generation {
			read.page.referenceJob.err = ""
			if read.key == read.page.referenceKey {
				read.page.referenceKey = ""
			}
		}
		return
	}
	if err == nil {
		read.page.scopeRefs = maps.Clone(visible)
	}
}
func (a *App) maintainSidebarReferenceReads() {
	for _, owner := range a.sessions.All() {
		for _, page := range owner.pages.All() {
			if (owner != a.current() || page != owner.current()) && (page.referenceJob.busy || page.referenceKey != "") {
				page.referenceJob.stop()
				page.referenceKey = ""
				page.scopeRefs = nil
			}
		}
		if owner.current() == nil {
			continue
		}
		p := sidebarReferenceTarget(owner)
		if a.closing || owner != a.current() || sidebarMode(owner) != "仅引用" || p == nil {
			if owner.current().referenceJob.busy {
				owner.current().referenceJob.stop()
			}
			owner.current().referenceKey = ""
			owner.current().referenceJob.err = ""
			continue
		}
		key, executor, configurationErr := a.sidebarReferenceKey(owner)
		if p.restore != nil || p.restoreIdentity != nil || owner.current().referenceKey != "" && owner.current().referenceKey != key {
			owner.current().referenceJob.stop()
			owner.current().referenceKey = ""
			owner.current().scopeRefs = nil
			owner.current().referenceJob.err = ""
		}
		if p.historyJob.busy || p.restore != nil || p.restoreIdentity != nil {
			continue
		}
		if key == owner.current().referenceKey || a.win == nil && a.uiPost == nil {
			continue
		}
		owner.current().referenceJob.stop()
		owner.current().referenceKey = key
		owner.current().scopeRefs = nil
		read := &sidebarReferenceRead{focus: a.navigationFocus(), owner: owner, page: p, repository: p.repo, epoch: owner.commandEpoch, instance: p.commandInstance, key: key, run: a.commandRun(), query: cloneUIQuery(p.query), refs: slices.Clone(owner.refs)}
		read.query.Skip, read.query.Limit = 0, 0
		resources := taskResources{executor: executor, err: configurationErr}
		if ref, ok := a.catalogLookup(p.repo.Location()); ok {
			resources.sourceID = ref.SourceID
		}
		if resources.err == nil {
			resources.binding, resources.err = a.newExecutionBinding(executor)
			if resources.err == nil {
				resources.executor = resources.binding.Executor()
			}
		}
		preparationErr := resources.err
		if preparationErr == nil && resources.binding == nil {
			preparationErr = fmt.Errorf("引用读取缺少正式执行绑定")
		}
		// Transport preparation failures through the same concrete result port as
		// worker failures. Generic job settlement writes err before invoking apply.
		// The port must be the final owner guard for both successful and failed IO.
		resources.err = nil
		a.runTask(nil, nil, &p.referenceJob, p.repo.Location(), "load-ref-scope", resources, discardCanceledRead, func(ctx context.Context) (func(), error) {
			if preparationErr != nil {
				return func() { a.installSidebarReferenceRead(read, nil, preparationErr) }, preparationErr
			}
			visible, err := read.repository.HistoryReferences(ctx, read.query, read.refs)
			return func() { a.installSidebarReferenceRead(read, visible, err) }, err
		})
		read.generation = p.referenceJob.seq

	}
}
