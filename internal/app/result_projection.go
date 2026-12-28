package app

// Cross-feature coordination. Bind result rows and selection tokens to the active page and
// its current projection.

import (
	"fmt"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/rowset"
)

type resultProjectionIdentity struct {
	blame                 rowset.Identity[gitread.BlameLine]
	match                 rowset.Identity[gitread.Match]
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
	var b rowset.Identity[gitread.BlameLine]
	var m rowset.Identity[gitread.Match]
	chosen := p.search.Marked()
	n, row := p.search.Count(), p.search.Row()
	if p.Kind() == pagekind.Blame {
		n, row = p.blame.Count(), p.blame.Row()
		b = p.blame.Identity()
	} else {
		m = p.search.Identity()
	}
	if v.projection == 0 || v.blame != b || v.match != m || v.kind != p.Kind() || v.revision != p.SourceRevision() || v.path != p.CurrentPath() || v.count != n || v.generation != p.primaryJob.Seq {
		v.blame, v.match, v.kind, v.revision, v.path, v.count, v.generation = b, m, p.Kind(), p.SourceRevision(), p.CurrentPath(), n, p.primaryJob.Seq
		v.projection++
		v.selection = 0
	}
	if v.selection == 0 || v.modelRow != row || v.modelRevision != chosen.Revision() {
		v.selection++
		v.modelRow, v.modelRevision = row, chosen.Revision()
		if p.Kind() != pagekind.Blame {
			v.value = p.search.Summary(p.SourceRevision())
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
