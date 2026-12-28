package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func longSearchFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result) {
	t.Helper()
	a, source, wait := readingFixture(t)
	var text strings.Builder
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&text, "target row %03d\n", i)
	}
	if err := os.WriteFile(filepath.Join(source.repo.Path, "long.txt"), []byte(text.String()), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "-C", source.repo.Path, "-c", "core.hooksPath=/dev/null", "add", "long.txt")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("target")})
	p := a.current().current()
	if len(p.search.Matches()) != 300 {
		t.Fatal("actual Git hits", len(p.search.Matches()))
	}
	return a, p, wait
}
func TestSearchNativePendingGestureCannotAcquireReplacementSelectionOrScene(t *testing.T) {
	for _, change := range []string{"selection", "scene"} {
		for _, label := range []string{"上一个搜索结果", "下一个搜索结果", "所选结果在新标签页打开"} {
			t.Run(change+label, func(t *testing.T) {
				a, p, wait := resultSearchFixture(t)
				readRun(t, a, wait, "search.select", searchExample{Path: p.search.Matches()[1].Path, Line: strconv.Itoa(p.search.Matches()[1].Line), Reveal: cmdexec.Bool(false)})
				tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.current(), p) }, 900, 450)
				rect, ok := tt.Find(label)
				if !ok {
					t.Fatal("missing actual control", label)
				}
				x, y := rect.X+rect.W/2, rect.Y+rect.H/2
				tt.Press(x, y)
				if change == "selection" {
					readRun(t, a, wait, "search.select", searchExample{Path: p.search.Matches()[0].Path, Line: strconv.Itoa(p.search.Matches()[0].Line), Reveal: cmdexec.Bool(false)})
				} else {
					a.current().commandEpoch++
				}
				roots, row := a.commands.Len(), p.search.Row()
				tt.Frame()
				tt.Release(x, y)
				if a.commands.Len() != roots || p.search.Row() != row {
					t.Fatal("old press retargeted", a.error, a.commands.Len()-roots)
				}
			})
		}
	}
}
func TestSearchColumnsSaveFailurePrefixRetryConversionAndDetachedQuery(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	ensureUndoStorage(t, a)
	args := rectExample{Page: p.ID(), ColumnOrder: []string{"line", "path", "text"}, ColumnWidths: []cmdexec.ColumnWidth{{ID: "path", Width: "280"}}}
	first := a.ExecuteUICommand(a.pageCommandRequest("search.columns", string(cmdexec.EncodeArgs(args))))
	if first.Status != "completed" || len(presentationFacts(first, "reading.presentation.applied")) != 1 {
		t.Fatal(first)
	}
	path := filepath.Join(workspacePath(), "session.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state := a.searchColumnsState(p)
	state.Order[0] = "mutated"
	state.Widths[0].Width = "1"
	if a.tabLayouts[p.Kind()].Primary.Order[0] != "line" || a.tabLayouts[p.Kind()].Primary.Widths["path"] != 280 {
		t.Fatal("query leaked")
	}
	if err = os.Chmod(workspacePath(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
	args.ColumnWidths[0].Width = "310"
	failed := a.ExecuteUICommand(a.pageCommandRequest("search.columns", string(cmdexec.EncodeArgs(args))))
	after, err := os.ReadFile(path)
	if failed.Status != "failed" || a.tabLayouts[p.Kind()].Primary.Widths["path"] != 310 || len(presentationFacts(failed, "reading.presentation.applied")) != 1 || len(presentationFacts(failed, "search.columns.saved")) != 0 || err != nil || !bytes.Equal(before, after) {
		t.Fatal("lost prefix/durable", failed.Status, failed.Error, err)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	retry := a.ExecuteUICommand(a.pageCommandRequest("search.columns", string(cmdexec.EncodeArgs(args))))
	if retry.Status != "completed" || len(presentationFacts(retry, "reading.presentation.applied")) != 0 || len(presentationFacts(retry, "search.columns.saved")) != 1 {
		t.Fatal(retry)
	}
	var saved workspaceState
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	next := newPage(p.repo, "restored", "search")
	restorePageReading(next, saved.Sessions[0].Pages[1].Reading)
	restarted := &App{}
	restarted.restoreTabLayouts(saved.TabLayouts, saved.ActiveRepo, saved.Sessions, saved.SourceReadings)
	if !reflect.DeepEqual(restarted.searchColumnsState(next), a.searchColumnsState(p)) || next.search.Delivery().Version != 0 {
		t.Fatal("restore layout")
	}
	for _, keys := range [][]string{{"文件", "行", "内容"}, {"File", "Line", "Content"}} {
		legacy := &App{tabLayouts: make(map[pagekind.Kind]tabLayout)}
		legacy.restoreTabLayouts(nil, "", []savedSession{{Pages: []savedPage{savedPage{Kind: next.Kind(), Reading: &pageReading{MatchesColumns: ui.TableLayout{Order: keys, Widths: map[string]float32{keys[0]: 330}}}}}}}, nil)
		if !reflect.DeepEqual(legacy.tabLayouts[next.Kind()].Primary.Order, []string{"path", "line", "text"}) || legacy.tabLayouts[next.Kind()].Primary.Widths["path"] != 330 {
			t.Fatal("current layout lost")
		}
	}
	original, roots := cmdkernel.Key(capturePage(p)), a.commands.Len()
	for _, bad := range []rectExample{{ColumnOrder: []string{"path", "path"}}, {ColumnWidths: []cmdexec.ColumnWidth{{ID: "text", Width: "NaN"}}}, {ColumnOrder: []string{"unknown"}}, {ColumnOrder: []string{"path"}, ProjectionToken: "stale"}} {
		got := a.ExecuteUICommand(a.pageCommandRequest("search.columns", string(cmdexec.EncodeArgs(bad))))
		if got.Status != "rejected" || a.commands.Len() != roots || cmdkernel.Key(capturePage(p)) != original {
			t.Fatal("invalid columns changed", got)
		}
	}
}
func TestSearchNativeColumnPreviewAndSplitPublishOnlyAtRelease(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.current(), p) }, 900, 450)
	tt.Frame()
	line, ok := tt.Find("行")
	if !ok {
		t.Fatal("missing actual line header")
	}
	file, ok := tt.Find("文件")
	if !ok {
		t.Fatal("missing actual file header")
	}
	// The line title is right aligned. Find the resize handle between
	// the two titles without assuming a fixed gap from the line text.
	x, y := line.X, line.Y+line.H/2
	for ; x > file.X+file.W; x-- {
		tt.Move(x, y)
		if tt.Cursor() == ui.CursorResizeEW {
			break
		}
	}
	if x <= file.X+file.W {
		t.Fatal("no resize handle between file and line headers", file, line)
	}
	roots := a.commands.Len()
	tt.Press(x, y)
	tt.Move(x-25, y)
	if a.commands.Len() != roots || len(captureReading(p).MatchesColumns.Widths) != 0 {
		t.Fatal("native columns preview persisted")
	}
	tt.Release(x-25, y)
	if a.commands.Len() != roots+1 || a.tabLayouts[p.Kind()].Primary.Widths["path"] <= 0 {
		t.Fatal("no formal column release", a.error, a.tabLayouts[p.Kind()].Primary)
	}
	got := mustUICommandResult(t, a, a.commands.LatestID())
	if got.CommandID != "search.columns" {
		t.Fatal(got)
	}
	split, ok := tt.Find("layout-resize/search-results")
	if !ok {
		t.Fatal("missing split")
	}
	x, y = split.X+split.W/2, split.Y+split.H/2
	for trial := split.Y; trial < split.Y+split.H; trial++ {
		tt.Move(x, trial)
		if tt.Cursor() == ui.CursorResizeNS {
			y = trial
			break
		}
	}
	roots = a.commands.Len()
	before := a.tabLayouts[p.Kind()].PaneSplit
	tt.Press(x, y)
	tt.Move(x, y-30)
	if a.commands.Len() != roots || a.tabLayouts[p.Kind()].PaneSplit != before || captureReading(p).SearchSplit != 0 {
		t.Fatal("split preview persisted")
	}
	tt.Release(x, y-30)
	if a.commands.Len() != roots+1 || a.tabLayouts[p.Kind()].PaneSplit == before {
		t.Fatal("no formal split release", a.error, a.tabLayouts[p.Kind()].PaneSplit, before)
	}
}
func TestSearchSnapshotRepeatedPendingRestoreKeepsDraftAnchorAndAppliedQuery(t *testing.T) {
	a, p, wait := longSearchFixture(t)
	readRun(t, a, wait, "search.select", searchExample{Path: p.search.Matches()[1].Path, Line: strconv.Itoa(p.search.Matches()[1].Line), Reveal: cmdexec.Bool(false)})
	tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.current(), p) }, 850, 330)
	list, ok := tt.Find("代码搜索结果")
	if !ok {
		t.Fatal("missing table")
	}
	tt.Scroll(list.X+list.W-20, list.Y+list.H/2, 0, 1400)
	tt.Frame()
	wanted := captureReading(p).Matches
	if wanted.Row < 20 {
		t.Fatal("scroll failed", wanted)
	}
	readRun(t, a, wait, "search.input", historyMenuInput{Query: cmdexec.Text("unsubmitted [ draft"), Regexp: cmdexec.Bool(true)})
	saved := capturePage(p)
	saved.Reading.SearchX, saved.Reading.SearchY = 11, 17
	for repeat := 0; repeat < 2; repeat++ {
		b := &App{prefs: defaults()}
		dest := newPage(p.repo, "restored", "search")
		owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
		b.sessions = workspacenav.Of(owner)
		q := fileSelectionQueue(b)
		dest.awaitRestore(&saved)
		b.readRestoredPage(owner, dest)
		for !dest.searchWaiting() && dest.primaryJob.Busy {
			fileSelectionApply(t, q)
		}
		if !dest.searchWaiting() {
			t.Fatal("no pending search snapshot", b.error)
		}
		// Rebuilding while the applied query has not returned must preserve original
		// snapshot data, including independent visible anchor and input drafts.
		ui.NewTester(func(c *ui.Context) { b.matchesView(c, owner, dest) }, 850, 330).Frame()
		pending := pageSnapshot(dest)
		if pending.AppliedSearch != "target" || pending.Inputs.Text != "unsubmitted [ draft" || pending.Reading.MatchesAnchor == nil || *pending.Reading.MatchesAnchor != *saved.Reading.MatchesAnchor || pending.Reading.SearchY != 17 || b.commands.Len() != 0 {
			t.Fatal("pending restart lost accepted state", pending, b.error)
		}
		saved = pending
		for dest.primaryJob.Busy || dest.searchJob.Busy {
			fileSelectionApply(t, q)
		}
		ui.NewTester(func(c *ui.Context) { b.matchesView(c, owner, dest) }, 850, 330).Frame()
		if len(dest.search.Matches()) != 300 || dest.search.Row() != 1 || dest.searchViewport() != wanted || dest.search.Query().Text != "target" || dest.timeline.Draft().Text() != "unsubmitted [ draft" || b.commands.Len() != 0 || dest.search.Delivery().Version != 0 || len(b.prefs.Searches) != 0 {
			t.Fatal("snapshot replayed or lost actual state", dest.searchViewport(), wanted, dest.timeline.Draft().Text(), b.error)
		}
		owner.stop()
	}
}
func TestSearchReadQueuedLateCompletionCannotReplaceCanceledClosedOrRevisedPage(t *testing.T) {
	for _, change := range []string{"cancel", "close", "replace"} {
		t.Run(change, func(t *testing.T) {
			a, p, _ := resultSearchFixture(t)
			q := fileSelectionQueue(a)
			original := append([]gitread.Match(nil), p.search.Matches()...)
			started := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
			for !p.primaryJob.Busy {
				fileSelectionApply(t, q)
			}
			var callback func()
			select {
			case callback = <-q:
			case <-time.After(5 * time.Second):
				t.Fatal("read not queued")
			}
			switch change {
			case "cancel":
				a.cancelTaskFromUI(a.jobCancelRequest(&p.primaryJob))
			case "close":
				themeRun(t, a, "page.close", cmdexec.Address{Page: p.ID()})
			case "replace":
				p.installPageState(p.WithRevision("replacement"))
			}
			callback()
			got := waitReadLifecycle(t, a, q, mustUICommandResult(t, a, started.RequestID))
			if got.Status == "completed" || len(presentationFacts(got, "page.body.ready")) != 0 || !reflect.DeepEqual(p.search.Matches(), original) {
				t.Fatal("late result installed", got.Status)
			}
		})
	}
}
func TestSearchSnapshotMissingSelectedTargetDoesNotReuseOtherFileContextPose(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	saved := capturePage(p)
	saved.Reading.MatchTarget = &searchread.Target{Path: "removed.txt", Line: 100}
	saved.Reading.SearchX, saved.Reading.SearchY = 43, 87
	b := &App{prefs: defaults()}
	next := newPage(p.repo, "restored", "search")
	s := &session{repo: p.repo, pages: workspacenav.Of(next)}
	b.sessions = workspacenav.Of(s)
	q := fileSelectionQueue(b)
	next.awaitRestore(&saved)
	b.readRestoredPage(s, next)
	for next.primaryJob.Busy || next.searchJob.Busy {
		fileSelectionApply(t, q)
	}
	if next.search.Row() != 0 || captureReading(next).SearchX != 0 || captureReading(next).SearchY != 0 || b.commands.Len() != 0 {
		t.Fatal("old file pose reused", next.search.Row(), captureReading(next), b.error)
	}
	// Between cursor acceptance and target preparation, the old body must not be
	// projected or snapshotted as the new target's context.
	p.search = p.search.ScrolledTo(search.Saved{SearchX: 19, SearchY: 29})
	selectRows(p, p.search.Row()+1)
	var frame searchFrame
	ui.NewTester(func(c *ui.Context) { frame = a.projectSearch(c, a.current(), p) }, 850, 330)
	if frame.model.Values().ContextReady || captureReading(p).SearchY != 0 {
		t.Fatal("old context advertised as current")
	}
	s.stop()
}

