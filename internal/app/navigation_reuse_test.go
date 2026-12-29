package app

import (
	"encoding/json"
	"testing"
	"time"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/navigator"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/sourceread"
)

// Install the same dormant snapshot as session restoration, leaving the
// foreground reader live so no lifecycle tick can preload the main page.
func dormantMain(t *testing.T, a *App, main *page) *page {
	t.Helper()
	s := a.current()
	reader := s.current()
	if reader == main {
		t.Fatal("missing foreground reader")
	}
	saved := capturePage(main)
	p := newPage(s.repo, saved.Title, saved.Kind)
	applyPageInputs(p, saved)
	p.awaitRestore(&saved)
	s.installSourcePages([]*page{p, reader}, 1, map[string]*page{})
	a.maintainPageRestores()
	if p.parkedReading() == nil || p.primaryJob.Busy {
		t.Fatal("inactive main was preloaded")
	}
	return p
}

func TestLocationFromRestoredReader(t *testing.T) {
	for _, target := range []string{"latest", "HEAD", "HEAD~1", "outside", "missing", "switch", "cancel"} {
		t.Run(target, func(t *testing.T) {
			a, p, wait := collaborationFixture(t)
			readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
			if target == "latest" || target == "outside" {
				readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("First"), Kind: "message"})
			}
			readRun(t, a, wait, "file.blame", tabExample{Path: "README.md"})
			s := a.current()
			reader := s.current()
			main := dormantMain(t, a, p)
			snapshot := main.parkedReading()
			command, arg := "history.locate", target
			switch target {
			case "latest":
				command, arg = "history.latest", ""
			case "outside", "switch", "cancel":
				arg = "HEAD"
			}
			pending := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, Source: "automation", ID: command, Arguments: cmdexec.EncodeArgs(tabExample{Repository: a.repositoryCommandKey(s), Page: reader.ID(), Target: arg})})
			if pending.Status != "accepted" {
				t.Fatal(pending.Status, pending.Error)
			}
			if target == "switch" || target == "cancel" {
				if target == "switch" {
					readRun(t, a, wait, "todo.open", cmdexec.Empty{})
				} else {
					request := a.jobCancelRequest(&reader.locationJob)
					if request == nil {
						t.Fatal("missing location cancel")
					}
					a.cancelTaskFromUI(request)
				}
				current := s.current()
				got := wait(pending)
				if got.Status == "completed" || s.current() != current || current == main || main.parkedReading() != snapshot || main.primaryReady {
					t.Fatal("late location took over restored page", got.Status, got.Error)
				}
				return
			}
			got := wait(pending)
			if target == "missing" {
				if got.Error == nil || s.current() != reader || main.parkedReading() != snapshot {
					t.Fatal("failed navigation changed saved page", got.Error)
				}
				return
			}
			if got.Error != nil {
				t.Fatal(got.Error)
			}
			if target == "outside" {
				if s.current().Kind() != "revision" || s.current().CommitSubject() != "Second" || main.parkedReading() != snapshot || main.timeline.Query().Text != "First" {
					t.Fatal("outside location lost saved scope", s.current().Kind(), main.timeline.Query())
				}
				return
			}
			want := "First"
			if target == "HEAD" {
				want = "Second"
			}
			if s.current() != main || !main.primaryReady || main.parkedReading() != nil || main.detail.Next().Reading != nil || main.CommitSubject() != want || main.timeline.Selected().Len() != 1 || s.pages.Len() != 2 {
				t.Fatalf("wrong restored selection: %s, ready %v, %s", s.current().Kind(), main.primaryReady, main.CommitSubject())
			}
			if target == "latest" && main.timeline.Query().Text != "First" {
				t.Fatal("lost saved filter", main.timeline.Query())
			}
			a.maintainPageRestores()
			if main.primaryJob.Busy || pageSnapshot(main).Commit != main.CommitID() {
				t.Fatal("replayed old selection")
			}
		})
	}
}

