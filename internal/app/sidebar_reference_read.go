package app

// Cross-feature coordination. Bind reference membership to the applied history and the active
// repository task.

import (
	"context"
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
)

type sidebarReferenceRead struct {
	focus                       navigationFocus
	owner                       *session
	page                        *page
	repository                  *gitread.Repo
	epoch, instance, generation uint64
	key, run                    string
	input                       sidebar.ReferenceRead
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
	query := sidebar.FullScope(p.timeline.Query())
	executor, err := a.configuredExecutionForLocation(p.repo.Location())
	errorKey := ""
	if err != nil {
		errorKey = err.Error()
	}
	return cmdkernel.Key([]any{a.commandRun(), fmt.Sprintf("%p:%d:%p:%d:%p", owner, owner.commandEpoch, p, p.commandInstance, p.repo), p.repo.Location(), query, owner.refs, executor, errorKey}), executor, err
}
func (a *App) sidebarReferenceReadCurrent(read *sidebarReferenceRead) bool {
	if read == nil || read.page == nil || read.owner == nil || a.closing || !a.foregroundPage(read.owner, read.page) || read.focus != a.navigationFocus() || a.commandRun() != read.run || read.owner.commandEpoch != read.epoch || read.page.sidebar.Scope() != "仅引用" || sidebarReferenceTarget(read.owner) != read.page || read.page.commandInstance != read.instance || read.page.repo != read.repository || read.page.restorePending() || read.page.referenceJob.Seq != read.generation || !read.page.membership.Reading(read.key, read.generation) {
		return false
	}
	key, _, _ := a.sidebarReferenceKey(read.owner)
	return key == read.key
}

// A derived reading has no user execution root. Only this concrete result port
// can install membership for its original applied query, references and task.
func (a *App) installSidebarReferenceRead(read *sidebarReferenceRead, visible map[string]bool, err error) {
	if !a.sidebarReferenceReadCurrent(read) {
		if read != nil && read.page != nil && read.page.referenceJob.Seq == read.generation {
			read.page.reportReferenceReadError("")
			if read.key == read.page.membership.Key() {
				read.page.membership = read.page.membership.Invalidated()
			}
		}
		return
	}
	read.page.membership = read.page.membership.Delivered(read.generation, visible, err)
}
func (a *App) maintainSidebarReferenceReads() {
	for _, owner := range a.sessions.All() {
		for _, page := range owner.pages.All() {
			if (owner != a.current() || page != owner.current()) && (page.referenceJob.Busy || page.membership.Key() != "") {
				page.stopReferenceRead()
				page.membership = sidebar.Membership{}
			}
		}
		if owner.current() == nil {
			continue
		}
		p := sidebarReferenceTarget(owner)
		if a.closing || owner != a.current() || owner.current().sidebar.Scope() != "仅引用" || p == nil {
			if owner.current().referenceJob.Busy {
				owner.current().stopReferenceRead()
			}
			owner.current().membership = owner.current().membership.Invalidated()
			owner.current().reportReferenceReadError("")
			continue
		}
		key, executor, configurationErr := a.sidebarReferenceKey(owner)
		if p.restorePending() || owner.current().membership.Key() != "" && owner.current().membership.Key() != key {
			owner.current().stopReferenceRead()
			owner.current().membership = sidebar.Membership{}
			owner.current().reportReferenceReadError("")
		}
		if p.primaryJob.Busy || p.restorePending() {
			continue
		}
		if key == owner.current().membership.Key() || a.win == nil && a.uiPost == nil {
			continue
		}
		owner.current().stopReferenceRead()

		read := &sidebarReferenceRead{focus: a.navigationFocus(), owner: owner, page: p, repository: p.repo, epoch: owner.commandEpoch, instance: p.commandInstance, key: key, run: a.commandRun(), input: sidebar.ReadReferences(p.timeline.Query(), owner.refs)}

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
		a.runTask(nil, nil, p.referenceReadSlot(), p.repo.Location(), "load-ref-scope", resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
			if preparationErr != nil {
				return func() { a.installSidebarReferenceRead(read, nil, preparationErr) }, preparationErr
			}
			visible, err := read.input.Read(ctx, read.repository)
			return func() { a.installSidebarReferenceRead(read, visible, err) }, err
		})
		read.generation = p.referenceJob.Seq
		p.membership = sidebar.StartMembership(key, read.generation)

	}
}
