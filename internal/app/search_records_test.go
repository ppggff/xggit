package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestIdentitySearchKeepsAppliedScopeAndUsesLiteralEmail(t *testing.T) {
	s := navFixture().current()
	p := s.current()
	p.timeline = p.timeline.WithQuery(gitread.Query{Tips: []string{strings.Repeat("a", 40)}, Exact: []string{strings.Repeat("b", 40)}, Kind: "提交信息", Text: "old", Path: "src", Since: "2026-01-01", Filters: []gitread.HistoryFilter{{Path: "docs"}}, Regexp: true})
	co := gitread.Commit{Author: "Same"}.WithIdentity(gitread.CommitIdentity{Email: "a+b@example.test", Committer: "Builder", CommitterEmail: "build@example.test"})
	q, author := prepareIdentitySearch(s, p, co, "作者", true, nil)
	if author.Text != "<a+b@example.test>" || author.Kind != "作者" || author.Regexp {
		t.Fatal(author)
	}
	if q == p || q.timeline.Draft().Text() != "<a+b@example.test>" || q.timeline.Draft().Regexp() || q.timeline.Query().Path != "src" || q.timeline.Query().Since != "2026-01-01" || !reflect.DeepEqual(q.timeline.Query().Exact, p.timeline.Query().Exact) || len(q.timeline.Query().Filters) != 1 {
		t.Fatal(q)
	}
	if p.timeline.Draft().Text() == q.timeline.Draft().Text() {
		t.Fatal("new tab modified source")
	}
	{
		nextQuery := q.timeline.Query()
		nextQuery.Tips[0] = "changed"
		q.timeline = q.timeline.WithQuery(nextQuery)
	}
	if p.timeline.Query().Tips[0] == "changed" {
		t.Fatal("shared scope")
	}
	q, committer := prepareIdentitySearch(s, p, co, "提交者", false, nil)
	if committer.Text != "<build@example.test>" || committer.Kind != "提交者" || committer.Regexp {
		t.Fatal(committer)
	}
	next := q.nextHistory
	var request history.WindowInput
	next.TakeTarget(&request, next.TakeSearch())
	if q != p || q.timeline.Draft().Text() != "<build@example.test>" || q.timeline.Draft().Kind() != "提交者" || !request.RecordSearch {
		t.Fatal(q)
	}
	if searchterm.Identity("Same", "") != "Same" {
		t.Fatal("missing email fallback")
	}
}

