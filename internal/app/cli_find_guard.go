package app

// Cross-feature coordination. Freeze the identity of a live search across page transitions.

import (
	"fmt"

	"xggit/internal/feature/cli"
	"xggit/internal/workspacesnapshot"
)

// Borrow these projections for one owner-thread request. Freezing or
// checking a token does not need counts, previews or public target IDs.
type cliFindGuard struct {
	availability, token string
	input               workspacesnapshot.AppListFind
	rows                historyListProjection
	locate              historyLocateState
	todos               *collaborationProjection
	indexKey            string
}

func (a *App) cliFindGuard(s *session, p *page, g cli.Scope, registered bool) cliFindGuard {
	v := cliFindGuard{availability: a.cliUIFindAvailability(s, p, g, registered)}
	if v.availability != "available" {
		return v
	}
	owner := cli.FindOwner{
		Source: a.historyOwner(s, p), Scene: a.pageMountScene("cli-find", s, p),
		Revision: a.automation.ui.FindRevision(), Steering: a.automation.ui.Steering(),
	}
	if p.notes.HasList() {
		todo := p.todoListValue()
		v.input = todo.Find
		v.todos, v.indexKey = a.todoFindProjection(s, p, todo)
		v.token = owner.TodoToken(a.todoFindSerial, v.todos.Generation(), v.indexKey,
			p.notes.FindRevision(), todo.Find, todo.Query, todo.Filter, todo.Tag, todo.Branch, todo.Selected)
		return v
	}

	v.rows, v.input = p.historyListProjection(), p.activeHistoryFind()
	// A user changing the selected commit invalidates a pending edit. The
	// later delivery of details for that same selection cannot invalidate it.
	table := cli.CommitFindVersion{
		Owner: owner, Rows: v.rows.Key, Selection: p.timeline.Selected().Revision(), Commit: p.CommitID(),
		Cursor: historyGraphCursor(p), Find: v.input, Revision: p.findVersions.Revision(), Reveal: p.historyRevealSerial,
	}
	if v.rows.Mode != "" {
		v.token = table.CompareToken(p.compare.Visiting())
		return v
	}
	if v.input.Enabled {
		v.locate = p.historyLocate()
	}
	v.token = p.cliHistoryFindToken(table, v.locate.Status)
	return v
}

func (p *page) cliHistoryFindToken(table cli.CommitFindVersion, locateStatus string) string {
	return cli.HistoryFindVersion{
		Table: table, Index: fmt.Sprintf("%p", p.historyIndex), Query: p.timeline.NavigationQueryToken(&p.observations().keys), WindowStart: p.timeline.Start(),
		Draft: p.timeline.InputSnapshot(), Editing: p.timeline.Draft().Term(), Follow: p.timeline.Follow(),
		Filter: p.historyFilter().Status, Locate: locateStatus,
		Read: p.primaryJob.Seq, Intent: p.findVersions.Intent(), Background: p.historyBackgroundGeneration(),
	}.Token()
}
