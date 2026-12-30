package app

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/navigator"
	"xggit/internal/preferences"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
)

func recentHistoryFixture(t *testing.T, a *App, kind string) navVisit {
	t.Helper()
	s := a.current()
	q := gitread.Query{Tips: []string{s.repo.Head}, Kind: "提交信息", Text: "Second", Order: "topo"}
	switch kind {
	case "author":
		q.Kind, q.Text = "作者", "Reading Fixture"
	case "committer":
		q.Kind, q.Text = "提交者", "reading@example.test"
	case "pickaxe":
		q.Kind, q.Text, q.Path = "代码变更", "new", "other.txt"
	case "regexp":
		q.Text, q.Regexp = "^Sec.*", true
	case "empty":
		q.Text = "no-such-history-message"
	case "exact":
		q.Kind, q.Text = "提交", ""
		q.Exact = []string{s.current().Commit().Parents[0]}
	case "follow":
		q.Kind, q.Text, q.Path, q.Follow = "提交", "", "other.txt", true
	case "legacy-path-date":
		q.Kind, q.Text, q.Path, q.Since, q.Until = "提交", "", "other.txt", "2000-01-01", "2099-01-01"
	case "filters":
		q.Kind, q.Text = "提交", ""
		q.Filters = []gitread.HistoryFilter{{Path: "README.md", Until: "2099-01-01"}, {Path: "other.txt", Since: "2000-01-01"}}
	case "conditions":
		q.Kind, q.Text = gitread.ExpressionKind, gitread.EncodeTerms([]gitread.HistoryTerm{{Kind: "作者", Text: "Reading Fixture"}, {Kind: "提交信息", Text: "Second"}})
	case "path-condition":
		q.Kind, q.Text = gitread.ExpressionKind, gitread.EncodeTerms([]gitread.HistoryTerm{{Kind: "文件路径", Text: "deep/nested/你好 file.go"}})
	case "revision": // Common applied query used by shared interleaving/recovery tests.
	default:
		t.Fatal("unknown fixture", kind)
	}
	p := newPage(s.repo, "提交信息 · stored query", "revision")
	init, err := readRecentHistoryPage(context.Background(), s.repo, navigator.CanonicalQuery(q), preferences.HistoryReadPolicy(a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit))
	if err != nil {
		t.Fatal(err)
	}
	init(p)
	p.installPageState(p.WithTitle("提交信息 · stored query"))
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted closed draft").WithFilter(gitread.HistoryFilter{Path: "../unsubmitted"}))
	// A located/paged window is not part of the target.
	{
		nextQuery := p.timeline.Query()
		nextQuery.Skip, nextQuery.Limit = 37, 1
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	s.pages.Append(p)
	v := rememberRecentPage(t, a, p)
	closePageForTest(t, a, s)
	return v
}

func TestRecentHistoryRebuildRealGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		for _, kind := range []string{"revision", "author", "committer", "pickaxe", "regexp", "empty", "exact", "follow", "legacy-path-date", "filters", "conditions", "path-condition"} {
			t.Run(format+"/"+kind, func(t *testing.T) {
				a, origin, wait := readingFixture(t, format)
				v := recentHistoryFixture(t, a, kind)
				before := viewerFingerprint(t, origin.repo.Path)
				data, _ := json.Marshal(a.prefs.NavigatorRecent)
				a.prefs.NavigatorRecent = navRecents{}
				if err := json.Unmarshal(data, &a.prefs.NavigatorRecent); err != nil {
					t.Fatal(err)
				}
				state := a.UIState().Repositories[0].RecentPages[0]
				if state.Disabled != "" || state.PageID != "" || state.PageTarget.Query.Skip != 0 || state.PageTarget.Query.Limit != 0 {
					t.Fatal(state)
				}
				a.selectPanelCommand("navigation.recent.open")
				if !slicesContain(a.commandSuggestions("navigation.recent.open", "target").IDs, state.ID) {
					t.Fatal("missing command target")
				}
				result := a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: state.ID}))))
				if result.Status != "accepted" || a.current().current() != origin || a.current().pages.Len() != 1 {
					t.Fatal("published before read", result)
				}
				if got := wait(result); got.Status != "completed" {
					t.Fatal(got)
				}
				p := a.current().current()
				if pageIdentityFor(p).Key != v.Target || !reflect.DeepEqual(navigator.CanonicalQuery(p.timeline.Query()), *v.PageTarget.Query) || p.timeline.Draft().Text() != v.PageTarget.Query.Text || p.timeline.Draft().Filter() != (gitread.HistoryFilter{}) || p.timeline.Start() != 0 || p.Title() != v.Label {
					t.Fatal("wrong applied query", p.timeline.Query(), p.timeline.Draft().Text())
				}
				want := 1
				switch kind {
				case "author", "committer", "follow", "legacy-path-date", "filters":
					want = 2
				case "empty":
					want = 0
				}
				if p.timeline.Len() != want || p.historyIndex == nil || p.timeline.Visible() != want {
					t.Fatal("wrong results", kind, p.timeline.Len(), want)
				}
				if want > 0 && (p.CommitID() != p.timeline.ID(0) || p.timeline.Selected().Len() != 1 || p.timeline.Row() != 0 || p.timeline.AppliedFilter() == nil) {
					t.Fatal("initial selection missing")
				}
				if (kind == "exact" || kind == "path-condition") && p.CommitID() != origin.Commit().Parents[0] {
					t.Fatal("wrong selected commit")
				}
				if kind == "empty" && (p.timeline.Row() != -1 || p.CommitID() != "" || p.timeline.Selected().Len() != 0) {
					t.Fatal("empty query inherited selection")
				}
				p.files, p.timeline = p.files.WithOptions(p.files.Options().WithFilter("live filter")), p.timeline.WithDraft(p.timeline.Draft().WithText("live draft"))
				again := readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: state.ID})
				if len(again.Tasks) != 0 || a.current().current() != p || a.current().pages.Len() != 2 || p.timeline.Draft().Text() != "live draft" || p.files.Options().Filter() != "live filter" {
					t.Fatal("reuse reset reading")
				}
				if !reflect.DeepEqual(before, viewerFingerprint(t, origin.repo.Path)) {
					t.Fatal("rebuild changed repository")
				}
			})
		}
	}
}

