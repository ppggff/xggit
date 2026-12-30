package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/search"
	"xggit/internal/operation"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/searchread"
	"xggit/internal/workspacenav"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func typedRecentFixture(t *testing.T, a *App, kind string) navVisit {
	t.Helper()
	if kind == "tag" {
		return recentTagFixture(t, a, "annotated")
	}
	if kind == "revision" {
		return recentHistoryFixture(t, a, kind)
	}
	s := a.current()
	p := newPage(s.repo, kind, "compare")
	p.installPageState(p.WithComparison(gitread.Comparison{Old: s.current().Commit().Parents[0], New: s.repo.Head}))
	switch kind {
	case "compare-empty":
		{
			updatedComparison := p.Comparison()
			updatedComparison.Old = p.Comparison().New
			p.installPageState(p.WithComparison(updatedComparison))
		}
	case "source":
		{
			updatedComparison := p.Comparison()
			updatedComparison.Old = ""
			p.installPageState(p.WithComparison(updatedComparison))
		}
		p.installPageState(p.WithPath("other.txt"))
		p.installPageState(p.WithMode(1))
	case "search", "search-none", "search-blank", "search-subset", "search-regexp":
		p.installPageState(p.WithKind("search").WithRevision(s.repo.Head))
		text, re := "new", false
		switch kind {
		case "search-none":
			text = "no-match-in-fixture"
		case "search-blank":
			text = ""
		case "search-subset":
			text = "e"
			p.search = p.search.Within([]searchread.Target{{Path: "other.txt", Line: 1}})
		case "search-regexp":
			text, re = "^n.w$", true
		}
		hits, err := s.repo.Grep(context.Background(), p.SourceRevision(), text, gitread.SearchOptions{Regexp: re, WithRanges: true})
		if err != nil {
			t.Fatal(err)
		}
		hits = searchread.Filter(hits, p.search.Subset())
		showMatches(p, search.Query{Text: text, Regexp: re}, hits...)
		p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted closed draft"))
	}
	s.pages.Append(p)
	v := rememberRecentPage(t, a, p)
	closePageForTest(t, a, s)
	return v
}

func TestRecentCompareSearchRebuildRealGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		for _, kind := range []string{"compare", "compare-empty", "source", "search", "search-none", "search-blank", "search-subset", "search-regexp"} {
			t.Run(format+"/"+kind, func(t *testing.T) {
				a, origin, wait := readingFixture(t, format)
				before := viewerFingerprint(t, origin.repo.Path)
				origin.files = origin.files.WithOptions(origin.files.Options().WithFilter("origin draft"))
				v := typedRecentFixture(t, a, kind)
				s := a.current()
				data, _ := json.Marshal(a.prefs.NavigatorRecent)
				a.prefs.NavigatorRecent = navRecents{}
				if err := json.Unmarshal(data, &a.prefs.NavigatorRecent); err != nil {
					t.Fatal(err)
				}
				// Pure availability and prefs restore never create pages or start jobs.
				snap := a.UIState()
				recent := snap.Repositories[0].RecentPages[0]
				if recent.Disabled != "" || recent.PageID != "" || s.pages.Len() != 1 || s.recentJob.Busy {
					t.Fatal(recent)
				}
				a.selectPanelCommand("navigation.recent.open")
				if suggestions := a.commandSuggestions("navigation.recent.open", "target").IDs; !slicesContain(suggestions, recent.ID) {
					t.Fatal("recent command suggests wrong target", suggestions)
				}
				result := a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: recent.ID}))))
				if result.Status != "accepted" || s.current() != origin || s.pages.Len() != 1 {
					t.Fatal("published before reading", result)
				}
				if got := wait(result); got.Status != "completed" {
					t.Fatal(got)
				}
				p := s.current()
				if p == origin || p.Kind() != v.PageKind || pageIdentityFor(p).Key != v.Target || s.pages.Len() != 2 || origin.files.Options().Filter() != "origin draft" {
					t.Fatal("wrong reconstruction")
				}
				if p.Kind() == "search" {
					if p.timeline.Draft().Text() != v.PageTarget.Text || p.timeline.Draft().Regexp() != v.PageTarget.Regexp || !p.search.Shown() {
						t.Fatal("submitted closed draft or no applied query")
					}
					if kind == "search-none" || kind == "search-blank" {
						if len(p.search.Matches()) != 0 || p.search.Row() != -1 {
							t.Fatal("empty search failed")
						}
					} else if len(p.search.Matches()) != 1 || p.search.Row() != 0 {
						t.Fatal("missing matches", p.search.Matches())
					}
				} else if kind == "compare-empty" {
					if p.files.Len() != 0 || p.info.Notice() == "" {
						t.Fatal("empty comparison failed")
					}
				} else if p.CurrentPath() == "" || !p.hasSource() {
					t.Fatal("no primary file content")
				}
				if kind == "source" && (p.CurrentPath() != "other.txt" || p.Preview() != 1 || p.Mode() != 1) {
					t.Fatal("source identity or mode")
				}
				// Exact reuse is synchronous and retains live page state.
				p.files, p.timeline = p.files.WithOptions(p.files.Options().WithFilter("live filter")), p.timeline.WithDraft(p.timeline.Draft().WithText("live draft"))
				again := readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: recent.ID})
				if len(again.Tasks) != 0 || s.pages.Len() != 2 || s.current() != p || p.files.Options().Filter() != "live filter" || p.timeline.Draft().Text() != "live draft" {
					t.Fatal("reuse reset reading")
				}
				if !reflect.DeepEqual(before, viewerFingerprint(t, origin.repo.Path)) {
					t.Fatal("rebuild changed repo")
				}
			})
		}
	}
}

