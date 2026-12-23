package app

import (
	"context"
	"fmt"

	"xggit/internal/gitread"
)

type tagOpenIntent struct {
	owner                  *session
	origin, destination    *page
	originGuard, pageGuard commandKernelGuard
	name, object, location string
	sideKey                string
	created, activate      bool
}

func (a *App) resolveTagIntent(args uiCommandArgs) (*tagOpenIntent, error) {
	s, object, err := a.resolveTagOpen(args)
	if err != nil {
		return nil, err
	}
	_, origin, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	v := &tagOpenIntent{owner: s, origin: origin, originGuard: a.historyOwnerGuard(s, origin), name: args.Target, object: object, location: origin.repo.Location(), activate: a.current() == s && s.current() == origin}
	if i := tagPageIndex(s, v.name, object, v.location); i >= 0 {
		v.destination = s.pages.At(i)
	}
	if v.activate && v.destination != origin {
		if err := a.handoffCollaborationInput(s, origin); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// Non-commit sidebar tags keep one sidebar.navigate execution/operation. Their
// cursor and object read use the same prepared publisher as tag.open.
func (a *App) resolveSidebarTag(args uiCommandArgs) (*tagOpenIntent, error) {
	if args.Direction != "activate" {
		return nil, nil
	}
	s := a.current()
	if s == nil || s.current() == nil {
		return nil, fmt.Errorf("请先打开仓库")
	}
	key := args.Target
	if key == "" {
		key = s.current().sidebar.Cursor()
	}
	rows, _ := a.sidebarRowsSnapshot(s)
	for _, row := range rows {
		if sidebarRowKey(row) != key || row.Kind != "tag" || row.Header || row.Folder || referenceHasHistory(s, row.Target) {
			continue
		}
		v, err := a.resolveTagIntent(uiCommandArgs{Target: row.Target, Repository: s.repo.Identity(), Page: s.current().id, Worktree: s.repo.Path})
		if err == nil {
			v.sideKey = key
		}
		return v, err
	}
	return nil, nil
}

func (a *App) tagReadGuard(v *tagOpenIntent, generation *uint64) commandKernelGuard {
	if v == nil || v.owner == nil || v.destination == nil || v.owner.unavailable != nil || v.origin.repo.Location() != v.location {
		return commandKernelGuard{}
	}
	p := v.destination
	if p.kind != "tag" || p.sourceRev != v.object || p.draft.Text() != v.name || p.repo.Location() != v.location {
		return commandKernelGuard{}
	}
	g := a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: p})
	if generation != nil {
		g.Requests = []commandKernelRequestFence{{Lane: "tag-read", Generation: *generation}}
	}
	return g
}

func tagObjectValue(info *gitread.TagInfo) *commandKernelObject {
	if info == nil {
		return nil
	}
	typ := info.TargetType
	if info.Annotated {
		typ = "tag"
	}
	return &commandKernelObject{OID: info.OID, Type: typ, Target: info.Target, TargetType: info.TargetType, Annotated: info.Annotated}
}

func (a *App) newTagExecution(result UICommandResult, v *tagOpenIntent) (*uiCommandExecution, error) {
	var binding *gitread.Binding
	var err error
	v.created = v.destination == nil
	if v.created {
		binding, err = a.bindingForTask(a.executionForLocation(v.location))
		if err != nil {
			return nil, err
		}
		v.destination = newPage(v.origin.repo, "Tag · "+refLabel(v.name), "tag")
		v.destination.sourceRev, v.destination.draft = v.object, v.destination.draft.WithText(v.name)
	}
	v.pageGuard = a.historyOwnerGuard(v.owner, v.destination)
	target := commandKernelTarget{Owner: v.originGuard.Owner, Reference: v.name, Revision: v.object, ObjectIDs: []string{v.object}, DestinationPageID: v.destination.id, Object: tagObjectValue(v.destination.tag)}
	k, err := startCommandKernel(context.Background(), commandKernelStart{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.originGuard, Target: target, Binding: binding})
	if err != nil {
		return nil, err
	}
	e := &uiCommandExecution{result: result, kernel: k, tag: v}
	k.onTerminal = func() { v.owner = nil; v.origin = nil; v.destination = nil }
	return e, nil
}

