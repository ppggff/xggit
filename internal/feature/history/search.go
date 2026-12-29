package history

import (
	"fmt"
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/searchterm"
)

// ShownSearch is the text represented by the saved page and Undo.
// A location or code draft has no effect on the applied history.
func (s State) ShownSearch() (text, kind string, re bool) {
	d, q := s.draft, s.query
	if s.DraftIsExpression() || q.Kind == gitread.ExpressionKind && d.Kind() != gitread.ExpressionKind || d.Kind() == "提交 ID / 引用" || d.Kind() == "版本代码" {
		return q.Text, q.Kind, q.Regexp
	}
	return d.Text(), d.Kind(), d.Regexp()
}

// Step returns either a visible selection or a continuation of this window.
// No selection is published until that continuation has supplied its rows.
func (s State) Step(delta int) (id string, load bool, err error) {
	if s.Visible() == 0 {
		return "", false, fmt.Errorf("当前页面没有搜索结果")
	}
	row := s.row + delta
	if row >= s.Visible() && delta > 0 && s.more {
		return "", true, nil
	}
	if s.row < 0 {
		row = 0
	}
	return s.VisibleID(max(0, min(s.Visible()-1, row))), false, nil
}
func (s State) ExactQuery(commits []gitread.Commit) gitread.Query {
	q := gitread.Query{Order: s.query.Order}
	for _, co := range commits {
		q.Exact = append(q.Exact, co.OID)
	}
	q.Tips = slices.Clone(q.Exact)
	return q
}
func (s State) Highlights(field string) bool {
	kind := s.query.Kind
	return kind == "提交" || kind == "提交信息" && field == "subject" || kind == "作者" && field == "author"
}

func Identity(co gitread.Commit, kind string) (name, text string) {
	id := co.Identity()
	name, email := co.Author, id.Email
	if kind == "提交者" {
		name, email = id.Committer, id.CommitterEmail
	}
	return name, searchterm.Identity(name, email)
}

// ForIdentity starts an independent tab with the applied reference scope.
// The caller may substitute the revision of a code result as the only tip.
func (s State) ForIdentity(scope Range, tips []string) State {
	s.query = scope.query.Whole()
	s.query.Tips = slices.Clone(tips)
	s.included, s.hidden, s.referenceMode = ActiveFlags(scope.included), ActiveFlags(scope.hidden), scope.mode
	s.follow = s.query.Follow
	return s
}
func IdentityQuery(q gitread.Query, kind, text string) gitread.Query {
	q.Text, q.Kind, q.Regexp = text, kind, false
	return q
}

// A result tab is pinned to the exact chosen commits, not a copy of the
// regular history search. An empty selection does not create a page.
func (s State) SelectionTab(chosen []gitread.Commit) (string, gitread.Query, bool) {
	if len(chosen) == 0 {
		return "", gitread.Query{}, false
	}
	return fmt.Sprintf("结果选集 · %d", len(chosen)), s.ExactQuery(chosen), true
}

type StepTarget struct {
	Commit   string
	Continue bool
}

func (s State) Navigate(delta int) (StepTarget, error) {
	id, more, err := s.Step(delta)
	return StepTarget{Commit: id, Continue: more}, err
}
func (v StepTarget) Request(repo, page string) SelectRequest {
	return SelectRequest{Repository: repo, Page: page, Mode: "replace", Commits: []string{v.Commit}}
}