func slicesContain(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

func rewriteRecentTarget(v navVisit, edit func(*navPageTarget)) navVisit {
	v.PageTarget = navigator.CloneTarget(v.PageTarget)
	edit(v.PageTarget)
	v.Target, _ = navigator.TargetKey(v.PageTarget)
	v.Path = v.PageTarget.Path
	return v
}

func TestRecentCompareSearchFailureKeepsOrigin(t *testing.T) {
	for _, mode := range []string{"missing-object", "missing-file", "missing-new", "bad-regexp", "missing-empty-search"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			v := typedRecentFixture(t, a, "source")
			switch mode {
			case "missing-object":
				entry, err := origin.repo.FileEntry(context.Background(), origin.repo.Head, "other.txt")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(filepath.Join(origin.repo.Common, "objects", entry.OID[:2], entry.OID[2:])); err != nil {
					t.Fatal(err)
				}
			case "missing-new":
				v = rewriteRecentTarget(v, func(x *navPageTarget) { x.Comparison.New = strings.Repeat("e", 40) })
			case "missing-file":
				v = rewriteRecentTarget(v, func(x *navPageTarget) { x.Path = "missing.txt" })
			case "bad-regexp", "missing-empty-search":
				v = typedRecentFixture(t, a, "search")
				v = rewriteRecentTarget(v, func(x *navPageTarget) {
					if mode == "bad-regexp" {
						x.Text, x.Regexp = "[", true
					} else {
						x.Text, x.Revision = "", strings.Repeat("e", 40)
					}
				})
			}
			a.prefs.NavigatorRecent = navigator.Records([]navVisit{v})
			r := wait(a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(v)})))))
			if r.Status != "failed" || a.current().current() != origin || a.current().pages.Len() != 1 || a.current().recentJob.Err == "" {
				t.Fatal("failed rebuild published page", r)
			}
		})
	}
}