func TestCLIShowReusesExactReadingTarget(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	s := a.current()
	open := showFile(t, a, req, wait)
	head := p.repo.Head
	parent := p.ParentAt(0)
	file := automation.GitRequest{Version: "head", Path: "README.md"}
	source := open(file)
	count := s.pages.Len()
	file.Start, file.End = 3, 3
	if open(file) != source || s.pages.Len() != count {
		t.Fatal("line jump duplicated source")
	}
	pos := source.bodyViewport.Version()
	if pos == 0 || bodyReaderViewForTest(t, source, "source").Cursor.Line != 2 {
		t.Fatal("missing reveal")
	}
	file = automation.GitRequest{Old: head, New: head, Path: file.Path}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	if open(file) != source || source.bodyViewport.Version() != pos || s.pages.Len() != count {
		t.Fatal("reopen reset reading")
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("e")})
	readRun(t, a, wait, "search.select", searchExample{Path: "README.md", Line: "1"})
	readRun(t, a, wait, "search.open", cmdexec.Empty{})
	if s.current() != source || bodyReaderViewForTest(t, source, "source").Cursor.Line != 0 {
		t.Fatal("UI search did not reuse CLI source")
	}
	first := open(automation.GitRequest{Old: parent, New: parent, Path: file.Path})
	if first == source || open(file) != source {
		t.Fatal("different revisions were merged")
	}
	file.Path = "deep/nested/你好 file.go"
	other := open(file)
	if other == source || open(file) != other {
		t.Fatal("incorrect path reuse")
	}
	diff := automation.GitRequest{Old: parent, New: head, Path: "README.md"}
	d := open(diff)
	if d == source || open(diff) != d {
		t.Fatal("incorrect comparison reuse")
	}
	diff.Start, diff.End, diff.Side = 1, 1, "new"
	if open(diff) != d || d.bodyViewport.Version() == 0 {
		t.Fatal("diff line did not reuse page")
	}
	diff.Start, diff.End, diff.Side = 0, 0, "old"
	if old := open(diff); old == d || cliDisplayedTarget(old).Side != "old" || open(diff) != old || cliDisplayedTarget(old).Version != parent {
		t.Fatal("diff side ignored")
	}
	diff.Side = ""
	diff.Path = "other.txt"
	otherDiff := open(diff)
	if otherDiff == d || open(diff) != otherDiff {
		t.Fatal("comparison ignored file")
	}
	list := open(automation.GitRequest{Old: parent, New: head})
	if list.files.Len() != 2 || list == otherDiff || list == d {
		t.Fatal("comparison list reused a subset")
	}
	diff.Old, diff.New = diff.New, diff.Old
	if open(diff) == otherDiff {
		t.Fatal("comparison ignored direction")
	}
}

func TestRestoredBlameReportsReadyBeforeLocation(t *testing.T) {
	a, main, wait, req, _ := cliUIFixture(t)
	readRun(t, a, wait, "file.blame", tabExample{Path: "README.md"})
	s := a.current()
	saved := capturePage(s.current())
	saved.BlameLine = 3
	reader := newPage(s.repo, saved.Title, saved.Kind)
	applyPageInputs(reader, saved)
	reader.awaitRestore(&saved)
	s.installSourcePages([]*page{main, reader}, 1, map[string]*page{})
	queue := fileSelectionQueue(a)
	main = dormantMain(t, a, main)
	if v := cliUIViewFor(t, a, req); v.Readiness != "loading" {
		t.Fatal("early readiness", v.Readiness)
	}
	for reader.primaryJob.Busy {
		fileSelectionApply(t, queue)
	}
	v := cliUIViewFor(t, a, req)
	if v.Readiness != "ready" || reader.blame.SelectedLine() != 3 || main.parkedReading() == nil || reader.detail.Next().Reading != nil {
		t.Fatal(v.Readiness, v.Reason, reader.blame.SelectedLine(), reader.primaryJob.Err)
	}
	readRun(t, a, waitReadQueue(a, queue, t), "history.latest", cmdexec.Empty{})
	if s.current() != main || main.CommitSubject() != "Second" {
		t.Fatal("could not navigate from restored blame")
	}
}

func showFile(t *testing.T, a *App, req automation.Request, wait func(cmdexec.Result) cmdexec.Result) func(automation.GitRequest) *page {
	t.Helper()
	s := a.current()
	repo := a.collaborationSpace(s)
	b, err := a.cliSources().Default(repo)
	if err != nil {
		t.Fatal(err)
	}
	open := func(g automation.GitRequest) *page {
		t.Helper()
		ref := a.automation.references.Remember(req.Instance, repo, b, &sourceread.Reference{Target: sourceread.Target{GitRequest: g}})
		id := cli.OperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: ref, View: cliUIViewFor(t, a, req).View}, ""))
		result, ok := a.UICommandResult(id)
		if !ok {
			t.Fatal("missing operation")
		}
		if r := wait(result); r.Error != nil {
			t.Fatal(g, r.Error)
		}
		var out cli.ShowProjection
		if err := json.Unmarshal(cliUICall(t, a, req, "result", automation.UIRequest{Operation: id}, ""), &out); err != nil || out.Status != "arrived" || out.Page != s.current().ID() {
			t.Fatalf("wrong arrival: %+v, %v", out, err)
		}
		return s.current()
	}
	return open
}

