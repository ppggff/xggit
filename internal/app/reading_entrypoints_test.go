package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/cli"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/sourceread"
)

func TestFileSidePreservedByNavigation(t *testing.T) {
	for _, cold := range []bool{false, true} {
		stage := "loaded"
		if cold {
			stage = "restored"
		}
		t.Run(stage, func(t *testing.T) {
			a, origin, wait, req, _ := cliUIFixture(t)
			s := a.current()
			r := automation.GitRequest{Old: origin.Commit().Parents[0], New: origin.repo.Head, Path: "other.txt", Side: "new"}
			p := showFile(t, a, req, wait)(r)
			before, count := s.navigation.Index(), s.navigation.Len()
			// Back leaves a forward entry. An in-place change must keep it.
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
			readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
			readRun(t, a, wait, "file.side", displayExample{Side: "old"})
			if s.navigation.Index() != before || s.navigation.Len() != count+1 {
				t.Fatal("side change moved or truncated the trail")
			}
			readRun(t, a, wait, "navigation.forward", cmdexec.Empty{})
			if cold {
				trail := captureTrail(s)
				for i, v := range trail.Visits {
					trail.Visits[i] = checkpoints.page.Decoded(checkpoints.page.Encoded(v))
				}
				restoreTrail(s, trail)
			}
			readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
			displayed := cliUIViewFor(t, a, req).Displayed
			if s.current() != p || displayed == nil || displayed.Side != "old" || displayed.Version != r.Old || displayed.Path != r.Path {
				t.Fatalf("Back restored the wrong reader: %+v", displayed)
			}
		})
	}
}

func TestBackgroundFileSideUpdatesOnlyOriginalVisit(t *testing.T) {
	a, origin, wait, req, _ := cliUIFixture(t)
	s := a.current()
	r := automation.GitRequest{Old: origin.Commit().Parents[0], New: origin.repo.Head, Path: "other.txt", Side: "new"}
	p := showFile(t, a, req, wait)(r)
	i := s.navigation.Index()
	q := fileSelectionQueue(a)
	wait = waitReadQueue(a, q, t)
	change := a.ExecuteUICommand(a.pageCommandRequest("file.side", `{"side":"old"}`))
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
	latest := s.navigation.At(s.navigation.Index()).saved
	if result := wait(change); result.Status != "completed" {
		t.Fatal(result)
	}
	if s.current() != origin || s.navigation.At(s.navigation.Index()).saved != latest || s.navigation.At(i).Side != 1 {
		t.Fatal("completion replaced the active visit or lost the originating side")
	}
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if s.current() != p || p.displayedReading().Side != "old" {
		t.Fatal("Back did not restore the successful background transition")
	}
}

func TestComparisonModePreservedAcrossVisitsInSameTab(t *testing.T) {
	a, origin, wait, req, _ := cliUIFixture(t)
	r := automation.GitRequest{Old: origin.Commit().Parents[0], New: origin.repo.Head, Path: "other.txt", Side: "new"}
	p := showFile(t, a, req, wait)(r)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "comparison.swap", cmdexec.Empty{})
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "changes"})
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if a.current().current() != p || p.Mode() != 1 || p.SourceRevision() != r.New || !p.hasSource() || p.CurrentPath() != r.Path {
		t.Fatalf("Back lost comparison tree reading: %+v mode=%d", p.displayedReading(), p.Mode())
	}
	readRun(t, a, wait, "navigation.forward", cmdexec.Empty{})
	if a.current().current() != p || p.Mode() != 0 || p.SourceRevision() != r.Old || !p.hasDiff() {
		t.Fatalf("Forward lost change reading: %+v mode=%d", p.displayedReading(), p.Mode())
	}
}

