package app

import (
	"maps"
	"xggit/internal/workspacesnapshot"
)

// One instance per page. The mount version changes when an existing native
// editor or discussion surface stops representing the same target.
type pageCollaborationState struct {
	collaboration    pageDiscussionState
	todo, legacyTodo *todoPageState
	mountVersion     uint64
	todoFindRevision uint64
}

// Each Todo tab owns its list. Discussion panels on other kinds of pages
// share the editing and discussion semantics without acquiring a Todo list.
type todoPageState struct {
	Find                                 workspacesnapshot.AppListFind
	FindReveal                           uint64
	Selected, Query, Filter, Tag, Branch string
	Scroll, ListScroll                   float32
}

type pageDiscussionState struct {
	Editing, Thread               string
	Open                          bool
	Expanded, Collapsed           map[string]bool
	Positions                     map[string]float32
	DiscussionReading             map[string]workspacesnapshot.AppDiscussionPosition
	HistoryOpen                   bool
	HistoryThread, HistoryConfirm string
	HistoryConfirmRevision        uint64
}

func (p *pageCollaborationState) todoListValue() todoPageState {
	if p.todo != nil {
		return *p.todo
	}
	return todoPageState{}
}

// collaborationView is the existing flat command/query and workspace v2
// contract. Runtime ownership is split at this boundary.
func (p *pageCollaborationState) collaborationValue() collaborationView {
	d, t := p.collaboration, p.todoListValue()
	return cloneCollaborationView(collaborationView{
		Editing: d.Editing, Thread: d.Thread, Open: d.Open, Expanded: d.Expanded, Collapsed: d.Collapsed,
		Positions: d.Positions, DiscussionReading: d.DiscussionReading, HistoryOpen: d.HistoryOpen,
		HistoryThread: d.HistoryThread, HistoryConfirm: d.HistoryConfirm, HistoryConfirmRevision: d.HistoryConfirmRevision,
		Selected: t.Selected, Query: t.Query, Filter: t.Filter, Tag: t.Tag, Branch: t.Branch,
		Find: t.Find, FindReveal: t.FindReveal,
		Scroll: t.Scroll, ListScroll: t.ListScroll,
	})
}

func (v collaborationView) todoListValue() todoPageState {
	return todoPageState{Selected: v.Selected, Query: v.Query, Filter: v.Filter, Tag: v.Tag,
		Find: v.Find, FindReveal: v.FindReveal,
		Branch: v.Branch, Scroll: v.Scroll, ListScroll: v.ListScroll}
}

func (p *pageCollaborationState) replacesCollaborationMount(v collaborationView) bool {
	old := p.collaboration
	return old.Editing != v.Editing || p.todoListValue().Selected != v.Selected || old.Thread != v.Thread || old.Open != v.Open || old.HistoryOpen != v.HistoryOpen || old.HistoryThread != v.HistoryThread || old.HistoryConfirm != v.HistoryConfirm || old.HistoryConfirmRevision != v.HistoryConfirmRevision || !maps.Equal(old.Expanded, v.Expanded) || !maps.Equal(old.Collapsed, v.Collapsed)
}

func (p *pageCollaborationState) installCollaborationView(v collaborationView) {
	v = cloneCollaborationView(v)
	if p.replacesCollaborationMount(v) {
		p.mountVersion++
	}
	p.collaboration = pageDiscussionState{
		Editing: v.Editing, Thread: v.Thread, Open: v.Open, Expanded: v.Expanded, Collapsed: v.Collapsed,
		Positions: v.Positions, DiscussionReading: v.DiscussionReading, HistoryOpen: v.HistoryOpen,
		HistoryThread: v.HistoryThread, HistoryConfirm: v.HistoryConfirm, HistoryConfirmRevision: v.HistoryConfirmRevision,
	}
	if p.todo != nil {
		old, next := *p.todo, v.todoListValue()
		if old.Find != next.Find || old.Query != next.Query || old.Filter != next.Filter || old.Tag != next.Tag || old.Branch != next.Branch {
			p.todoFindRevision++
		}
		*p.todo = next
	}
}

func (p *pageCollaborationState) finishEditor(selected string) {
	view := p.collaborationValue()
	view.Editing = ""
	if selected != "" && p.todo != nil {
		view.Selected = selected
	}
	p.installCollaborationView(view)
}

func (p *pageCollaborationState) selectTodoEntry(target string) {
	v := p.collaborationValue()
	v.selectEntry(target)
	p.installCollaborationView(v)
}

func (p *pageCollaborationState) selectTodoComment(entry, comment string) {
	view := p.collaborationValue()
	key := "todo:" + entry
	if view.Expanded == nil {
		view.Expanded = map[string]bool{}
	}
	if view.DiscussionReading == nil {
		view.DiscussionReading = map[string]workspacesnapshot.AppDiscussionPosition{}
	}
	view.Expanded[key] = true
	view.DiscussionReading[key] = workspacesnapshot.AppDiscussionPosition{RowKey: "comment/" + comment}
	p.installCollaborationView(view)
}

func (p *pageCollaborationState) savedCollaborationView() collaborationView {
	v := p.collaborationValue()
	v.FindReveal = 0
	if old := p.legacyTodo; old != nil {
		v.Selected, v.Query, v.Filter, v.Tag, v.Branch = old.Selected, old.Query, old.Filter, old.Tag, old.Branch
		v.Scroll, v.ListScroll = old.Scroll, old.ListScroll
	}
	return v
}

func (p *pageCollaborationState) restoreCollaborationView(v collaborationView) {
	v.FindReveal = 0
	p.installCollaborationView(v)
	p.legacyTodo = nil
	if t := v.todoListValue(); p.todo == nil && t != (todoPageState{}) {
		// Older v2 workspaces could store Todo fields on a history page.
		// Keep them solely for round-trip compatibility with those readers.
		p.legacyTodo = &t
	}
}
