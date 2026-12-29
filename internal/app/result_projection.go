package app

// Cross-feature coordination. Bind result rows and selection tokens to the active page and
// its current projection.

import (
	"xggit/internal/feature/pages"
	"xggit/internal/pagekind"
)

func resultProjection(p *page) pages.ResultIdentity {
	p.commandIdentity()
	rows := pages.ResultRows{Kind: p.Kind(), Revision: p.SourceRevision(), Path: p.CurrentPath(), Generation: p.primaryJob.Seq, Marks: p.search.Marked().Revision()}
	if rows.Kind == pagekind.Blame {
		rows.Blame, rows.Count, rows.Row = p.blame.Identity(), p.blame.Count(), p.blame.Row()
	} else {
		rows.Match, rows.Count, rows.Row = p.search.Identity(), p.search.Count(), p.search.Row()
	}
	return p.resultIdentity.Observe(rows, p.search.Summary)
}

func resultProjectionToken(p *page) string {
	return resultProjection(p).ProjectionToken(p.commandInstance)
}
func resultSelectionToken(p *page) string {
	return resultProjection(p).SelectionToken(p.commandInstance)
}
