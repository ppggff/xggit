package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestResultOpenRejectsMissingOriginalFormalExecution(t *testing.T) {
	a, p, _ := readingFixture(t)
	q := fileSelectionQueue(a)
	v := &readLifecycleIntent{route: "search.open", owner: a.current(), origin: p}
	pages, generation, records := a.current().pages.Len(), p.fileJob.Seq, len(a.actions.Snapshot())
	if err := a.openMatchedFile(v, gitread.Match{Path: "README.md", Line: 1}); err == nil {
		t.Fatal("unowned result read accepted")
	}
	if a.current().pages.Len() != pages || p.fileJob.Seq != generation || p.fileJob.Busy || len(q) != 0 || len(a.actions.Snapshot()) != records {
		t.Fatal("missing formal contract performed work")
	}
}

func TestBlameCommandsGroupsIdentityAndFocus(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	p.installPageState(p.WithKind("blame"))
	p.installPageState(p.WithPath("demo.go"))
	p.installPageState(p.WithRevision(strings.Repeat("a", 40)))
	showBlameLines(p, []gitread.BlameLine{{Line: 10, OID: strings.Repeat("a", 40), Text: "one"}, {Line: 20, OID: strings.Repeat("a", 40), Text: "two"}, {Line: 30, OID: strings.Repeat("b", 40), Text: "three"}, {Line: 40, OID: strings.Repeat("b", 40), Text: "four"}, {Line: 50, OID: strings.Repeat("a", 40), Text: "five"}})
	settleKeyboard(tt)
	themeRun(t, a, "blame.select", searchExample{Line: "20"})
	themeRun(t, a, "blame.move", searchExample{Direction: "next-commit"})
	if p.blame.SelectedLine() != 30 {
		t.Fatal("next attribution block")
	}
	themeRun(t, a, "blame.move", searchExample{Direction: "previous-commit"})
	if p.blame.SelectedLine() != 10 {
		t.Fatal("previous block must land at its first line")
	}
	themeRun(t, a, "blame.move", searchExample{Direction: "last"})
	if p.blame.SelectedLine() != 50 {
		t.Fatal("last line")
	}
	before := p.blame.Row()
	r := a.ExecuteUICommand(a.pageCommandRequest("blame.select", `{"line":"999"}`))
	if r.Status != "rejected" || p.blame.Row() != before {
		t.Fatal("bad line mutated cursor")
	}
	tt.Key(ui.Cmd, ui.Key2)
	settleKeyboard(tt)
	if a.UIState().Focus.Region != "blame" {
		t.Fatal("adaptive Cmd2")
	}
	tt.Key(ui.Alt, ui.KeyUp)
	settleKeyboard(tt)
	if p.blame.SelectedLine() != 30 {
		t.Fatal("Option Up did not navigate block")
	}
	saved := capturePage(p)
	data, _ := json.Marshal(saved)
	var decoded savedPage
	json.Unmarshal(data, &decoded)
	lines := append([]gitread.BlameLine{{Line: 1}}, p.blame.Lines()...)
	p.awaitRestore(&decoded)
	showWaitingBlame(p, lines)
	if p.blame.SelectedLine() != 30 || p.blame.Row() != 3 {
		t.Fatal("line identity not restored")
	}
	state := a.UIState().Repositories[0].Pages[0].BlameNavigation
	if state.Line != 30 || state.Commit != strings.Repeat("b", 40) || !state.CanOpen {
		t.Fatal(state)
	}
	lines[p.blame.Row()].OID = strings.Repeat("0", 40)
	showBlameLines(p, lines)
	r = a.ExecuteUICommand(a.pageCommandRequest("blame.open", `{}`))
	if r.Status != "rejected" {
		t.Fatal("uncommitted line opened a fake commit")
	}
}
func TestResultIdentityRestoresCursorAndExactSelection(t *testing.T) {
	p := newPage(&gitread.Repo{}, "search", "search")
	showMatches(p, search.Query{}, gitread.Match{Path: "a", Line: 2}, gitread.Match{Path: "b", Line: 4})
	selectRows(p, 0, 1)
	saved := capturePage(p)
	found := foundMatches(search.Query{}, gitread.Match{Path: "b", Line: 4}, gitread.Match{Path: "new", Line: 1}, gitread.Match{Path: "a", Line: 2})
	p.search = p.search.WithResults(savedSearchTarget(&saved), found)
	if p.search.Row() != 2 || p.search.Marked().Len() != 1 || !p.search.Marked().Has(0) {
		t.Fatal("cursor and selection were conflated", p.search.Row(), p.search.MarkedMatches())
	}
	selectRows(p, 2)
	empty := capturePage(p)
	p.search = p.search.WithResults(savedSearchTarget(&empty), found)
	if p.search.Marked().Len() != 0 || p.search.Row() != 2 {
		t.Fatal("explicit empty selection was not preserved")
	}
	p.search = search.New().Awaiting(savedSearchTarget(&saved))
	pending := captureReading(p)
	if pending.MatchTarget == nil || *pending.MatchTarget != *saved.Reading.MatchTarget {
		t.Fatal("checkpoint during restore lost result identity")
	}
}
func TestResultCommandsRealGitOpenAtFrozenRevisionAndBack(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "code.search", historyExample{Query: func() *string { s := "e"; return &s }()})
	s := a.current()
	p := s.current()
	rev := p.SourceRevision()
	readRun(t, a, wait, "search.select", searchExample{Path: "README.md", Line: "3"})
	state := a.UIState().Repositories[0].Pages[s.pages.Index()].ResultNavigation
	if state.Path != "README.md" || state.Line != 3 || state.SelectedCount != 1 {
		t.Fatal(state)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted different query"))
	readRun(t, a, wait, "search.open", cmdexec.Empty{})
	q := s.current()
	if q == p || q.CurrentPath() != "README.md" || q.SourceRevision() != rev || !q.hasSource() || bodyReaderViewForTest(t, q, "source").Cursor.Line != 2 {
		t.Fatal("opened wrong revision or line", q.CurrentPath(), q.SourceRevision())
	}
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if s.current() != p || p.search.Matches()[p.search.Row()].Line != 3 || p.timeline.Draft().Text() != "unsubmitted different query" {
		t.Fatal("back did not retain source result/draft")
	}
	readRun(t, a, wait, "search.select", searchExample{Path: "README.md", Line: "1"})
	readRun(t, a, wait, "search.open", cmdexec.Empty{})
	if s.current() != q || bodyReaderViewForTest(t, q, "source").Cursor.Line != 0 {
		t.Fatal("another hit in the same file did not reuse and reposition the source tab")
	}
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	readRun(t, a, wait, "search.navigate", searchExample{Direction: "next"})
	if p.search.Row() < 1 {
		t.Fatal("next did not move")
	}
	readRun(t, a, wait, "search.navigate", searchExample{Direction: "previous"})
	// Refresh reuses the applied query, leaving the unsubmitted input untouched.
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	if p.search.Query().Text != "e" || p.timeline.Draft().Text() != "unsubmitted different query" {
		t.Fatal("refresh submitted input draft")
	}
}
func TestResultWorktreeStaleOpenDoesNotCreatePage(t *testing.T) {
	a, source, wait := readingFixture(t)
	source.installPageState(source.WithKind("working"))
	query := "new"
	readRun(t, a, wait, "code.search", historyExample{Query: &query})
	s := a.current()
	p := s.current()
	n := s.pages.Len()
	if p.SourceRevision() != "WORKTREE" {
		t.Fatal("fixture not searching worktree")
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("changed since search\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got := wait(a.ExecuteUICommand(a.pageCommandRequest("search.open", `{}`)))
	if got.Status != "failed" || s.pages.Len() != n || s.current() != p || !strings.Contains(p.fileJob.Err, "文件内容已变化") {
		t.Fatal("stale worktree hit opened an incorrect line", got)
	}
}
func TestResultTableMoveAndLocateCancelPendingOpen(t *testing.T) {
	a, _, wait := readingFixture(t)
	query := "e"
	readRun(t, a, wait, "code.search", historyExample{Query: &query})
	s := a.current()
	p := s.current()
	tt := ui.NewTester(a.view, 1100, 800)
	settleKeyboard(tt)
	first := a.ExecuteUICommand(a.pageCommandRequest("search.open", `{}`))
	old := p.fileJob.Seq
	settleKeyboard(tt)
	if err := tt.Click("deep/nested/你好 file.go"); err != nil {
		t.Fatal(err)
	}
	if p.fileJob.Seq == old {
		t.Fatalf("table selection failed to cancel open: cursor=%d paths=%+v selected=%+v old=%d now=%d", p.search.Row(), p.search.Matches(), p.search.MarkedMatches(), old, p.fileJob.Seq)
	}
	got, _ := a.UICommandResult(first.RequestID)
	if got.Status != "canceled" {
		t.Fatal(got)
	}
	n := s.pages.Len()
	a.completeTask(&p.fileJob, old, func() { a.addPage(s, newPage(p.repo, "wrong", "compare")) }, nil, cmdkernel.DiscardCanceledRead)
	if s.pages.Len() != n {
		t.Fatal("old callback published a page")
	}
	next := a.ExecuteUICommand(a.pageCommandRequest("search.open", `{}`))
	old = p.fileJob.Seq
	// A new locate intent must invalidate the queued old open before Git returns.
	a.invokeCommand("history.locate", "button", refExample{Repository: s.repo.Identity(), Page: s.pages.At(0).ID(), Worktree: s.repo.Path, Target: "HEAD~1"})
	got, _ = a.UICommandResult(next.RequestID)
	if got.Status != "canceled" || p.fileJob.Seq == old {
		t.Fatal("new locate did not cancel the old open", got)
	}
	a.completeTask(&p.fileJob, old, func() { a.addPage(s, newPage(p.repo, "wrong2", "compare")) }, nil, cmdkernel.DiscardCanceledRead)
	if s.pages.Len() != n {
		t.Fatal("old open overtook the new locate")
	}
	s.locateJob.Stop()
}
func TestResultAdaptiveFocusAndF3KeepsEditorFindPriority(t *testing.T) {
	a, _, wait := readingFixture(t)
	query := "e"
	readRun(t, a, wait, "code.search", historyExample{Query: &query})
	p := a.current().current()
	tt := ui.NewTester(a.view, 1100, 800)
	settleKeyboard(tt)
	for _, spec := range []struct {
		key    ui.Key
		region string
	}{{ui.Key2, "search-results"}, {ui.KeyF, "search-input"}, {ui.Key4, "search-context"}} {
		tt.Key(ui.Cmd, spec.key)
		settleKeyboard(tt)
		if a.UIState().Focus.Region != spec.region {
			t.Fatal("adaptive focus", spec.region, a.UIState().Focus)
		}
	}
	before := p.search.Row()
	tt.Key(0, ui.KeyF3)
	settleKeyboard(tt)
	if p.search.Row() != min(before+1, len(p.search.Matches())-1) {
		t.Fatal("F3 did not step results")
	}
	// Cover active search context focus in the session's stable focus key.
	if a.UIState().Focus.Key != pageFocusKey(p, "search-context") {
		t.Fatal("context lost keyboard focus")
	}
}

func TestResultF3DoesNotInterceptEditorFindOrModal(t *testing.T) {
	a, _, _ := readingFixture(t)
	tt := ui.NewTester(a.view, 1100, 800)
	settleKeyboard(tt)
	tt.Key(ui.Cmd, ui.Key4)
	settleKeyboard(tt)
	tt.Key(ui.Cmd, ui.KeyF)
	settleKeyboard(tt)
	before := a.commands.Len()
	tt.Key(0, ui.KeyF3)
	settleKeyboard(tt)
	if a.commands.Len() != before {
		t.Fatal("F3 in editor find dispatched result navigation")
	}
	installSettingsViewFixture(a)
	settleKeyboard(tt)
	before = a.commands.Len()
	tt.Key(0, ui.KeyF3)
	settleKeyboard(tt)
	if a.commands.Len() != before {
		t.Fatal("F3 escaped modal")
	}
}

func TestBlameOpenUsesLineCommitAndRetainsPageSelection(t *testing.T) {
	a, source, wait := readingFixture(t)
	rev := source.Comparison().New
	readRun(t, a, wait, "file.blame", tabExample{Path: "README.md", Revision: rev})
	s := a.current()
	p := s.current()
	readRun(t, a, wait, "blame.select", searchExample{Line: "3"})
	oid := p.blame.Lines()[p.blame.Row()].OID
	readRun(t, a, wait, "blame.open", cmdexec.Empty{})
	if s.current() == p || s.current().CommitID() != oid {
		t.Fatal("Blame opened a different commit")
	}
	if p.blame.SelectedLine() != 3 {
		t.Fatal("opening attribution lost source selection")
	}
	// Selection state remains independently queryable on the inactive source tab.
	for _, page := range a.UIState().Repositories[0].Pages {
		if page.ID == p.ID() && page.BlameNavigation.Line != 3 {
			t.Fatal("inactive blame state lost")
		}
	}
}
