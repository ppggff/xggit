package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"xggit/internal/blameui"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func blameFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result) {
	t.Helper()
	a, source, wait := readingFixture(t)
	readRun(t, a, wait, "file.blame", tabExample{Path: "README.md", Revision: source.Comparison().New})
	return a, a.current().current(), wait
}
func TestBlameColumnsFactsSaveFailureRetryAndSnapshotInstallation(t *testing.T) {
	a, p, _ := blameFixture(t)
	ensureUndoStorage(t, a)
	args := rectExample{Page: p.ID(), ColumnOrder: []string{"author", "commit", "line", "text"}, ColumnWidths: []cmdexec.ColumnWidth{{ID: "author", Width: "140"}}}
	result := a.ExecuteUICommand(a.pageCommandRequest("blame.columns", string(cmdexec.EncodeArgs(args))))
	if result.Status != "completed" || a.tabLayouts[p.Kind()].Primary.Widths["author"] != 140 || len(presentationFacts(result, "reading.presentation.applied")) != 1 {
		t.Fatal(result)
	}
	path := filepath.Join(workspacePath(), "session.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state := a.blameColumnsState(p)
	state.Order[0] = "mutated"
	state.Widths[0].Width = "1"
	if a.tabLayouts[p.Kind()].Primary.Order[0] != "author" || a.tabLayouts[p.Kind()].Primary.Widths["author"] != 140 {
		t.Fatal("query leaked writable columns")
	}
	if err = os.Chmod(workspacePath(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
	args.ColumnWidths[0].Width = "180"
	failed := a.ExecuteUICommand(a.pageCommandRequest("blame.columns", string(cmdexec.EncodeArgs(args))))
	after, err := os.ReadFile(path)
	if failed.Status != "failed" || a.tabLayouts[p.Kind()].Primary.Widths["author"] != 180 || len(presentationFacts(failed, "reading.presentation.applied")) != 1 || len(presentationFacts(failed, "blame.columns.saved")) != 0 || err != nil || !bytes.Equal(before, after) {
		t.Fatal("lost applied prefix or old durable state", failed.Status, failed.Error, err)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	retry := a.ExecuteUICommand(a.pageCommandRequest("blame.columns", string(cmdexec.EncodeArgs(args))))
	if retry.Status != "completed" || len(presentationFacts(retry, "reading.presentation.applied")) != 0 || len(presentationFacts(retry, "blame.columns.saved")) != 1 {
		t.Fatal(retry)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	next := newPage(p.repo, "restored", "blame")
	restorePageReading(next, saved.Sessions[0].Pages[1].Reading)
	restarted := &App{}
	restarted.restoreTabLayouts(saved.TabLayouts, saved.ActiveRepo, saved.Sessions, saved.SourceReadings)
	if !reflect.DeepEqual(a.blameColumnsState(p), restarted.blameColumnsState(next)) || next.blame.Delivery().Version != 0 || next.blameSource.owner != nil {
		t.Fatal("restoration replayed or lost columns")
	}
	for _, layout := range []ui.TableLayout{{Order: []string{"提交", "作者", "行", "内容"}, Widths: map[string]float32{"作者": 160}}, {Order: []string{"Commit", "Author", "Line", "Content"}, Widths: map[string]float32{"Author": 160}}} {
		legacy := &App{tabLayouts: make(map[pagekind.Kind]tabLayout)}
		legacy.restoreTabLayouts(nil, "", []savedSession{{Pages: []savedPage{savedPage{Kind: next.Kind(), Reading: &pageReading{BlameColumns: layout}}}}}, nil)
		if !reflect.DeepEqual(legacy.tabLayouts[next.Kind()].Primary.Order, []string{"commit", "author", "line", "text"}) || legacy.tabLayouts[next.Kind()].Primary.Widths["author"] != 160 {
			t.Fatal("valid current layout lost")
		}
	}
	original, roots := cmdkernel.Key(capturePage(p)), a.commands.Len()
	for _, bad := range []rectExample{{ColumnWidths: []cmdexec.ColumnWidth{{ID: "author", Width: "NaN"}}}, {ColumnOrder: []string{"author", "author"}}, {ColumnOrder: []string{"unknown"}}, {ColumnOrder: []string{"author"}, ProjectionToken: "stale"}} {
		r := a.ExecuteUICommand(a.pageCommandRequest("blame.columns", string(cmdexec.EncodeArgs(bad))))
		if r.Status != "rejected" || cmdkernel.Key(capturePage(p)) != original || a.commands.Len() != roots {
			t.Fatal("invalid layout changed state", r)
		}
	}
}
func TestBlameNativePendingRelativeGestureCannotAcquireNewSelection(t *testing.T) {
	for _, label := range []string{"定位归因", "上一归因段", "下一归因段"} {
		t.Run(label, func(t *testing.T) {
			a, p, wait := blameFixture(t)
			// Alternate groups preserve the intrinsic lines, but give both group buttons
			// valid distinct semantic destinations without another Git read.
			showBlameLines(p, []gitread.BlameLine{{Line: 1, OID: strings.Repeat("a", 40)}, {Line: 2, OID: strings.Repeat("b", 40)}, {Line: 3, OID: strings.Repeat("c", 40)}})
			p.blame = p.blame.WithRow(1)
			tt := ui.NewTester(func(c *ui.Context) { a.blameView(c, a.current(), p) }, 800, 400)
			rect, ok := tt.Find(label)
			if !ok {
				t.Fatal("missing real control", label)
			}
			x, y := rect.X+rect.W/2, rect.Y+rect.H/2
			tt.Press(x, y)
			readRun(t, a, wait, "blame.select", searchExample{Line: "1", Reveal: cmdexec.Bool(false)})
			roots := a.commands.Len()
			tt.Frame()
			tt.Release(x, y)
			if a.commands.Len() != roots || p.blame.Row() != 0 {
				t.Fatal("pending gesture targeted replacement selection", a.error)
			}
		})
	}
}
func TestBlameNativeColumnsPreviewIsNotSavedAndReleasePublishesOneRoot(t *testing.T) {
	a, p, _ := blameFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.blameView(c, a.current(), p) }, 900, 400)
	tt.Frame()
	author, ok := tt.Find("作者")
	if !ok {
		t.Fatal("missing author header")
	}
	x, y := author.X-12, author.Y+author.H/2
	for trial := author.X - 20; trial < author.X; trial++ {
		tt.Move(trial, y)
		if tt.Cursor() == ui.CursorResizeEW {
			x = trial
			break
		}
	}
	roots := a.commands.Len()
	tt.Press(x, y)
	tt.Move(x-25, y)
	if a.commands.Len() != roots || len(captureReading(p).BlameColumns.Widths) != 0 {
		t.Fatal("drag preview leaked into business snapshot")
	}
	tt.Release(x-25, y)
	if a.commands.Len() != roots+1 || a.tabLayouts[p.Kind()].Primary.Widths["commit"] <= 0 {
		t.Fatal("release did not publish actual columns", a.error, a.tabLayouts[p.Kind()].Primary)
	}
	result := mustUICommandResult(t, a, a.commands.LatestID())
	if result.CommandID != "blame.columns" || result.Status != "completed" || len(presentationFacts(result, "reading.presentation.applied")) != 1 {
		t.Fatal(result)
	}
}
func TestBlameNativeScrollRefreshSuccessFailureAndSnapshotKeepViewport(t *testing.T) {
	a, p, wait := blameFixture(t)
	var content strings.Builder
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&content, "row %03d\n", i)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "long.txt"), []byte(content.String()), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "add", "long.txt")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	cmd = exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "commit", "-m", "long blame")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	cmd = exec.Command("git", "-C", p.repo.Path, "rev-parse", "HEAD")
	oid, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "file.blame", tabExample{Path: "long.txt", Revision: strings.TrimSpace(string(oid))})
	p = a.current().current()
	tt := ui.NewTester(func(c *ui.Context) { a.blameView(c, a.current(), p) }, 850, 330)
	list, ok := tt.Find("Blame 列表")
	if !ok {
		t.Fatal("missing table")
	}
	tt.Scroll(list.X+list.W-20, list.Y+list.H/2, 0, 1200)
	tt.Frame()
	wanted := captureReading(p).Blame
	if wanted.Row <= 20 {
		t.Fatal("actual native scroll did not move", wanted)
	}
	// A line that is chosen without scrolling also records where the list is.
	readRun(t, a, wait, "blame.select", searchExample{Line: "2", Reveal: cmdexec.Bool(false)})
	if p.blame.Row() != 1 || p.blame.Position() != wanted {
		t.Fatal("selection did not record the position", p.blame.Row(), p.blame.Position(), wanted)
	}
	selected := p.blame.Row()
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	tt.Frame()
	if p.blameViewport() != wanted || p.blame.Row() != selected {
		t.Fatal("refresh lost current native pose", wanted, p.blameViewport())
	}
	// Ordinary scrolling remains a native primitive during an owned read.
	// A successful async result must not restore the older request-time pose.
	queue := fileSelectionQueue(a)
	pending := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	for !p.primaryJob.Busy {
		fileSelectionApply(t, queue)
	}
	tt.Frame()
	tt.Scroll(list.X+list.W-20, list.Y+list.H/2, 0, 400)
	tt.Frame()
	latest := p.blameViewport()
	if latest.Row <= wanted.Row {
		t.Fatal("scroll during refresh did not move", latest, wanted)
	}
	pending = waitReadLifecycle(t, a, queue, pending)
	tt.Frame()
	if pending.Status != "completed" || p.blameViewport() != latest {
		t.Fatal("async refresh overwrote later native scroll", pending.Status, latest, p.blameViewport())
	}
	wanted = latest
	wait = func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, queue, r) }
	// A missing current path makes the real Git refresh fail. The last accepted
	// rows and exact posture survive; no false ready fact is published.
	p.installPageState(p.WithPath("missing.txt"))
	result := wait(a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}")))
	tt.Frame()
	if result.Status != "failed" || len(presentationFacts(result, "page.body.failed")) != 1 || len(presentationFacts(result, "page.body.ready")) != 0 || len(p.blame.Lines()) != 300 || p.blameViewport() != wanted {
		t.Fatal("failure replaced actual body/pose", result.Status, result.Error, p.blameViewport())
	}
	p.installPageState(p.WithPath("long.txt"))
	saved := capturePage(p)
	saved.Inputs.Text = "unsubmitted blame draft"
	b := &App{prefs: defaults()}
	dest := newPage(p.repo, "restored", "blame")
	owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
	b.sessions = workspacenav.Of(owner)
	q := fileSelectionQueue(b)
	dest.awaitRestore(&saved)
	roots := b.commands.Len()
	b.readRestoredPage(owner, dest)
	for dest.primaryJob.Busy {
		fileSelectionApply(t, q)
	}
	ui.NewTester(func(c *ui.Context) { b.blameView(c, owner, dest) }, 850, 330).Frame()
	if dest.blameViewport() != wanted || dest.blame.Row() != selected || b.commands.Len() != roots || dest.blame.Delivery().Version != 0 || dest.timeline.Draft().Text() != "unsubmitted blame draft" {
		t.Fatal("cold snapshot lost state or replayed", dest.blameViewport(), dest.timeline.Draft().Text(), b.error)
	}
}
func TestBlameReadQueuedLateResultCannotReplaceClosedOrSupersededPage(t *testing.T) {
	for _, change := range []string{"cancel", "close", "replace"} {
		t.Run(change, func(t *testing.T) {
			a, p, _ := blameFixture(t)
			s := a.current()
			q := fileSelectionQueue(a)
			original := p.blame.Lines()
			started := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
			if started.Status != "accepted" {
				t.Fatal(started)
			}
			for !p.primaryJob.Busy {
				fileSelectionApply(t, q)
			}
			var callback func()
			select {
			case callback = <-q:
			case <-time.After(5 * time.Second):
				t.Fatal("read did not complete")
			}
			switch change {
			case "cancel":
				request := a.jobCancelRequest(&p.primaryJob)
				if request == nil {
					t.Fatal("missing original task cancel")
				}
				a.cancelTaskFromUI(request)
			case "close":
				themeRun(t, a, "page.close", cmdexec.Address{Page: p.ID()})
			case "replace":
				p.installPageState(p.WithPath("replacement.txt"))
			}
			callback()
			result := waitReadLifecycle(t, a, q, mustUICommandResult(t, a, started.RequestID))
			if result.Status == "completed" || len(presentationFacts(result, "page.body.ready")) != 0 || !reflect.DeepEqual(p.blame.Lines(), original) {
				t.Fatal("late read installed into replaced target", result.Status)
			}
			if change == "close" && s.current() == p {
				t.Fatal("source stayed open")
			}
		})
	}
}
func TestBlameHostRejectsFrozenMenuAndRowFromReplacedFrame(t *testing.T) {
	a, p, _ := blameFixture(t)
	frame := blameFrame{}
	ui.NewTester(func(c *ui.Context) { frame = a.projectBlame(c, a.current(), p) }, 850, 350)
	s := a.current()
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	r := blameui.Report{Scene: frame.drawn.Values.Scene, DocumentID: frame.drawn.Document, Error: "component error"}
	if err := a.consumeBlameReport(frame, r); err == nil || err.Error() != r.Error {
		t.Fatal("lost current error", err)
	}
	s.pages.Select(other)
	s.pages.Select(p)
	if err := a.consumeBlameReport(frame, r); err != nil {
		t.Fatal("old mount published its error", err)
	}
	ui.NewTester(func(c *ui.Context) { frame = a.projectBlame(c, s, p) }, 850, 350)
	row, _ := frame.model.Document().Row(0)
	action := blameui.Action{Scene: frame.drawn.Values.Scene, DocumentID: frame.drawn.Document, Token: frame.token, Kind: "select", Source: "button", Line: row.Line, OID: row.OID}
	p.installPageState(p.WithRevision("replacement"))
	roots := a.commands.Len()
	err := a.consumeBlameReport(frame, blameui.Report{Scene: frame.drawn.Values.Scene, DocumentID: frame.drawn.Document, Actions: []blameui.Action{action}})
	if err == nil || a.commands.Len() != roots {
		t.Fatal("old row acquired replacement page")
	}
}