func TestOpenCLIAddressForWorkingSourceLine(t *testing.T) {
	for _, scope := range []string{"all", "untracked"} {
		t.Run(scope, func(t *testing.T) {
			a, origin, wait, req, _ := cliUIFixture(t)
			const name, body = "new-untracked.txt", "first\nsecond\nthird\n"
			path := filepath.Join(origin.repo.Path, name)
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			gitReq := req
			gitReq.Method = "cli.git.read"
			gitReq.Arguments, _ = json.Marshal(automation.GitRequest{
				Repository: a.collaborationSpace(a.current()), Worktree: origin.repo.Path, Scope: scope,
				Path: name, Side: "new", Start: 2, End: 2,
			})
			post := a.uiPost
			a.uiPost = func(f func()) { f() }
			read := a.queryAutomation(t.Context(), gitReq)
			a.uiPost = post
			if read.Error != nil {
				t.Fatal(read.Error)
			}
			var response struct{ Source sourceread.Result }
			if err := json.Unmarshal(read.Data, &response); err != nil {
				t.Fatal(err)
			}
			src := response.Source
			if src.Ref == "" || src.Version != "WORKTREE" || len(src.Lines) != 1 || src.Lines[0].Text != "second" || src.Lines[0].Number != 2 {
				t.Fatalf("missing verified source address: %+v", src)
			}
			open := func() cmdexec.Result {
				t.Helper()
				id := cli.OperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: src.Ref, View: cliUIViewFor(t, a, req).View}, ""))
				r, ok := a.UICommandResult(id)
				if !ok {
					t.Fatal("missing show operation")
				}
				return wait(r)
			}
			if got := open(); got.Status != "completed" {
				t.Fatalf("verified source failed to open: %+v", got.Error)
			}
			p := a.current().current()
			d := cliUIViewFor(t, a, req).Displayed
			if d == nil || d.Kind != "source" || d.Version != src.Version || d.Path != name || p.fileBody.Text() != body || p.files.Len() != 1 || bodyReaderViewForTest(t, p, "source").Cursor.Line != 1 {
				t.Fatalf("wrong source view: %+v %q", d, p.fileBody.Raw())
			}
			if err := os.WriteFile(path, []byte("changed\nsecond\nthird\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if got := open(); got.Error == nil || got.Error.Code != "source_changed" {
				t.Fatalf("accepted a changed address: %+v", got)
			}
			if a.current().current() != p || p.fileBody.Text() != body {
				t.Fatal("refused open displaced the displayed reader")
			}
		})
	}
}

func TestOpenCLITrackedDiffInWorkingScopes(t *testing.T) {
	for _, scope := range []string{"all", "staged", "unstaged"} {
		t.Run(scope, func(t *testing.T) {
			a, origin, wait, req, _ := cliUIFixture(t)
			const name = "other.txt"
			path := filepath.Join(origin.repo.Path, name)
			if err := os.WriteFile(path, []byte("staged text\n"), 0600); err != nil {
				t.Fatal(err)
			}
			creationGit(t, origin.repo.Path, "add", name)
			if err := os.WriteFile(path, []byte("unstaged text\n"), 0600); err != nil {
				t.Fatal(err)
			}
			g := automation.GitRequest{Repository: a.collaborationSpace(a.current()), Worktree: origin.repo.Path, Scope: scope,
				Path: name, Side: "new", Start: 1, End: 1}
			post := a.uiPost
			a.uiPost = func(f func()) { f() }
			req.Method = "cli.git.read"
			req.Arguments, _ = json.Marshal(g)
			read := a.queryAutomation(t.Context(), req)
			a.uiPost = post
			if read.Error != nil {
				t.Fatal(read.Error)
			}
			var response struct{ Source sourceread.Result }
			if err := json.Unmarshal(read.Data, &response); err != nil {
				t.Fatal(err)
			}
			src := response.Source
			id := cli.OperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: src.Ref, View: cliUIViewFor(t, a, req).View}, ""))
			result, ok := a.UICommandResult(id)
			if !ok {
				t.Fatal("missing show operation")
			}
			if done := wait(result); done.Status != "completed" {
				t.Fatalf("verified comparison failed to open: %+v", done.Error)
			}
			view := cliUIViewFor(t, a, req).Displayed
			if view == nil || view.Kind != "diff" || view.Path != src.Path || view.Version != src.Version || view.Old != src.Old || view.New != src.New {
				t.Fatalf("did not preserve actual comparison: %+v", view)
			}
		})
	}
}