func (a *App) applyTagOpen(e *uiCommandExecution) error {
	v := e.tag
	live := a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: v.origin})
	if !v.originGuard.matches(live) || v.origin.repo.Location() != v.location {
		return fmt.Errorf("标签目标已失效")
	}
	s, p := v.owner, v.destination
	if !v.created && !v.pageGuard.matches(a.tagReadGuard(v, nil)) {
		return fmt.Errorf("标签目标已失效")
	}
	opening, err := a.preparePageOpen(s, v.origin, pageOpenPlan{destination: p, create: v.created, activate: v.activate})
	if err != nil {
		return err
	}
	if v.activate {
		a.cancelKeyboardTransfer()
		cancelResultOpen(s)
		s.workJob.stop()
		s.locateJob.stop()
	}
	before, after := e.kernel.result.Target.clone(), e.kernel.result.Target.clone()
	if v.created {
		before.DestinationPageID, before.Object = "", nil
	}
	after.Object = tagObjectValue(p.tag)
	kind := "tag.page.reused"
	if v.created {
		kind = "tag.page.created"
	} else if v.activate {
		kind = "tag.page.activated"
	}
	facts := []commandKernelEffect{{Kind: kind, Before: before, After: after}}
	if v.sideKey != "" {
		old, next := before.clone(), before.clone()
		old.Reference, next.Reference = v.origin.sidebar.Cursor(), v.sideKey
		facts = append(facts, commandKernelEffect{Kind: "sidebar.cursor.applied", Before: old, After: next})
	}
	if err := e.kernel.commit(live, facts, func() UIStateToken {
		opening.install()
		if v.sideKey != "" {
			context := sidebarContext(s, v.origin)
			v.origin.sidebarRows = a.sideRows(&context)
			for i, row := range v.origin.sidebarRows {
				if sidebarRowKey(row) == v.sideKey {
					v.origin.sideCursor = i
					v.origin.sidebar = v.origin.sidebar.WithCursor(v.sideKey)
					break
				}
			}
		}
		return a.uiStateToken()
	}); err != nil {
		return err
	}
	if !v.created {
		// Reusing a pending or failed page only activates it. It neither claims
		// that producer's read nor implicitly retries it (refresh stays explicit).
		if p.tag != nil {
			a.rememberTagPage(s, p)
		}
		return nil
	}
	a.withLocationBinding(e, func() { a.loadTag(p, true) })
	return nil
}

func (a *App) commitTagLoaded(e *uiCommandExecution, info gitread.TagInfo) error {
	v, p := e.tag, e.tag.destination
	before := e.kernel.result.Target.clone()
	before.Owner, before.Object = v.pageGuard.Owner, tagObjectValue(p.tag)
	after := before.clone()
	after.Object = tagObjectValue(&info)
	task := a.commands.activeTask
	if task == nil || task.execution != e {
		return fmt.Errorf("标签读取任务已失效")
	}
	return task.kernel.commit(a.tagReadGuard(v, &p.historyJob.seq), []commandKernelEffect{{Kind: "tag.loaded", Before: before, After: after}}, func() UIStateToken {
		p.tag = &info
		return a.uiStateToken()
	})
}

type UITagState struct {
	Name      string               `json:"name"`
	Revision  string               `json:"revision"`
	Loaded    bool                 `json:"loaded"`
	Object    *commandKernelObject `json:"object,omitempty"`
	RequestID string               `json:"requestId,omitempty"`
}

func tagUIState(p *page) *UITagState {
	if p.kind != "tag" {
		return nil
	}
	v := &UITagState{Name: p.draft.Text(), Revision: p.sourceRev, Loaded: p.tag != nil, Object: tagObjectValue(p.tag)}
	if c := p.historyJob.command; p.historyJob.busy && c != nil && c.execution.tag != nil && c.execution.tag.destination == p && c.execution.kernel.running() {
		v.RequestID = c.execution.result.RequestID
	}
	return v
}