func TestSearchBindingPreparationFailureSettlesOriginalTask(t *testing.T) {
	for _, kind := range []string{"grep", "context"} {
		t.Run(kind, func(t *testing.T) {
			a, p, wait := resultSearchFixture(t)
			// Invalid adapter fails Bind before transport execution. This is a local
			// preparation test, not SSH integration evidence.
			p.repo.Endpoint = gitread.SSHConfig{Host: "unused.invalid", Adapter: "invalid"}
			var got cmdexec.Result
			if kind == "grep" {
				got = wait(a.ExecuteUICommand(a.pageCommandRequest("history.search", string(cmdexec.EncodeArgs(searchExample{Kind: "code", Query: cmdexec.Text("new")})))))
			} else {
				p.installPageState(p.WithRevision("WORKTREE"))
				hit := p.search.Matches()[len(p.search.Matches())-1]
				got = wait(a.ExecuteUICommand(a.pageCommandRequest("search.select", string(cmdexec.EncodeArgs(searchExample{Path: hit.Path, Line: strconv.Itoa(hit.Line), Reveal: cmdexec.Bool(false)})))))
			}
			if got.Status != "failed" || len(got.Tasks) == 0 || got.Tasks[len(got.Tasks)-1].Status != "error" {
				t.Fatal("preparation error silently succeeded", got.Status, got.Error, got.Tasks)
			}
			if kind == "grep" && p.primaryJob.Err == "" || kind == "context" && p.searchJob.Err == "" {
				t.Fatal("missing failure state")
			}
			if len(presentationFacts(got, "page.body.ready")) != 0 {
				t.Fatal("false ready")
			}
		})
	}
}
func TestSearchFailedSnapshotRefreshRetriesAppliedQueryWithoutSubmittingDraft(t *testing.T) {
	_, p, _ := resultSearchFixture(t)
	saved := capturePage(p)
	saved.Inputs.Text = "unsubmitted [ draft"
	saved.Inputs.Regexp = true
	b := &App{prefs: defaults()}
	dest := newPage(p.repo, "restored", "search")
	s := &session{repo: p.repo, pages: workspacenav.Of(dest)}
	b.sessions = workspacenav.Of(s)
	q := fileSelectionQueue(b)
	dest.awaitRestore(&saved)
	b.readRestoredPage(s, dest)
	for !dest.searchWaiting() && dest.primaryJob.Busy {
		fileSelectionApply(t, q)
	}
	if !dest.searchWaiting() {
		t.Fatal("missing pending snapshot", b.error)
	}
	// Retire the original worker; the installed snapshot remains retry data.
	dest.primaryJob.Stop()
	dest.primaryJob.Err = "transient grep failure"
	roots := b.commands.Len()
	got := waitReadLifecycle(t, b, q, b.ExecuteUICommand(b.pageCommandRequest("page.refresh", "{}")))
	if got.Status != "completed" || len(dest.search.Matches()) != len(p.search.Matches()) || dest.search.Query().Text != p.search.Query().Text || dest.timeline.Draft().Text() != "unsubmitted [ draft" || dest.searchWaiting() || b.commands.Len() != roots+1 || len(presentationFacts(got, "page.body.ready")) != 2 || len(b.prefs.Searches) != 0 {
		t.Fatal("snapshot retry lost actual query/state", got.Status, got.Error, b.error, dest.timeline.Draft().Text(), len(dest.search.Matches()), len(got.Receipts))
	}
	s.stop()
}

