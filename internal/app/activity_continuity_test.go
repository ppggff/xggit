package app

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"xggit/internal/bookmark"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestActivityWidthFollowsSidebarAndToggleStaysAtDivider(t *testing.T) {
	for _, sidebar := range []float32{140, 155, 235, 420, 650} {
		a := navFixture()
		a.prefs.Sidebar = sidebar
		tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1380) }, 1380, 400)
		tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
		settleKeyboard(tt)
		strip, ok := tt.Find("活动与最近浏览")
		toggle, ok2 := tt.Find("收起侧栏")
		if !ok || !ok2 || math.Abs(float64(toggle.X+toggle.W-(sidebar-8))) > .5 {
			t.Fatal(sidebar, strip, toggle)
		}
		if math.Abs(float64(strip.X+strip.W+5-toggle.X)) > .5 {
			t.Fatal("unused gap before toggle", sidebar, strip, toggle)
		}
		if a.activityUI.Metrics().NameVisible != (sidebar >= 155) {
			t.Fatal("name priority", sidebar)
		}
		if sidebar >= 420 && strip.W <= 200 {
			t.Fatal("activity width still capped", strip)
		}
	}
}

func TestActivityEmptyRowsAlignAndNoRedundantHeading(t *testing.T) {
	a, _, _ := operationFixture(t)
	showActivity(a, true)
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 900) }, 900, 400)
	settleKeyboard(tt)
	idle, ok := tt.Find("后台空闲")
	version, ok2 := tt.Find("当前版本 · " + buildinfo.Version)
	recent, ok3 := tt.Find("暂无最近浏览")
	if !ok || !ok2 || !ok3 || idle.X != version.X || idle.X != recent.X {
		t.Fatal("misaligned icon/text columns", idle, version, recent)
	}
	for _, text := range tt.Texts() {
		if text == "活动" {
			t.Fatal("redundant heading still present")
		}
	}
}

func TestActivityOrdinaryBrowsingPersistsWithoutRefreshOrRestoreReplay(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	a.prefs.NavigatorRecent = navRecents{}
	a.prefs.Recent = map[string][]bookmark.Bookmark{}
	// Ordinary table selection, including reselecting the initially loaded row.
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Page: p.ID(), Commits: []string{p.CommitID()}})
	if a.prefs.NavigatorRecent.Len() != 1 || a.prefs.NavigatorRecent.At(0).Kind != "commit" {
		t.Fatal("table selection not recorded")
	}
	readRun(t, a, wait, "file.blame", tabExample{Revision: p.CommitID(), Path: "README.md"})
	if a.prefs.NavigatorRecent.At(0).PageKind != "blame" {
		t.Fatal("ordinary blame entry not recorded", a.prefs.NavigatorRecent)
	}
	saved, _ := json.Marshal(a.prefs.NavigatorRecent)
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	after, _ := json.Marshal(a.prefs.NavigatorRecent)
	if string(saved) != string(after) {
		t.Fatal("refresh changed MRU")
	}
	b := &App{}
	b.load()
	b.sessions = workspacenav.Of(s)
	loaded, _ := json.Marshal(b.prefs.NavigatorRecent)
	if string(saved) != string(loaded) || len(b.activity.Summary(b.activityHost()).Recent) < 2 || b.commands.Len() != 0 {
		t.Fatal("recent did not survive settings reload or replayed commands")
	}
}

func TestActivityLegacyVisitsAndComparisonDoNotDisappear(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	a.prefs.Recent[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "commit", Target: strings.Repeat("a", 40), Label: "Earlier commit"}}
	if v := a.activityRecents(); len(v) != 1 || v[0].Kind != "commit" {
		t.Fatal("legacy ordinary visits hidden", v)
	}
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "message"})
	if p.timeline.Len() != 2 {
		t.Fatal("comparison fixture needs two actual commits")
	}
	readRun(t, a, wait, "history.select", historyChoiceInput{Page: p.ID(), Mode: "replace", Commits: []string{p.timeline.ID(0), p.timeline.ID(1)}})
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	p = s.current()
	if a.prefs.NavigatorRecent.Len() == 0 || a.prefs.NavigatorRecent.At(0).PageKind != "compare" || a.prefs.NavigatorRecent.At(0).PageTarget.Comparison.New != p.Comparison().New {
		t.Fatal("comparison identity lost")
	}
	before, _ := json.Marshal(a.prefs.NavigatorRecent)
	a.rememberExplicitComparison(p)
	after, _ := json.Marshal(a.prefs.NavigatorRecent)
	if string(before) != string(after) {
		t.Fatal("background read changed recent")
	}
}

func TestActivityRevisionRefreshDoesNotReorderRecent(t *testing.T) {
	a, origin, wait := readingFixture(t)
	recentHistoryFixture(t, a, "revision")
	target := a.UIState().Repositories[0].RecentPages[0].ID
	readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: target})
	if a.current().current().Kind() != "revision" {
		t.Fatal("revision fixture did not open")
	}
	a.rememberNavigator(navCandidate{Kind: "commit", Target: origin.CommitID(), Title: origin.CommitSubject(), Common: origin.repo.Common, Worktree: origin.repo.Path})
	before, _ := json.Marshal(a.prefs.NavigatorRecent)
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	after, _ := json.Marshal(a.prefs.NavigatorRecent)
	if string(before) != string(after) {
		t.Fatal("explicit refresh reordered recent targets")
	}
}