func readGitSourceForEntryPoint(t *testing.T, a *App, req automation.Request, g automation.GitRequest) sourceread.Result {
	t.Helper()
	post := a.uiPost
	a.uiPost = func(f func()) { f() }
	defer func() { a.uiPost = post }()
	if g.AtRef == "" {
		g.Repository = a.collaborationSpace(a.current())
	}
	req.Method = "cli.git.read"
	req.Arguments, _ = json.Marshal(g)
	read := a.queryAutomation(t.Context(), req)
	if read.Error != nil {
		t.Fatal(read.Error)
	}
	var response struct{ Source sourceread.Result }
	if err := json.Unmarshal(read.Data, &response); err != nil {
		t.Fatal(err)
	}
	return response.Source
}

func showGitSourceForEntryPoint(t *testing.T, a *App, wait func(cmdexec.Result) cmdexec.Result, req automation.Request, ref string) cmdexec.Result {
	t.Helper()
	id := cli.OperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: ref, View: cliUIViewFor(t, a, req).View}, ""))
	got, ok := a.UICommandResult(id)
	if !ok {
		t.Fatal("missing show operation")
	}
	return wait(got)
}

func TestOpenCLISourceLineWithoutDiffRow(t *testing.T) {
	for _, tc := range []struct{ name, side, change string }{
		{"rename-old", "old", "rename"},
		{"rename-new", "new", "rename"},
		{"mode-new", "new", "mode"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, origin, wait, req, _ := cliUIFixture(t)
			dir := origin.repo.Path
			const oldPath, renamed = "other.txt", "moved.txt"
			body := "first\nsecond\n" + strings.Repeat("common line\n", 60)
			path := filepath.Join(dir, oldPath)
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			creationGit(t, dir, "commit", "-am", "Long text")
			old := recentTagGit(t, a, "rev-parse", "HEAD")
			listPath := oldPath
			switch tc.change {
			case "rename":
				creationGit(t, dir, "mv", oldPath, renamed)
				listPath = renamed
			case "mode":
				creationGit(t, dir, "update-index", "--chmod=+x", oldPath)
			}
			creationGit(t, dir, "commit", "-m", tc.change)
			newRev := recentTagGit(t, a, "rev-parse", "HEAD")
			source := readGitSourceForEntryPoint(t, a, req, automation.GitRequest{
				Old: old, New: newRev, Path: listPath, Side: tc.side, Start: 2, End: 2,
			})
			wantPath, wantRev := listPath, newRev
			if tc.side == "old" {
				wantPath, wantRev = oldPath, old
			}
			if source.SourceRef == "" || source.Path != wantPath || len(source.Lines) != 1 || source.Lines[0].Text != "second" {
				t.Fatalf("missing verified line: %+v", source)
			}
			for i := 0; i < 2; i++ {
				if got := showGitSourceForEntryPoint(t, a, wait, req, source.SourceRef); got.Status != "completed" {
					t.Fatalf("verified line failed to open: %+v", got.Error)
				}
				p := a.current().current()
				view := cliUIViewFor(t, a, req).Displayed
				if view == nil || view.Kind != "source" || view.Version != wantRev || view.Path != wantPath ||
					view.Old != old || view.New != newRev || p.SinglePath() != listPath || p.fileBody.Text() != body ||
					bodyReaderViewForTest(t, p, "source").Cursor.Line != 1 || a.current().pages.Len() != 2 {
					t.Fatalf("wrong source view (open %d): %+v path=%s text=%q", i, view, p.SinglePath(), p.fileBody.Raw())
				}
			}
			// An anchor requiring a Diff coordinate cannot fall back to source.
			ref, err := a.automation.references.Reference(source.SourceRef)
			if err != nil {
				t.Fatal(err)
			}
			diffRef := a.automation.references.Remember(req.Instance, ref.Repository, ref.Binding,
				&sourceread.Reference{Anchor: ref.Reference.Anchor})
			p := a.current().current()
			reissued := readGitSourceForEntryPoint(t, a, req, automation.GitRequest{AtRef: diffRef})
			if reissued.SourceRef == "" {
				t.Fatal("reading the strict Diff line lost its reference")
			}
			for _, ref := range []string{diffRef, reissued.SourceRef} {
				if got := showGitSourceForEntryPoint(t, a, wait, req, ref); got.Error == nil || got.Error.Code != "target_changed" || a.current().current() != p {
					t.Fatalf("unmapped Diff anchor did not fail on the source preview: %s, %+v", got.Status, got.Error)
				}
			}
		})
	}
}