func TestSearchNativeMenuUsesAcceptedRowAndFrozenOpeningScope(t *testing.T) {
	for _, stale := range []bool{false, true} {
		t.Run(fmt.Sprint(stale), func(t *testing.T) {
			a, p, _ := resultSearchFixture(t)
			q := fileSelectionQueue(a)
			tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.current(), p) }, 900, 450)
			target := p.search.Matches()[len(p.search.Matches())-1]
			if err := tt.RightClick(target.Text); err != nil {
				t.Fatal(err)
			}
			if len(tt.Menu()) == 0 || p.search.Row() != len(p.search.Matches())-1 || p.search.Marked().Len() != 1 {
				t.Fatal("row menu did not accept real candidate", p.search.Row(), tt.Menu(), a.error)
			}
			// Completion only changes the derived context. It must not invalidate this
			// menu's unchanged original selection and enabled semantic requests.
			for p.searchJob.Busy {
				fileSelectionApply(t, q)
			}
			tt.Frame()
			if stale {
				hit := p.search.Matches()[0]
				r := a.ExecuteUICommand(a.pageCommandRequest("search.select", string(cmdexec.EncodeArgs(searchExample{Path: hit.Path, Line: strconv.Itoa(hit.Line), Reveal: cmdexec.Bool(false)}))))
				waitReadLifecycle(t, a, q, r)
				tt.Frame()
			}
			roots, pages := a.commands.Len(), a.current().pages.Len()
			if err := tt.ChooseMenuItem("所选结果在新标签页打开"); err != nil {
				t.Fatal(err)
			}
			if stale {
				if a.commands.Len() != roots || a.current().pages.Len() != pages {
					t.Fatal("old menu acquired later selection", a.error)
				}
				return
			}
			if a.commands.Len() != roots+1 || a.current().pages.Len() != pages+1 {
				t.Fatal("known row menu did not execute", a.error)
			}
			got := waitReadLifecycle(t, a, q, mustUICommandResult(t, a, a.commands.LatestID()))
			dest := a.current().current()
			if got.Status != "completed" || got.CommandID != "results.open" || len(dest.search.Matches()) != 1 || dest.search.Matches()[0].Path != target.Path || dest.search.Matches()[0].Line != target.Line {
				t.Fatal("menu opened wrong actual subset", got.Status, got.Error, dest.search.Matches())
			}
			for _, fact := range presentationFacts(got, "search.context.target.applied") {
				if feature.LifecycleFact.In(fact.After) == nil || feature.LifecycleFact.In(fact.After).PageID != dest.ID() || feature.LifecycleFact.In(fact.After).Path != target.Path {
					t.Fatal("derived context lost destination", fact)
				}
			}
		})
	}
}

