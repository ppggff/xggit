package app

import (
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
)

func (p *page) draftIsExpression() bool {
	d := p.draft
	return searchterm.IsExpression(searchterm.KindID(d.Kind()), d.Text(), d.Regexp())
}

// shownHistorySearch is the search the page displays: the field's text, or the
// applied search while the field holds something that is not a plain search.
// It describes the page for undo and snapshots. Reads never start from it.
func shownHistorySearch(p *page) (text, kind string, regexp bool) {
	d, q := p.draft, p.query
	if p.draftIsExpression() || q.Kind == gitread.ExpressionKind && d.Kind() != gitread.ExpressionKind || d.Kind() == "提交 ID / 引用" || d.Kind() == "版本代码" {
		return q.Text, q.Kind, q.Regexp
	}
	return d.Text(), d.Kind(), d.Regexp()
}
