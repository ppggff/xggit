package app

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// Bounded object identity, never an annotation/body or an Undo payload.
type objectSummary struct {
	OID        string `json:"oid"`
	Type       string `json:"type"`
	Target     string `json:"target"`
	TargetType string `json:"targetType"`
	Annotated  bool   `json:"annotated"`
}

var objectFact = cmdkernel.NewFact[objectSummary](380, "object")

type tagOpenIntent struct {
	owner                  *session
	origin, destination    *page
	originGuard, pageGuard cmdkernel.Guard
	name, object, location string
	sideKey                string
	created, activate      bool
}

func tagOf(e *cmdexec.Execution) *tagOpenIntent { return cmdexec.ValueOf[tagOpenIntent](e) }

func (a *App) resolveTagIntent(args cmdexec.Args) (*tagOpenIntent, error) {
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
func (a *App) resolveSidebarTag(args cmdexec.Args) (*tagOpenIntent, error) {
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
		v, err := a.resolveTagIntent(cmdexec.Args{Target: row.Target, Repository: s.repo.Identity(), Page: s.current().id, Worktree: s.repo.Path})
		if err == nil {
			v.sideKey = key
		}
		return v, err
	}
	return nil, nil
}

func (a *App) tagReadGuard(v *tagOpenIntent, generation *uint64) cmdkernel.Guard {
	if v == nil || v.owner == nil || v.destination == nil || v.owner.unavailable != nil || v.origin.repo.Location() != v.location {
		return cmdkernel.Guard{}
	}
	p := v.destination
	if p.kind != pagekind.Tag || p.sourceRev != v.object || p.tagName != v.name || p.repo.Location() != v.location {
		return cmdkernel.Guard{}
	}
	g := a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: p})
	if generation != nil {
		g.Requests = []cmdkernel.RequestFence{{Lane: "tag-read", Generation: *generation}}
	}
	return g
}

func tagObjectValue(info *gitread.TagInfo) *objectSummary {
	if info == nil {
		return nil
	}
	typ := info.TargetType
	if info.Annotated {
		typ = "tag"
	}
	return &objectSummary{OID: info.OID, Type: typ, Target: info.Target, TargetType: info.TargetType, Annotated: info.Annotated}
}

func (a *App) newTagExecution(result cmdexec.Result, v *tagOpenIntent) (*cmdexec.Execution, error) {
	var binding *gitread.Binding
	var err error
	v.created = v.destination == nil
	if v.created {
		binding, err = a.bindingForTask(a.executionForLocation(v.location))
		if err != nil {
			return nil, err
		}
		v.destination = newPage(v.origin.repo, "Tag · "+refLabel(v.name), pagekind.Tag)
		v.destination.pageState = v.destination.withRevision(v.object)
		v.destination.nameTag(v.name)
	}
	v.pageGuard = a.historyOwnerGuard(v.owner, v.destination)
	target := cmdkernel.Target{Owner: v.originGuard.Owner, Reference: v.name, Revision: v.object, ObjectIDs: []string{v.object}, DestinationPageID: v.destination.id, Facts: cmdkernel.Facts{objectFact.Of(tagObjectValue(v.destination.tag))}}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.originGuard, Target: target, Binding: binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.owner = nil; v.origin = nil; v.destination = nil }
	return e, nil
}

func (a *App) applyTagOpen(e *cmdexec.Execution) error {
	v := tagOf(e)
	live := a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: v.origin})
	if !v.originGuard.Matches(live) || v.origin.repo.Location() != v.location {
		return fmt.Errorf("标签目标已失效")
	}
	s, p := v.owner, v.destination
	if !v.created && !v.pageGuard.Matches(a.tagReadGuard(v, nil)) {
		return fmt.Errorf("标签目标已失效")
	}
	opening, err := a.preparePageOpen(s, v.origin, pageOpenPlan{destination: p, create: v.created, activate: v.activate})
	if err != nil {
		return err
	}
	if v.activate {
		a.cancelKeyboardTransfer()
		cancelResultOpen(s)
		s.workJob.Stop()
		s.locateJob.Stop()
	}
	before, after := e.Kernel.Result.Target.Clone(), e.Kernel.Result.Target.Clone()
	if v.created {
		before.DestinationPageID = ""
		objectFact.Set(&before, nil)
	}
	objectFact.Set(&after, tagObjectValue(p.tag))
	kind := "tag.page.reused"
	if v.created {
		kind = "tag.page.created"
	} else if v.activate {
		kind = "tag.page.activated"
	}
	facts := []cmdkernel.Effect{{Kind: kind, Before: before, After: after}}
	if v.sideKey != "" {
		old, next := before.Clone(), before.Clone()
		old.Reference, next.Reference = v.origin.sidebar.Cursor(), v.sideKey
		facts = append(facts, cmdkernel.Effect{Kind: "sidebar.cursor.applied", Before: old, After: next})
	}
	if err := e.Kernel.Commit(live, facts, func() cmdkernel.StateToken {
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

func (a *App) commitTagLoaded(e *cmdexec.Execution, info gitread.TagInfo) error {
	v, p := tagOf(e), tagOf(e).destination
	before := e.Kernel.Result.Target.Clone()
	before.Owner = v.pageGuard.Owner
	objectFact.Set(&before, tagObjectValue(p.tag))
	after := before.Clone()
	objectFact.Set(&after, tagObjectValue(&info))
	task := a.commands.activeTask
	if task == nil || task.Execution != e {
		return fmt.Errorf("标签读取任务已失效")
	}
	return task.Kernel.Commit(a.tagReadGuard(v, &p.primaryJob.Seq), []cmdkernel.Effect{{Kind: "tag.loaded", Before: before, After: after}}, func() cmdkernel.StateToken {
		p.tag = &info
		return a.uiStateToken()
	})
}

type UITagState struct {
	Name      string         `json:"name"`
	Revision  string         `json:"revision"`
	Loaded    bool           `json:"loaded"`
	Object    *objectSummary `json:"object,omitempty"`
	RequestID string         `json:"requestId,omitempty"`
}

func tagUIState(p *page) *UITagState {
	if p.kind != pagekind.Tag {
		return nil
	}
	v := &UITagState{Name: p.tagName, Revision: p.sourceRev, Loaded: p.tag != nil, Object: tagObjectValue(p.tag)}
	if c := p.primaryJob.Command; p.primaryJob.Busy && c != nil && tagOf(c.Execution) != nil && tagOf(c.Execution).destination == p && c.Execution.Kernel.Running() {
		v.RequestID = c.Execution.Result.RequestID
	}
	return v
}
