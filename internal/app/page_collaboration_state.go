package app

// Cross-feature coordination. The page, Todo navigation and workspace codec all install
// discussion values without replaying commands.

import "xggit/internal/feature/discussion"

type collaborationView = discussion.View
type todoPageState = discussion.List

func (p *page) todoListValue() todoPageState                        { return p.notes.List() }
func (p *page) collaborationValue() collaborationView               { return p.notes.View() }
func (p *page) replacesCollaborationMount(v collaborationView) bool { return p.notes.ReplacesMount(v) }
func (p *page) installCollaborationView(v collaborationView)        { p.notes = p.notes.WithView(v) }
func (p *page) finishEditor(id string)                              { p.notes = p.notes.Finished(id) }
func (p *page) installTodoTarget(v discussion.TodoTarget, created bool) {
	p.notes = p.notes.OpenedTodo(v, created)
}
func (p *page) savedCollaborationView() collaborationView {
	return p.notes.Checkpoint().Save().Collaboration
}
func (p *page) restoreCollaborationView(v collaborationView) {
	p.notes = p.notes.Restored(discussion.Restore(discussion.Saved{Collaboration: v}))
}

func (p *page) installDiscussionState(next discussion.State) { p.notes = next }