func TestRecentCompareSearchRejectUnsupportedTargets(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	s := a.current()
	oid := strings.Repeat("a", 40)
	target := &navPageTarget{Kind: "compare", Comparison: &gitread.Comparison{Old: oid, New: oid}}
	key, _ := navigator.TargetKey(target)
	v := navVisit{Common: s.repo.Identity(), Worktree: s.repo.Path, Kind: "page", PageKind: "compare", TargetVersion: 1, Target: key, PageTarget: target}
	bad := []navVisit{rewriteRecentTarget(v, func(x *navPageTarget) { x.Comparison.New = "WORKTREE" }), rewriteRecentTarget(v, func(x *navPageTarget) { x.Comparison.Scope = "staged" }), rewriteRecentTarget(v, func(x *navPageTarget) { x.Comparison.Old = ""; x.Path = "../escape" }), rewriteRecentTarget(v, func(x *navPageTarget) { x.Comparison.New = "HEAD" }), rewriteRecentTarget(v, func(x *navPageTarget) { x.Text = "extra identity field" })}
	identity := v
	identity.PageTarget = nil
	bad = append(bad, identity)
	search := navVisit{Common: v.Common, Worktree: v.Worktree, Kind: "page", PageKind: "search", TargetVersion: 1, PageTarget: &navPageTarget{Kind: "search", Revision: oid, Text: "x"}}
	search.Target, _ = navigator.TargetKey(search.PageTarget)
	bad = append(bad, rewriteRecentTarget(search, func(x *navPageTarget) { x.Revision = "WORKTREE" }), rewriteRecentTarget(search, func(x *navPageTarget) { x.Subset = []searchread.Target{{Path: "../escape", Line: 1}} }), rewriteRecentTarget(search, func(x *navPageTarget) { x.Subset = []searchread.Target{{Path: "ok", Line: 0}} }))
	for _, record := range bad {
		a.prefs.NavigatorRecent = navigator.Records([]navVisit{record})
		state := a.recentPageStates(s)[0]
		if state.Disabled == "" {
			t.Fatal("bad target exposed", record)
		}
		got := a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(record)}))))
		if got.Status != "rejected" || len(got.Tasks) != 0 || s.recentJob.Busy {
			t.Fatal("bad target executed", got)
		}
	}
}