func TestSearchNativeRefreshPreservesLaterViewportAndFailedDraft(t *testing.T) {
	a, p, _ := longSearchFixture(t)
	q := fileSelectionQueue(a)
	tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, a.current(), p) }, 850, 330)
	list, ok := tt.Find("代码搜索结果")
	if !ok {
		t.Fatal("missing actual table")
	}
	tt.Scroll(list.X+list.W-20, list.Y+list.H/2, 0, 1100)
	tt.Frame()
	first := p.searchViewport()
	pending := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	for !p.primaryJob.Busy {
		fileSelectionApply(t, q)
	}
	tt.Frame()
	tt.Scroll(list.X+list.W-20, list.Y+list.H/2, 0, 350)
	tt.Frame()
	latest := p.searchViewport()
	if latest.Row <= first.Row {
		t.Fatal("scroll did not advance", latest, first)
	}
	refreshed := waitReadLifecycle(t, a, q, pending)
	tt.Frame()
	if refreshed.Status != "completed" || p.searchViewport() != latest {
		t.Fatal("read overwrote later pose", refreshed.Status, p.searchViewport(), latest)
	}
	failed := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.search", string(cmdexec.EncodeArgs(searchExample{Kind: "code", Query: cmdexec.Text("["), Regexp: cmdexec.Bool(true)})))))
	tt.Frame()
	if failed.Status != "failed" || len(p.search.Matches()) != 300 || p.search.Query().Text != "target" || p.timeline.Draft().Text() != "[" || p.searchViewport() != latest || len(presentationFacts(failed, "page.body.failed")) != 1 || len(presentationFacts(failed, "page.body.ready")) != 0 {
		t.Fatal("failed draft replaced accepted body", failed.Status, failed.Error, p.searchViewport(), latest)
	}
	retry := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}")))
	tt.Frame()
	if retry.Status != "completed" || p.timeline.Draft().Text() != "[" || !p.timeline.Draft().Regexp() || p.search.Query().Text != "target" || p.search.Query().Regexp || p.searchViewport() != latest {
		t.Fatal("refresh submitted draft or lost applied result", retry.Status, retry.Error, p.timeline.Draft().Text(), p.searchViewport())
	}
}