// Cross the same persisted codec as a restart. The reader starts with only
// its saved identity, while the caller is an already installed foreground tab.
func dormantReader(t *testing.T, a *App, origin, reader *page) *page {
	t.Helper()
	s := a.current()
	saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(reader)))
	p := newPage(s.repo, saved.Title, saved.Kind)
	applyPageInputs(p, saved)
	p.awaitRestore(&saved)
	s.installSourcePages([]*page{origin, p}, 0, map[string]*page{})
	if p.fileBody.Model() != nil || p.ID() != reader.ID() {
		t.Fatal("invalid dormant fixture")
	}
	return p
}

func TestReadingTargetRestoresInPlace(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	s := a.current()
	open := showFile(t, a, req, wait)
	head, old := p.repo.Head, p.ParentAt(0)
	for _, g := range []automation.GitRequest{
		{Path: "README.md", New: head, Old: head, Start: 3, End: 3},
		{Path: "README.md", New: head, Old: old, Side: "old"},
		{Path: "README.md", New: head, Old: old, Side: "new"},
		{Old: old, New: head},
	} {
		readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
		source := open(g)
		n := source.files.Len()
		orig := dormantReader(t, a, p, source)
		g.Start, g.End = 0, 0
		if next := open(g); next != orig || s.pages.Len() != 2 || next.files.Len() != n || readingPending(next) {
			t.Fatalf("not ready in place: %+v id=%s original=%s pages=%d files=%d want=%d pending=%v", g, next.ID(), orig.ID(), s.pages.Len(), next.files.Len(), n, readingPending(next))
		}
		if g.Old == g.New && bodyReaderViewForTest(t, orig, "source").Cursor.Line != 2 {
			t.Fatal("saved position lost")
		}
		if g.Path != "" && (orig.CurrentPath() != g.Path || orig.files.Len() != 1 || orig.SinglePath() != g.Path) {
			t.Fatal("single-file scope lost")
		}
		if g.Side != "" && cliDisplayedTarget(orig).Side != g.Side {
			t.Fatal("diff side lost")
		}
		if g.Path != "" {
			readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
			if g.Side != "" && cliDisplayedTarget(orig).Side != g.Side {
				t.Fatal("refresh side", cliDisplayedTarget(orig).Side, g.Side)
			}
			if orig.files.Len() != 1 || orig.CurrentPath() != g.Path {
				t.Fatal("refresh widened scope")
			}
		}
	}
}

func TestReadingTargetWaitsWithoutStealingFocus(t *testing.T) {
	for _, action := range []string{"join", "switch", "cancel"} {
		t.Run(action, func(t *testing.T) {
			a, p, wait, req, _ := cliUIFixture(t)
			s := a.current()
			g := automation.GitRequest{Path: "README.md", Old: p.repo.Head, New: p.repo.Head}
			reader := dormantReader(t, a, p, showFile(t, a, req, wait)(g))
			q := fileSelectionQueue(a)
			wait = waitReadQueue(a, q, t)
			a.readRestoredPage(s, reader)
			generation := reader.primaryJob.Seq
			var restore func()
			select {
			case restore = <-q:
			case <-time.After(10 * time.Second):
				t.Fatal("missing restore completion")
			}
			repo := a.collaborationSpace(s)
			b, err := a.cliSources().Default(repo)
			if err != nil {
				t.Fatal(err)
			}
			g.Start, g.End = 3, 3
			ref := a.automation.references.Remember(req.Instance, repo, b, &sourceread.Reference{Target: sourceread.Target{GitRequest: g}})
			id := cli.OperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: ref, View: cliUIViewFor(t, a, req).View}, ""))
			fileSelectionApply(t, q)
			if s.current() != p || s.pages.Len() != 2 || !p.sourceJob.Busy || reader.primaryJob.Seq != generation {
				t.Fatal("premature activation or restarted read")
			}
			if action == "switch" {
				readRun(t, a, wait, "todo.open", cmdexec.Empty{})
			}
			if action == "cancel" {
				a.cancelTaskFromUI(a.jobCancelRequest(&p.sourceJob))
			}
			foreground := s.current()
			restore()
			r, _ := a.UICommandResult(id)
			got := wait(r)
			for readingJob(reader) != nil {
				fileSelectionApply(t, q)
			}
			if action == "join" {
				if got.Status != "completed" || s.current() != reader || bodyReaderViewForTest(t, reader, "source").Cursor.Line != 2 {
					t.Fatal("failed to join", got.Error, got.Status)
				}
			} else if s.current() != foreground || got.Status == "completed" || reader.fileBody.Model() == nil {
				t.Fatal("late takeover or canceled shared read", got.Status)
			}
		})
	}
}

