package app

import (
	"testing"
	"xggit/internal/gitread"
)

func TestActionSearchPreservesHistoryFilter(t *testing.T) {
	for _, kind := range []string{"提交 ID / 引用", "版本代码"} {
		p := newPage(&gitread.Repo{Path: "/repo"}, "history", "history")
		p.timeline = p.timeline.WithQuery(gitread.Query{Kind: "作者", Text: "Alice"})
		p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithKind(kind).WithText("abcdef"))
		text, k, _ := p.timeline.ShownSearch()
		if text != "Alice" || k != "作者" {
			t.Fatal("action became a history filter")
		}
		saved := capturePage(p)
		q := newPage(p.repo, "history", "history")
		applyPageInputs(q, saved)
		text, k, _ = q.timeline.ShownSearch()
		if q.timeline.Draft().Kind() != kind || q.timeline.Draft().Text() != "abcdef" || text != "Alice" || k != "作者" {
			t.Fatal("restore mixed action and applied query")
		}
	}
}

func TestSearchRegexpInputAndAppliedHistoryRemainIndependent(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.timeline = p.timeline.WithQuery(gitread.Query{Kind: "作者", Text: "Alice", Regexp: true})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithKind("版本代码").WithText("code.*").WithRegexp(false))
	saved := capturePage(p)
	if !saved.Query.Regexp || saved.SearchRegexp {
		t.Fatal("action changed applied search semantics")
	}
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	if q.timeline.Draft().Regexp() || !shownRegexp(q) {
		t.Fatal("regex restore mixed input and history")
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithKind("提交信息").WithRegexp(false))
	if shownRegexp(p) {
		t.Fatal("ordinary search ignored draft option")
	}
}

func shownRegexp(p *page) bool {
	_, _, on := p.timeline.ShownSearch()
	return on
}