func TestSearchLoadedEmptyResultHasReadyFactsAndDirectSnapshot(t *testing.T) {
	a, _, wait := readingFixture(t)
	got := readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("absent-needle")})
	p := a.current().current()
	state := a.UIState().Repositories[0].Pages[a.current().pages.Index()]
	if len(p.search.Matches()) != 0 || !p.search.Shown() || !state.PrimaryReady || state.HistoryState != "loaded" || len(presentationFacts(got, "page.body.ready")) != 1 || feature.BodyFact.In(presentationFacts(got, "page.body.ready")[0].After).Count != 0 {
		t.Fatal("empty success misreported", state.PrimaryReady, state.HistoryState, got.Status)
	}
	saved := capturePage(p)
	b := &App{prefs: defaults()}
	dest := newPage(p.repo, "restored", "search")
	s := &session{repo: p.repo, pages: workspacenav.Of(dest)}
	b.sessions = workspacenav.Of(s)
	q := fileSelectionQueue(b)
	dest.awaitRestore(&saved)
	b.readRestoredPage(s, dest)
	for dest.primaryJob.Busy {
		fileSelectionApply(t, q)
	}
	if !primaryPageReady(dest) || b.commands.Len() != 0 || dest.search.Query().Text != "absent-needle" || dest.search.Delivery().Version != 0 {
		t.Fatal("empty snapshot replayed or not ready", b.error, dest.search.Query())
	}
	s.stop()
}

