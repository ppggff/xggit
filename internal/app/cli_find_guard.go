package app

// Cross-feature coordination. Freeze the identity of a live search across page transitions.

import (
	"fmt"
	"xggit/internal/feature/cli"

	"xggit/internal/cmdkernel"
	"xggit/internal/historyread"
	"xggit/internal/workspacesnapshot"
)

// The guard belongs to the foreground list. Its lifetime includes leaving
// and returning to the page, including between frames. The page's reader
// token separately protects show, marks and relative file navigation.
type cliFindOwner struct {
	Source             cmdkernel.Owner
	Scene              string
	Revision, Steering uint64
}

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
	owner := cliFindOwner{
		Source: a.historyOwner(s, p), Scene: a.pageMountScene("cli-find", s, p),
		Revision: a.automation.ui.findRevision, Steering: a.automation.ui.steering,
	}
	if p.notes.HasList() {
		todo := p.todoListValue()
		v.input = todo.Find
		v.todos, v.indexKey = a.todoFindProjection(s, p, todo)
		v.token = cmdkernel.Key([]any{owner, a.todoFindSerial, v.todos.Generation(), v.indexKey,
			p.notes.FindRevision(), todo.Find, todo.Query, todo.Filter, todo.Tag, todo.Branch, todo.Selected})
		return v
	}

	v.rows, v.input = p.historyListProjection(), p.activeHistoryFind()
	// A user changing the selected commit invalidates a pending edit. The
	// later delivery of details for that same selection cannot invalidate it.
	table := cliCommitFindVersion{
		Owner: owner, Rows: v.rows.key, Selection: p.timeline.Selected().Revision(), Commit: p.commit.OID,
		Cursor: historyGraphCursor(p), Find: v.input, Revision: p.historyFindRevision, Reveal: p.historyRevealSerial,
	}
	if v.rows.mode != "" {
		// Comparison rows already identify their endpoints, gap and path.
		v.token = cmdkernel.Key([]any{table, p.compare.Visiting()})
		return v
	}
	if v.input.Enabled {
		v.locate = p.historyLocate()
	}
	v.token = p.cliHistoryFindToken(table, v.locate.status)
	return v
}

type cliCommitFindVersion struct {
	Owner                       cliFindOwner
	Rows, Commit, Cursor        string
	Selection, Revision, Reveal uint64
	Find                        workspacesnapshot.AppListFind
}

func (p *page) cliHistoryFindToken(table cliCommitFindVersion, locateStatus string) string {
	// The same visible rows may be installed over a different full index.
	// Use its identity inside the digest, without traversing its commits.
	return cmdkernel.Key(struct {
		Table                    cliCommitFindVersion
		Index, Query             string
		WindowStart              int
		Draft                    historyread.Inputs
		Editing                  string
		Follow                   bool
		Filter, Locate           string
		Read, Intent, Background uint64
	}{
		Table: table, Index: fmt.Sprintf("%p", p.historyIndex), Query: p.navigationQueryToken(), WindowStart: p.timeline.Start(),
		Draft: historyInputSnapshot(p), Editing: p.timeline.Draft().Term(), Follow: p.timeline.Follow(),
		Filter: p.historyFilter().status, Locate: locateStatus,
		Read: p.primaryJob.Seq, Intent: p.historyFindIntent, Background: p.historyBackgroundGeneration(),
	})
}