func TestRecentCompareSearchLatePublicationAndCancellation(t *testing.T) {
	for _, kind := range []string{"compare", "search", "source", "tag", "revision"} {
		for _, mode := range []string{"cancel", "record-change", "source-change", "switch-page", "replay-search", "reuse-appeared", "background-origin"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				a, origin, _ := readingFixture(t)
				v := typedRecentFixture(t, a, kind)
				s := a.current()
				queue := make(chan func(), 100)
				a.uiPost = func(fn func()) { queue <- fn }
				got := a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(v)}))))
				var callback func()
				select {
				case callback = <-queue:
				case <-time.After(10 * time.Second):
					t.Fatal("no completion")
				}
				var appeared *page
				switch mode {
				case "cancel":
					if result := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{}`)); result.Status != "completed" {
						t.Fatal(result)
					}
				case "record-change":
					a.prefs.NavigatorRecent = navRecents{}
				case "source-change":
					s.repo = &gitread.Repo{Common: "/changed/.git", Path: s.repo.Path}
				case "switch-page":
					s.pages.Append(newPage(s.repo, "other", "compare"))
					a.invokeCommand("page.activate", "test", cmdexec.Address{Page: s.pages.At(1).ID()})
				case "replay-search":
					record := search.Record{Mode: "code", Worktree: filepath.Join(t.TempDir(), "missing-worktree"), Revision: s.repo.Head, Query: gitread.Query{Text: "later"}}
					record.ID = record.Identified().ID
					a.prefs.Searches[s.repo.Identity()] = append(a.prefs.Searches[s.repo.Identity()], record)
					replay := a.ExecuteUICommand(a.pageExportRequest("search.replay", searchExample{Target: record.ID}))
					if replay.Status != "accepted" {
						t.Fatal("formal replay did not start", replay.Status, replay.Error)
					}
					select {
					case replayed := <-queue:
						replayed()
					case <-time.After(10 * time.Second):
						t.Fatal("replay did not finish")
					}
					if origin.sourceJob.Err == "" {
						t.Fatal("later replay unexpectedly succeeded")
					}
				case "reuse-appeared":
					appeared = newPage(s.repo, "appeared", v.PageKind)
					init, err := behaviorOf(v.PageKind).reopen(a, context.Background(), s.repo, v.PageTarget, preferences.HistoryReadPolicy(a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit))
					if err != nil {
						t.Fatal(err)
					}
					init(appeared)
					appeared.files = appeared.files.WithOptions(appeared.files.Options().WithFilter("keep"))
					s.pages.Append(appeared)
				case "background-origin":
					origin.timeline = origin.timeline.WithDraft(origin.timeline.Draft().WithText("new draft"))
					origin.revealHistoryRow(0, ui.Start)
				}
				count := s.pages.Len()
				callback()
				result, _ := a.UICommandResult(got.RequestID)
				if mode == "reuse-appeared" {
					if result.Status != "completed" || s.pages.Len() != count || s.current() != appeared || appeared.files.Options().Filter() != "keep" {
						t.Fatal("late exact reuse failed", result)
					}
				} else if mode == "background-origin" {
					if s.current() == origin || s.pages.Len() != count+1 {
						t.Fatal("origin draft canceled valid navigation")
					}
				} else if result.Status != "canceled" || s.pages.Len() != count {
					t.Fatal("stale read published", result)
				}
			})
		}
	}
}

func TestRecentCompareSearchWorkspaceRestoreDoesNotReplay(t *testing.T) {
	for _, kind := range []string{"compare", "source", "search-subset", "tag", "revision"} {
		t.Run(kind, func(t *testing.T) {
			a, origin, wait := readingFixture(t, "sha256")
			v := typedRecentFixture(t, a, kind)
			readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)})
			p := a.current().current()
			if kind != "tag" {
				p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("D draft after rebuild"))
			}
			p.files = p.files.WithOptions(p.files.Options().WithFilter("reading filter"))
			a.captureSessions()
			bytes, err := json.Marshal(a.prefs.OpenSessions)
			if err != nil {
				t.Fatal(err)
			}
			var saved []savedSession
			if err = json.Unmarshal(bytes, &saved); err != nil {
				t.Fatal(err)
			}
			prefsBytes, _ := json.Marshal(a.prefs.NavigatorRecent)
			queue := make(chan func(), 100)
			b := &App{prefs: defaults(), actions: operation.New(), startup: startupState{}.WithSessions(saved), uiPost: func(fn func()) { queue <- fn }}
			if err = json.Unmarshal(prefsBytes, &b.prefs.NavigatorRecent); err != nil {
				t.Fatal(err)
			}
			s := &session{repo: origin.repo, pages: workspacenav.Of(newPage(origin.repo, "history", "history"))}
			b.sessions = workspacenav.Of(s)
			b.refreshTheme()
			t.Cleanup(s.stop)
			b.restoreSession(s)
			q := s.current()
			if pageIdentityFor(q).Key != v.Target || b.commands.Len() != 0 || s.recentJob.Busy {
				t.Fatal("restore replayed recent open")
			}
			b.readRestoredPage(s, q)
			deadline := time.After(10 * time.Second)
			for q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy || q.searchJob.Busy {
				select {
				case fn := <-queue:
					fn()
				case <-deadline:
					t.Fatal("restore timeout")
				}
			}
			if q.ID() != p.ID() || q.timeline.Draft().Text() != p.timeline.Draft().Text() || q.files.Options().Filter() != p.files.Options().Filter() || pageIdentityFor(q).Key != v.Target || b.commands.Len() != 0 || len(b.actions.Snapshot()) != 0 {
				t.Fatal("workspace lost reading/draft or replayed command", capturePage(q))
			}
			if kind == "search-subset" && (!reflect.DeepEqual(p.search.Subset(), q.search.Subset()) || q.search.Query().Text != v.PageTarget.Text || len(q.search.Matches()) != 1) {
				t.Fatal("subset restore changed target")
			}
			if kind == "source" && (q.CurrentPath() != "other.txt" || !q.hasSource() || q.Mode() != 1) {
				t.Fatal("source restore")
			}
			if kind == "tag" && (!q.tagContent.Loaded() || q.tagContent.Info().OID != v.PageTarget.Revision || q.tagContent.Info().Name != v.PageTarget.Name) {
				t.Fatal("tag restore changed frozen object", q.tagContent)
			}
		})
	}
}

func TestRecentCompareSearchEnglishLabels(t *testing.T) {
	a := &App{prefs: defaults()}
	a.prefs.Language = "en"
	for _, tc := range []struct{ kind, label, want string }{{"compare", "比较 · abc → def", "Compare · abc → def"}, {"compare", "文件 · 路径.go", "File · 路径.go"}, {"search", "结果选集 · 搜索内容", "Result Selection · 搜索内容"}} {
		p := pageProjection(nil, pages.State{}.WithKind(pagekind.Kind(tc.kind)).WithTitle(tc.label))
		want := tc.want
		if got := a.pageTitle(p); got != want {
			t.Fatal("untranslated generated prefix", got, want)
		}
		v := navVisit{Kind: "page", PageKind: pagekind.Kind(tc.kind), Label: tc.label, TargetVersion: 1, Target: "label-only"}
		a.prefs.NavigatorRecent = navigator.Records([]navVisit{v})
		if got := a.commandSuggestionLabel("navigation.recent.open", navigator.RecordID(v)); got != want {
			t.Fatal("untranslated menu label", got, want)
		}
	}
}