func TestCatalogReloadConcreteBodiesKeepTaskAuthorityAndActualPageTarget(t *testing.T) {
	for _, kind := range []string{"blame", "file-body"} {
		t.Run(kind, func(t *testing.T) {
			a, source, wait := readingFixture(t)
			if kind == "blame" {
				readRun(t, a, wait, "file.blame", tabExample{Path: "README.md", Revision: source.Comparison().New})
			} else {
				readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("hello")})
				readRun(t, a, wait, "search.open", searchExample{Path: "README.md", Line: "3"})
			}
			p := a.current().current()
			catalogLoadForTest(t, a)
			a.syncCatalog(p.repo)
			ref, ok := a.catalog.Store().Snapshot().Resolve(p.repo.Identity())
			if !ok {
				t.Fatal("missing source")
			}
			original, roots := p.fileBody.Text(), a.commands.Len()
			q := fileSelectionQueue(a)
			got := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("catalog.edit", string(cmdexec.EncodeArgs(sourceExample{Repository: ref.SourceID, Git: "/usr/bin/git"})))))
			if got.Status != "completed" || a.current().current() != p || a.commands.Len() != roots+1 {
				t.Fatal("compound source reload lost concrete read", kind, got.Status, got.Error)
			}
			actual := false
			for _, fact := range append(presentationFacts(got, "page.body.ready"), presentationFacts(got, "page.restored")...) {
				if feature.LifecycleFact.In(fact.After) != nil && feature.LifecycleFact.In(fact.After).PageID == p.ID() && feature.BodyFact.In(fact.After) != nil && feature.BodyFact.In(fact.After).Path == "README.md" {
					actual = true
				}
			}
			if !actual || kind == "blame" && len(p.blame.Lines()) != 3 || kind == "file-body" && (len(p.fileBody.Text()) == 0 || p.fileBody.Text() != original) {
				t.Fatal("lost concrete payload/actual lifecycle", kind, actual, len(p.blame.Lines()), len(p.fileBody.Text()))
			}
		})
	}
}