func TestRestoreCLIWorktreeRenameAndStandaloneFile(t *testing.T) {
	for _, standalone := range []bool{false, true} {
		name := "tracked-rename"
		if standalone {
			name = "untracked-source"
		}
		t.Run(name, func(t *testing.T) {
			a, origin, wait, req, _ := cliUIFixture(t)
			dir := origin.repo.Path
			const before, after = "before.txt", "after.txt"
			body := "first\nsecond\n" + strings.Repeat("same\n", 60)
			if err := os.WriteFile(filepath.Join(dir, before), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			creationGit(t, dir, "add", before)
			creationGit(t, dir, "commit", "-m", "Add rename source")
			wantPath, side, wantKind, wantVersion := before, "old", "diff", recentTagGit(t, a, "rev-parse", "HEAD")
			if standalone {
				wantPath, side, wantKind, wantVersion = after, "new", "source", "WORKTREE"
			} else {
				creationGit(t, dir, "mv", before, after)
			}
			if err := os.WriteFile(filepath.Join(dir, after), []byte("edited first\n"+body[len("first\n"):]), 0600); err != nil {
				t.Fatal(err)
			}
			src := readGitSourceForEntryPoint(t, a, req, automation.GitRequest{
				Worktree: dir, Scope: "all", Path: after, Side: side, Start: 2, End: 2,
			})
			if got := showGitSourceForEntryPoint(t, a, wait, req, src.Ref); got.Status != "completed" {
				t.Fatalf("verified file failed to open: %+v", got.Error)
			}
			if standalone {
				body = "edited first\n" + body[len("first\n"):]
			}
			check := func(p *page) {
				t.Helper()
				view := cliUIViewFor(t, a, req).Displayed
				if view == nil || view.Kind != wantKind || view.Path != wantPath || view.Version != wantVersion ||
					p.SinglePath() != after || p.files.Len() != 1 || p.fileBody.Text() != body ||
					!standalone && (view.Side != "old" || view.Old != src.Old || view.New != src.New || p.File().OldPath != before) {
					t.Fatalf("wrong reader: %+v path=%s file=%+v text=%q", view, p.SinglePath(), p.File(), p.fileBody.Raw())
				}
			}
			open := a.current().current()
			check(open)
			restored := dormantReader(t, a, origin, open)
			queue := fileSelectionQueue(a)
			wait = waitReadQueue(a, queue, t)
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: restored.ID()})
			deadline := time.After(10 * time.Second)
			for readingPending(restored) {
				select {
				case f := <-queue:
					f()
				case <-deadline:
					t.Fatal("restored reader did not settle", a.error)
				}
			}
			check(restored)
			readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
			check(restored)
		})
	}
}

