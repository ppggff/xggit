package app

import (
	"fmt"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

type resultProjectionIdentity struct {
	blame                 *gitread.BlameLine
	match                 *gitread.Match
	kind                  pagekind.Kind
	revision, path        string
	count                 int
	generation            uint64
	projection, selection uint64
	modelRow              int
	modelRevision         uint64
	value                 feature.SelectionSummary
}

func resultProjection(p *page) *resultProjectionIdentity {
	v := &p.resultIdentity
	p.commandIdentity()
	var b *gitread.BlameLine
	var m *gitread.Match
	matches, chosen := p.search.Matches(), p.search.Marked()
	n, row := len(matches), p.search.Row()
	if p.kind == pagekind.Blame {
		n, row = len(p.blame.Lines()), p.blame.Row()
		if n > 0 {
			b = &p.blame.Lines()[0]
		}
	} else if n > 0 {
		m = &matches[0]
	}
	if v.projection == 0 || v.blame != b || v.match != m || v.kind != p.kind || v.revision != p.sourceRev || v.path != p.currentPath || v.count != n || v.generation != p.primaryJob.Seq {
		v.blame, v.match, v.kind, v.revision, v.path, v.count, v.generation = b, m, p.kind, p.sourceRev, p.currentPath, n, p.primaryJob.Seq
		v.projection++
		v.selection = 0
	}
	if v.selection == 0 || v.modelRow != row || v.modelRevision != chosen.Revision() {
		v.selection++
		v.modelRow, v.modelRevision = row, chosen.Revision()
		if p.kind != pagekind.Blame {
			v.value = p.search.Summary(p.sourceRev)
		}
	}
	return v
}
func resultProjectionToken(p *page) string {
	v := resultProjection(p)
	return fmt.Sprintf("result:%d:%d", p.commandInstance, v.projection)
}
func resultSelectionToken(p *page) string {
	v := resultProjection(p)
	return fmt.Sprintf("result-selection:%d:%d:%d", p.commandInstance, v.projection, v.selection)
}
