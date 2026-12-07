package app

import (
	"testing"
	"xggit/internal/gitread"
)

func TestActionSearchPreservesHistoryFilter(t *testing.T) {
	for _, kind := range []string{"提交 ID / 引用", "版本代码"} {
		p := newPage(&gitread.Repo{Path: "/repo"}, "history", "history")
		p.query = gitread.Query{Kind: "作者", Text: "Alice"}
		p.queryKind, p.queryText = kind, "abcdef"
		text, k := historySearchInputs(p)
		if text != "Alice" || k != "作者" {
			t.Fatal("action became a history filter")
		}
		saved := capturePage(p)
		q := newPage(p.repo, "history", "history")
		applyPageInputs(q, saved)
		text, k = historySearchInputs(q)
		if q.queryKind != kind || q.queryText != "abcdef" || text != "Alice" || k != "作者" {
			t.Fatal("restore mixed action and applied query")
		}
	}
}

func TestSearchRegexpInputAndAppliedHistoryRemainIndependent(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.query = gitread.Query{Kind: "作者", Text: "Alice", Regexp: true}
	p.queryKind = "版本代码"
	p.queryText = "code.*"
	p.searchRegexp = false
	saved := capturePage(p)
	if !saved.Query.Regexp || saved.SearchRegexp {
		t.Fatal("action changed applied search semantics")
	}
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	if q.searchRegexp || !historySearchRegexp(q) {
		t.Fatal("regex restore mixed input and history")
	}
	p.queryKind = "提交信息"
	p.searchRegexp = false
	if historySearchRegexp(p) {
		t.Fatal("ordinary search ignored draft option")
	}
}