func TestWorkingComparisonRebuildsAgainstChangedHEAD(t *testing.T) {
	for _, entry := range []string{"refresh", "observer", "restore", "head-moves-during-read"} {
		t.Run(entry, func(t *testing.T) {
			a, origin, wait, req, _ := cliUIFixture(t)
			dir := origin.repo.Path
			const firstPath, nextPath, selected = "base-a.txt", "base-b.txt", "working.txt"
			common := strings.Repeat("shared line\n", 60)
			write := func(path, body string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(firstPath, "old HEAD A\n"+common)
			creationGit(t, dir, "add", firstPath)
			creationGit(t, dir, "commit", "-m", "Baseline A")
			headA := recentTagGit(t, a, "rev-parse", "HEAD")
			creationGit(t, dir, "mv", firstPath, selected)
			write(selected, "working edit\n"+common)
			source := readGitSourceForEntryPoint(t, a, req, automation.GitRequest{
				Worktree: dir, Scope: "all", Path: selected, Side: "old", Start: 1, End: 1,
			})
			if got := showGitSourceForEntryPoint(t, a, wait, req, source.Ref); got.Status != "completed" {
				t.Fatalf("initial comparison did not open: %+v", got.Error)
			}
			reader := a.current().current()
			readRun(t, a, wait, "file.view", displayExample{Mode: "source"})
			check := func(head, path, text string) {
				t.Helper()
				view := cliUIViewFor(t, a, req).Displayed
				anchor := collaborationAnchor(reader)
				if reader != a.current().current() || view == nil || view.Kind != "source" ||
					view.Old != head || view.Commit != head || view.Version != head || view.New != "WORKTREE" ||
					view.Path != path || reader.File().OldPath != path || reader.SinglePath() != selected ||
					reader.CurrentPath() != selected || reader.files.Len() != 1 || reader.Side() != 1 ||
					string(reader.fileBody.Raw()) != text+common || anchor.OID != head || anchor.Old != head {
					t.Fatalf("inconsistent worktree reading: %+v anchor=%+v file=%+v", view, anchor, reader.File())
				}
			}
			check(headA, firstPath, "old HEAD A\n")
			id := reader.ID()
			if entry == "restore" {
				reader = dormantReader(t, a, origin, reader)
			}
			creationGit(t, dir, "reset", "--hard", "HEAD")
			creationGit(t, dir, "mv", firstPath, nextPath)
			write(nextPath, "old HEAD B\n"+common)
			creationGit(t, dir, "add", nextPath)
			creationGit(t, dir, "commit", "-m", "Baseline B")
			headB := recentTagGit(t, a, "rev-parse", "HEAD")
			creationGit(t, dir, "mv", nextPath, selected)
			write(selected, "working edit\n"+common)

			queue := fileSelectionQueue(a)
			wait = waitReadQueue(a, queue, t)
			switch entry {
			case "refresh":
				readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
			case "observer":
				a.maintainExternalReads()
				externalDrain(t, a, reader, queue)
				a.maintainExternalReads()
				externalDrain(t, a, reader, queue)
			case "restore":
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: id})
				deadline := time.After(10 * time.Second)
				for readingPending(reader) {
					select {
					case apply := <-queue:
						apply()
					case <-deadline:
						t.Fatal("reopened worktree comparison did not settle", a.error)
					}
				}
			case "head-moves-during-read":
				readGate := t.TempDir()
				git := appGitWrapper(t)
				real, err := os.ReadFile(git)
				if err != nil {
					t.Fatal(err)
				}
				gate := `for arg; do
    if [ "$arg" = "--name-status" ] && mkdir "$XGGIT_TEST_HEAD_GATE/in-read" 2>/dev/null; then
        until [ -f "$XGGIT_TEST_HEAD_GATE/resume" ]; do sleep .05; done
    fi
done
`
				shim := strings.Replace(string(real), "#!/bin/sh\n", "#!/bin/sh\n"+gate, 1)
				if err := os.WriteFile(git, []byte(shim), 0700); err != nil {
					t.Fatal(err)
				}
				t.Setenv("XGGIT_TEST_HEAD_GATE", readGate)
				t.Cleanup(func() { _ = os.WriteFile(filepath.Join(readGate, "resume"), nil, 0600) })
				a.prefs.GitExecutable = git
				refresh := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
				fileSelectionApply(t, queue) // Publish discovered HEAD B and start the detail read.
				deadline := time.Now().Add(8 * time.Second)
				for {
					if _, err := os.Stat(filepath.Join(readGate, "in-read")); err == nil {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("detail read did not reach the Git gate")
					}
					time.Sleep(10 * time.Millisecond)
				}
				creationGit(t, dir, "commit", "-m", "Baseline C during detail read")
				if err := os.WriteFile(filepath.Join(readGate, "resume"), nil, 0600); err != nil {
					t.Fatal(err)
				}
				if got := wait(refresh); got.Status != "failed" || got.Error == nil || !strings.Contains(reader.detailJob.Err, "HEAD") {
					t.Fatalf("stale detail read was accepted: %s, %+v", got.Status, got.Error)
				}
				check(headA, firstPath, "old HEAD A\n")
				return
			}
			check(headB, nextPath, "old HEAD B\n")
			if reader.ID() != id {
				t.Fatal("comparison was reopened in a different tab")
			}
		})
	}
}