func TestIdentityMenuIntentPublishesActualQueryAndKeepsSource(t *testing.T) {
	for _, newTab := range []bool{false, true} {
		a, p, wait := readingFixture(t)
		s := a.current()
		before := a.commands.Len()
		oldQuery := p.timeline.Query().Clone()
		mode := "current"
		if newTab {
			mode = "new"
		}
		a.invokePageCommand("identity.search", "menu", s, p, focusExample{Kind: "author", Query: cmdexec.Text(searchterm.Identity(p.Commit().Author, p.Commit().Identity().Email)), Name: p.Commit().Author, Mode: mode})
		if a.commands.Len() != before+1 {
			t.Fatal("identity menu did not admit one formal intent")
		}
		r, _ := a.UICommandResult(a.commands.LatestID())
		r = wait(r)
		target := s.current()
		if r.Status != "completed" || r.CommandID != "identity.search" || target.timeline.Query().Text != "<reading@example.test>" || target.timeline.Len() == 0 || len(r.Receipts) == 0 || !retainedCommandRecord(t, a, r.ActionID).AfterApplied {
			t.Fatal("identity intent did not apply real query/body", r.Status, r.Error, target.timeline.Query())
		}
		if newTab && (target == p || !reflect.DeepEqual(p.timeline.Query(), oldQuery)) || !newTab && target != p {
			t.Fatalf("identity target/source changed: new=%v same=%v before=%#v after=%#v", newTab, target == p, oldQuery, p.timeline.Query())
		}
	}
}
func TestSearchRecordsDeduplicateBoundAndKeepFavoritesAcrossReload(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	r := &gitread.Repo{Path: "/repo", Common: "/repo/.git"}
	first := search.Record{Worktree: r.Path, Mode: "history", Query: gitread.Query{Text: "first", Kind: "作者", Tips: []string{"tip"}}}
	a.rememberSearch(r, first)
	id := a.prefs.Searches[r.Common][0].ID
	a.sessions = workspacenav.Of(&session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history"))})
	preferenceRun(t, a, "search.record.manage", preferenceExample{Mode: "star", Target: id})
	for i := 0; i < 35; i++ {
		v := first
		v.Query.Text = fmt.Sprint(i)
		a.rememberSearch(r, v)
	}
	if len(a.prefs.Searches[r.Common]) != 31 {
		t.Fatal("bound dropped favorite", len(a.prefs.Searches[r.Common]))
	}
	a.rememberSearch(r, first)
	if len(a.prefs.Searches[r.Common]) != 31 || !a.prefs.Searches[r.Common][0].Starred || a.prefs.Searches[r.Common][0].ID != id {
		t.Fatal("duplicate or lost star")
	}
	first.Query.Tips[0] = "changed"
	if a.prefs.Searches[r.Common][0].Query.Tips[0] != "tip" {
		t.Fatal("scope mutated")
	}
	loaded := &App{}
	loaded.load()
	if len(loaded.prefs.Searches[r.Common]) != 31 || !loaded.prefs.Searches[r.Common][0].Starred {
		t.Fatal("reload lost searches")
	}
	loaded.sessions = workspacenav.Of(&session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history"))})
	preferenceRun(t, loaded, "search.record.manage", preferenceExample{Mode: "delete", Target: id})
	if len(loaded.prefs.Searches[r.Common]) != 30 {
		t.Fatal("delete")
	}
	other := &gitread.Repo{Path: "/other", Common: "/other/.git"}
	a.rememberSearch(other, search.Record{Worktree: "/other", Query: gitread.Query{Text: "other"}})
	if len(a.prefs.Searches[r.Common]) != 31 || len(a.prefs.Searches[other.Common]) != 1 {
		t.Fatal("repo isolation")
	}
}
func TestRecordedSearchReplaysFrozenQueryAndVersion(t *testing.T) {
	r := &gitread.Repo{Path: "/repo", Common: "/repo/.git"}
	s := &session{repo: r}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	p := newPage(r, "", "revision")
	p.timeline = p.timeline.WithQuery(gitread.Query{Tips: []string{"version"}, Exact: []string{"id"}, Text: "old", Kind: "作者", Regexp: true, Path: "src", Filters: []gitread.HistoryFilter{{Path: "docs", Since: "2026-01-01"}}})
	v := makeSearchRecord(s, p, p.timeline.Query(), false)
	q := prepareRecordedSearch(r, v)
	if q.Kind() != "revision" || q.timeline.Draft().Text() != "old" || !q.timeline.Draft().Regexp() || !reflect.DeepEqual(q.timeline.Query().Filters, v.Query.Filters) || q.timeline.Query().Tips[0] != "version" {
		t.Fatal(q)
	}
	changed := v
	changed.Query = v.Query.Whole()
	changed.Query.Tips[0] = "different"
	if changed.Identified().ID == v.ID {
		t.Fatal("scope omitted from ID")
	}
	p.installPageState(p.WithRevision("WORKTREE"))
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("code").WithRegexp(true))
	v = makeSearchRecord(s, p, gitread.Query{Text: "code", Regexp: true}, true)
	q = prepareRecordedSearch(r, v)
	if q.Kind() != "search" || q.SourceRevision() != "WORKTREE" || q.timeline.Draft().Text() != "code" || !q.timeline.Draft().Regexp() {
		t.Fatal(q)
	}
}
func TestSearchRecordPanelFitsAndSupportsFavoriteAndFilter(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	for _, locale := range []string{"zh-Hans", "en"} {
		a := navFixture()
		s := a.current()
		p := s.current()
		a.rememberSearch(p.repo, search.Record{Mode: "history", Worktree: p.repo.Path, Scope: "main @ abcdef", Query: gitread.Query{Kind: "作者", Text: "Alice"}})
		tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 360, 500)
		tt.SetLocale(locale)
		if err := tt.Click(localize(locale, "搜索记录与收藏")); err != nil {
			t.Fatal(err)
		}
		if _, ok := tt.Find(localize(locale, "执行搜索：") + "Alice"); !ok {
			t.Fatal("missing saved search")
		}
		if err := tt.Click(localize(locale, "收藏搜索")); err != nil {
			t.Fatal(err)
		}
		if !a.prefs.Searches[p.repo.Identity()][0].Starred {
			t.Fatal("favorite not saved")
		}
		if err := tt.Click(localize(locale, "筛选搜索记录")); err != nil {
			t.Fatal(err)
		}
		tt.Type("missing")
		if _, ok := tt.Find(localize(locale, "没有匹配的记录")); !ok {
			t.Fatal("filter ignored")
		}
		if err := tt.Click(localize(locale, "清除搜索记录过滤")); err != nil {
			t.Fatal(err)
		}
		if _, ok := tt.Find(localize(locale, "执行搜索：") + "Alice"); !ok {
			t.Fatal("filter clear lost record")
		}
	}
}

func TestSearchToolbarAndGeneratedTitlesAcrossLocalesAndWidths(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, width := range []int{500, 760, 1100} {
			a := navFixture()
			a.prefs.Language = locale
			s := a.current()
			p := s.current()
			p.timeline = p.timeline.WithQuery(gitread.Query{Kind: "作者", Text: "Alice"})
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithKind("作者").WithText("Alice"))
			tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, width, 500)
			tt.SetLocale(locale)
			for _, label := range []string{"历史搜索", "搜索记录与收藏", "更多"} {
				b, ok := tt.Find(localize(locale, label))
				if !ok || b.X < 0 || b.X+b.W > float32(width)+1 || b.W < 18 {
					t.Fatal(locale, width, label, b)
				}
			}
		}
	}
	a := &App{prefs: defaults()}
	a.prefs.Language = "en"
	for _, tc := range []struct{ kind, title, want string }{{"revision", "作者 · 中文姓名", "Author · 中文姓名"}, {"revision", "结果选集 · 2", "Result Selection · 2"}, {"artifact", "提交 Patch · abc", "Commit Patch · abc"}} {
		if got := a.pageTitle(newPage(nil, tc.title, pagekind.Kind(tc.kind))); got != tc.want {
			t.Fatal(got, tc.want)
		}
	}
}
