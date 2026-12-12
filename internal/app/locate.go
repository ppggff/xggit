package app

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/graph"
)

func revealCommit(p *page, id string) bool {
	// Most reference jumps already have a visible row. Reuse its geometry;
	// rebuilding a full wide graph here would block the UI on every jump.
	selectRow := func(i int) bool {
		p.selected.Clear()
		p.selected.Add(id)
		p.row = i
		p.hiddenGraphCursor = ""
		p.revealHistoryRow(i, ui.Center)
		return true
	}
	for i, row := range p.graph.Rows {
		if row.Commit.OID == id {
			return selectRow(i)
		}
	}
	found := false
	for _, c := range p.commits {
		if c.OID == id {
			found = true
			break
		}
	}
	if !found {
		return false
	}
	var index *graph.FoldIndex
	for merge, on := range p.folds {
		if !on {
			continue
		}
		if index == nil {
			index = graph.NewFoldIndex(p.commits)
		}
		if index.Foldable(merge)[id] {
			delete(p.folds, merge)
		}
	}
	p.graph = graph.BuildPublished(p.commits, p.folds)
	for i, row := range p.graph.Rows {
		if row.Commit.OID == id {
			return selectRow(i)
		}
	}
	return false
}

// Explicit location supersedes the saved row/file on a lazily restored history.
// Clear it before activation, so workspace cannot start a second restoration.
func clearRestoreForLocatedCommit(p *page) {
	p.historyJob.stop()
	p.restore = nil
	p.restoreIdentity = nil
	p.restoreDetail = nil
	p.restoreFile = ""
}