func TestRecentHistoryUsesCurrentLoadPolicyAndFrozenTips(t *testing.T) {
	for _, mode := range []string{"paged", "all", "auto"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			v := recentHistoryFixture(t, a, "author")
			recentTagGit(t, a, "update-ref", "refs/heads/"+origin.repo.Branch, origin.Commit().Parents[0])
			before := viewerFingerprint(t, origin.repo.Path)
			a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 1, 0
			if mode == "all" {
				a.prefs.HistoryBatch = 0
			}
			if mode == "auto" {
				a.prefs.AutoHistoryLimit = 100000
			}
			readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)})
			p := a.current().current()
			want := 2
			if mode == "paged" {
				want = 1
			}
			if p.timeline.Len() != want || p.timeline.More() != (mode == "paged") || p.timeline.ID(0) != origin.CommitID() || pageIdentityFor(p).Key != v.Target {
				t.Fatal("policy or branch movement changed target", p.timeline.Query(), p.timeline.Commits())
			}
			if !reflect.DeepEqual(before, viewerFingerprint(t, origin.repo.Path)) {
				t.Fatal("rebuild changed ref")
			}
		})
	}
}

func TestRecentHistoryInvalidTargetsAndReadFailuresKeepOrigin(t *testing.T) {
	for _, mode := range []string{"no-query", "no-roots", "symbolic-tip", "bad-exact", "path-escape", "filter-escape", "bad-kind", "bad-conditions", "condition-escape", "bad-order", "pagination", "extra-field", "summary", "missing-tip", "missing-exact-empty", "bad-regexp"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			v := recentHistoryFixture(t, a, "revision")
			if mode == "summary" {
				v.PageTarget = nil
			} else {
				v = rewriteRecentTarget(v, func(x *navPageTarget) {
					q := x.Query
					switch mode {
					case "no-query":
						x.Query = nil
					case "no-roots":
						q.Tips = nil
					case "symbolic-tip":
						q.Tips = []string{"HEAD"}
					case "bad-exact":
						q.Exact = []string{"WORKTREE"}
					case "path-escape":
						q.Path = "../escape"
					case "filter-escape":
						q.Filters = []gitread.HistoryFilter{{Path: "/absolute"}}
					case "bad-kind":
						q.Kind = "unknown"
					case "bad-conditions":
						q.Kind, q.Text = gitread.ExpressionKind, "not conditions"
					case "condition-escape":
						q.Kind, q.Text = gitread.ExpressionKind, gitread.EncodeTerms([]gitread.HistoryTerm{{Kind: "文件路径", Text: "a/../../escape"}})
					case "bad-order":
						q.Order = "unknown"
					case "pagination":
						q.Skip = 3
					case "extra-field":
						x.Name = "unrelated"
					case "missing-tip":
						q.Tips = []string{strings.Repeat("e", len(origin.repo.Head))}
					case "missing-exact-empty":
						q.Exact = []string{strings.Repeat("e", len(origin.repo.Head))}
						q.Text = "no-match"
					case "bad-regexp":
						q.Regexp = true
						q.Text = "["
					}
				})
			}
			a.prefs.NavigatorRecent = navigator.Records([]navVisit{v})
			r := wait(a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(v)})))))
			want := "rejected"
			if mode == "missing-tip" || mode == "missing-exact-empty" || mode == "bad-regexp" {
				want = "failed"
			}
			if r.Status != want || a.current().current() != origin || a.current().pages.Len() != 1 {
				t.Fatal("invalid target published", mode, r)
			}
		})
	}
}