func TestCLIShowPureRename(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	creationGit(t, p.repo.Path, "mv", "other.txt", "改名 other.txt")
	creationGit(t, p.repo.Path, "commit", "-m", "Rename")
	newID, err := p.repo.Resolve(t.Context(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	open := showFile(t, a, req, wait)
	for _, side := range []string{"old", "new"} {
		g := automation.GitRequest{Old: p.repo.Head, New: newID, Path: "改名 other.txt", Side: side}
		reader := open(g)
		want := g.Path
		if side == "old" {
			want = "other.txt"
		}
		if reader.SourcePath() != want || reader.hasDiff() || !reader.hasSource() || reader.File().OldPath != "other.txt" || reader.Preview() != 1 || open(g) != reader {
			t.Fatal("wrong rename preview", reader.File(), reader.SourcePath())
		}
		cold := dormantReader(t, a, p, reader)
		if open(g) != cold || cold.SourcePath() != want || cold.files.Len() != 1 {
			t.Fatal("rename target lost")
		}
	}
}

func TestReadingTargetSeparateScopes(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	open := showFile(t, a, req, wait)
	full := automation.GitRequest{Old: p.ParentAt(0), New: p.repo.Head}
	list := open(full)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	single := full
	single.Path = "README.md"
	reader := open(single)
	if reader == list || reader.files.Len() != 1 || open(full) != list || list.files.Len() != 2 || open(single) != reader {
		t.Fatal("full and single-file comparisons merged")
	}
}

func TestReadingTargetRestoresComment(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	g := automation.GitRequest{Old: p.repo.Head, New: p.repo.Head, Path: "README.md"}
	source := showFile(t, a, req, wait)(g)
	anchor := collaboration.Anchor{Kind: "line", Old: g.Old, New: g.New, OID: g.New, Path: g.Path, Side: "new", Line: 3, EndLine: 3, Context: cli.LineHash(string(source.fileBody.Raw()), 3, 3)}
	store := a.collaboration.store
	before := store.Snapshot().Revision
	next, result, _, err := store.Prepare(before, "thread.create", collaboration.Request{Repository: a.collaborationSpace(a.current()), Kind: "line", Anchor: anchor, Body: "line in source", RequestID: "fixed-source-reuse"}, collaboration.Actor{ID: "local", Kind: "user"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Commit(before, next); err != nil {
		t.Fatal(err)
	}
	reader := dormantReader(t, a, p, source)
	readRun(t, a, wait, "comment.locate", actionExample{Target: "thread:" + result.ID})
	if a.current().current() != reader || reader.notes.Thread() != result.ID || bodyReaderViewForTest(t, reader, "source").Cursor.Line != 2 {
		t.Fatal("comment did not reuse and reveal saved source")
	}
}

func TestReadingTargetRecentRebuild(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	s := a.current()
	g := automation.GitRequest{Old: p.ParentAt(0), New: p.repo.Head, Path: "other.txt", Side: "old"}
	reader := showFile(t, a, req, wait)(g)
	visit := rememberRecentPage(t, a, reader)
	cold := dormantReader(t, a, p, reader)
	args := navigatorInput{Target: navigator.RecordID(visit)}
	readRun(t, a, wait, "navigation.recent.open", args)
	if s.current() != cold || cold.files.Len() != 1 || cold.SourceRevision() != g.Old {
		t.Fatal("lost saved recent target")
	}
	closePageForTest(t, a, s)
	readRun(t, a, wait, "navigation.recent.open", args)
	if q := s.current(); q == cold || q.SinglePath() != g.Path || q.CurrentPath() != g.Path || q.Side() != 1 || cliDisplayedTarget(q).Side != "old" || q.SourceRevision() != g.Old || q.files.Len() != 1 {
		t.Fatal("lost side/path when rebuilding recent target", q.SinglePath(), q.SourceRevision(), cliDisplayedTarget(q).Side)
	}
}

func TestReadingTargetFixedPageJoinsRestore(t *testing.T) {
	for _, cmd := range []string{"file.blame", "file.history", "navigation.recent.open"} {
		t.Run(cmd, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			first := cmd
			if first == "navigation.recent.open" {
				first = "file.blame"
			}
			args := tabExample{Path: "README.md", Revision: p.repo.Head}
			readRun(t, a, wait, first, args)
			reader := s.current()
			if cmd == "navigation.recent.open" {
				args = tabExample{Target: navigator.RecordID(rememberRecentPage(t, a, reader))}
			}
			cold := dormantReader(t, a, p, reader)
			queue := fileSelectionQueue(a)
			a.readRestoredPage(s, cold)
			generation := cold.primaryJob.Seq
			readRun(t, a, waitReadQueue(a, queue, t), cmd, args)
			if s.current() != cold || !primaryPageReady(cold) || s.pages.Len() != 2 || first == "file.blame" && cold.primaryJob.Seq != generation {
				t.Fatal("existing load replaced or duplicated", cold.primaryJob.Seq, generation, s.pages.Len())
			}
		})
	}
}