func TestBlameNativeIdentityMenuCopiesOriginalRowAndRejectsLaterSelection(t *testing.T) {
	for _, stale := range []bool{false, true} {
		t.Run(fmt.Sprint(stale), func(t *testing.T) {
			a, p, wait := blameFixture(t)
			tt := ui.NewTester(func(c *ui.Context) { a.blameView(c, a.current(), p) }, 850, 350)
			if err := tt.RightClick("hello"); err != nil {
				t.Fatal(err)
			}
			if len(tt.Menu()) == 0 {
				t.Fatal("missing native row menu")
			}
			if stale {
				readRun(t, a, wait, "blame.select", searchExample{Line: "2", Reveal: cmdexec.Bool(false)})
				tt.Frame()
			}
			roots := a.commands.Len()
			beforeClipboard := tt.Clipboard()
			if err := tt.ChooseMenuItem("搜索作者", "复制姓名"); err != nil {
				t.Fatal(err)
			}
			if stale {
				if a.commands.Len() != roots || tt.Clipboard() != beforeClipboard {
					t.Fatal("old row menu acquired new selection", a.error, a.commands.Len()-roots, tt.Clipboard(), beforeClipboard)
				}
				return
			}
			if tt.Clipboard() != "Reading Fixture" || a.commands.Len() != roots+1 {
				t.Fatal("original row identity copy failed", tt.Clipboard(), a.error, a.commands.Len()-roots)
			}
			result := mustUICommandResult(t, a, a.commands.LatestID())
			if result.CommandID != "clipboard.copy" || result.Status != "completed" || len(presentationFacts(result, "clipboard.written")) != 1 {
				t.Fatal("missing actual clipboard fact", result)
			}
		})
	}
}