func TestRecentHistoryOrdinaryEntriesRecordOnlySuccess(t *testing.T) {
	for _, entry := range []string{"selection", "identity", "outside-filter"} {
		t.Run(entry, func(t *testing.T) {
			a, origin, _ := readingFixture(t)
			s := a.current()
			queue := make(chan func(), 100)
			a.uiPost = func(fn func()) { queue <- fn }
			switch entry {
			case "selection":
				result := a.ExecuteUICommand(a.pageExportRequest("results.open", cmdexec.Address{Page: origin.ID()}))
				if result.Status != "accepted" {
					t.Fatal("formal result tab failed", result.Status, result.Error)
				}
			case "identity":
				a.invokePageCommand("identity.search", "menu", s, origin, focusExample{Kind: "author", Query: cmdexec.Text(searchterm.Identity(origin.Commit().Author, origin.Commit().Identity().Email)), Name: origin.Commit().Author, Mode: "new"})
			case "outside-filter":
				a.invokeCommand("history.locate", "button", refExample{Repository: s.repo.Identity(), Page: s.pages.At(0).ID(), Worktree: s.repo.Path, Target: origin.Commit().Parents[0]})
			}
			for _, v := range a.prefs.NavigatorRecent.All() {
				if v.PageKind == "revision" {
					t.Fatal("recorded before successful history")
				}
			}
			deadline := time.After(10 * time.Second)
			for s.current() == origin || s.current().primaryJob.Busy || s.locateJob.Busy {
				select {
				case fn := <-queue:
					fn()
				case <-deadline:
					t.Fatal("ordinary entry timed out")
				}
			}
			p := s.current()
			if p.Kind() != "revision" || a.prefs.NavigatorRecent.Len() == 0 || a.prefs.NavigatorRecent.At(0).PageKind != "revision" || a.prefs.NavigatorRecent.At(0).Target != pageIdentityFor(p).Key {
				t.Fatal("ordinary entry not recorded")
			}
			saved, _ := json.Marshal(a.prefs.NavigatorRecent)
			for p.detailJob.Busy || p.fileJob.Busy || p.treeJob.Busy {
				select {
				case fn := <-queue:
					fn()
				case <-deadline:
					t.Fatal("initial detail timed out")
				}
			}
			reading := capturePage(p)
			p.awaitRestore(&reading)
			a.readRestoredPage(s, p) // Explicit snapshot reload is not another visit.
			for p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy || p.treeJob.Busy {
				select {
				case fn := <-queue:
					fn()
				case <-deadline:
					t.Fatal("reload timed out")
				}
			}
			after, _ := json.Marshal(a.prefs.NavigatorRecent)
			if !reflect.DeepEqual(saved, after) {
				t.Fatal("automatic reload reordered MRU")
			}
		})
	}
}

func TestRecentHistoryFailedAndDraftQueriesDoNotReplaceAppliedTarget(t *testing.T) {
	a, _, wait := readingFixture(t)
	v := recentHistoryFixture(t, a, "revision")
	readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)})
	p := a.current().current()
	failed := wait(a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"query":"[","kind":"message","regexp":true}`)))
	if failed.Status != "failed" || pageIdentityFor(p).Key != v.Target || a.prefs.NavigatorRecent.At(0).Target != v.Target {
		t.Fatal("failed predicate replaced applied target", failed)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("C draft not submitted"))
	closePageForTest(t, a, a.current())
	readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)})
	q := a.current().current()
	if q.timeline.Draft().Text() != "Second" || q.timeline.Query().Regexp || q.timeline.Len() != 1 || q.queries.Failed() != nil {
		t.Fatal("replayed failed query or draft", q.timeline.Query(), q.timeline.Draft().Text())
	}
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("Reading Fixture"), Kind: "author"})
	if a.prefs.NavigatorRecent.At(0).Target != pageIdentityFor(q).Key || a.prefs.NavigatorRecent.At(0).Target == v.Target || a.prefs.NavigatorRecent.At(0).PageTarget.Query.Kind != "作者" {
		t.Fatal("successful new predicate not remembered")
	}
}
