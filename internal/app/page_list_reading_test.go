package app

import (
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/pageview"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui"
)

func TestPageTopCommandPreservesSelectedTargetsAndStoresReadingPosition(t *testing.T) {
	a, p, wait := readingFixture(t)
	anchor := p.CommitID()
	beyond := stdwidgets.ListPosition{Row: 4, Offset: 2}
	p.restoreHistoryPosition(beyond)
	readRun(t, a, wait, "page.top", cmdexec.Empty{})
	if p.CommitID() != anchor || p.historyViewportPosition() != (stdwidgets.ListPosition{}) || capturePage(p).Reading.History != (stdwidgets.ListPosition{}) {
		t.Fatal("history top changed the selected commit or lost the saved position")
	}
	s := a.current()
	for _, kind := range []string{"search", "blame", "todo", "working", "compare", "tag"} {
		t.Run(kind, func(t *testing.T) {
			q := newPage(p.repo, kind+"-top", pagekind.Kind(kind))
			s.pages.Append(q)
			q.installPageState(q.WithPath("other.txt"))
			q.search = q.search.MovedTo(beyond)
			q.blame = q.blame.MovedTo(beyond)
			q.files = q.files.MovedTo(beyond, "other.txt")
			q.tag = q.tag.WithReading(pageview.Reading{X: 8, Y: 90})
			if q.notes.HasList() {
				{
					v := q.collaborationValue()
					v.Selected, v.ListScroll, v.FindReveal = "selected", 150, 30
					q.installCollaborationView(v)
				}
			}
			readRun(t, a, wait, "page.top", cmdexec.Address{Page: q.ID()})
			saved := capturePage(q)
			var ok bool
			switch kind {
			case "search":
				ok = saved.Reading.Matches == (stdwidgets.ListPosition{})
			case "blame":
				ok = saved.Reading.Blame == (stdwidgets.ListPosition{})
			case "working", "compare":
				ok = saved.Reading.Files == (stdwidgets.ListPosition{}) && q.CurrentPath() == "other.txt"
			case "todo":
				ok = q.notes.List().Selected == "selected" && q.notes.List().ListScroll == 0 && q.notes.List().FindReveal == 0
			case "tag":
				ok = q.tag.Reading() == pageview.Reading{X: 8}
			}
			if !ok {
				t.Fatal("wrong saved position or changed selection", saved.Reading)
			}
		})
	}
}

func TestExpandedCommitHighlightsAppliedFilterAndLiveLocate(t *testing.T) {
	a, p, wait := readingFixture(t)
	{
		updatedCommit := p.Commit()
		updatedCommit.Message = "subject\n\nBody Cache and 你好\nnext line"
		p.installPageState(p.WithCommit(updatedCommit))
	}
	p.timeline = p.timeline.WithQuery(gitread.Query{Kind: "提交信息", Text: "^Body Cache", Regexp: true})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("next line"))
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "locate", Query: cmdexec.Text("你好")})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "commit-info", Visible: cmdexec.Bool(true)})
	var hits []string
	ui.NewTester(func(c *ui.Context) {
		value := a.projectDetail(c, a.current(), p, true).model.Values().CommitInfo
		if value.Font != a.prefs.Font || value.FontSize != a.prefs.FontSize {
			t.Fatal("expanded info did not use the code font")
		}
		hits = nil
		for _, run := range value.Message {
			if run.Background.A != 0 {
				hits = append(hits, run.Text)
			}
		}
	}, 1000, 500)
	if !slices.Equal(hits, []string{"Body Cache", "你好"}) {
		t.Fatalf("wrong expanded match spans %q", hits)
	}
}

func TestHistorySearchReusesCompleteLoadedPagination(t *testing.T) {
	a, p, wait := readingFixture(t)
	a.prefs.AutoHistoryLimit, a.prefs.HistoryBatch = 1, 1
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("")})
	if !p.timeline.More() || p.timeline.Len() != 1 || p.loadedFilter == nil {
		t.Fatalf("expected a partial base window, got %d rows, more=%v", p.timeline.Len(), p.timeline.More())
	}
	readRun(t, a, wait, "history.load", historyMenuInput{Mode: "all"})
	if p.timeline.More() || p.timeline.Len() != 2 {
		t.Fatalf("expected to finish paging, got %d rows, more=%v", p.timeline.Len(), p.timeline.More())
	}
	base := p.loadedFilter
	if base == nil {
		t.Fatal("lost the loaded source after pagination")
	}
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("First")})
	if p.loadedFilter != base || p.timeline.Len() != 1 || p.timeline.Commits()[0].Subject() != "First" {
		t.Fatal("command did not reuse the original complete base")
	}
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("")})
	if p.loadedFilter != base || p.historyIndex.Len() != 2 || !p.timeline.More() {
		t.Fatal("clearing the search lost the original index or default paging")
	}
}
