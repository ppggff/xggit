package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xggit/internal/automation"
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
			r := automation.GitRequest{Old: origin.commit.Parents[0], New: origin.repo.Head, Path: "other.txt", Side: "new"}
			p := showFile(t, a, req, wait)(r)
			before, count := s.navigation.index, len(s.navigation.visits)
			// Back leaves a forward entry. An in-place change must keep it.
			readRun(t, a, wait, "page.activate", uiCommandArgs{Page: origin.id})
			readRun(t, a, wait, "navigation.back", uiCommandArgs{})
			readRun(t, a, wait, "file.side", uiCommandArgs{Side: "old"})
			if s.navigation.index != before || len(s.navigation.visits) != count+1 {
				t.Fatal("side change moved or truncated the trail")
			}
			readRun(t, a, wait, "navigation.forward", uiCommandArgs{})
			if cold {
				trail := captureTrail(s)
				for i, v := range trail.Visits {
					trail.Visits[i] = decodeAppSavedPage(encodeAppSavedPage(v))
				}
				restoreTrail(s, trail)
			}
			readRun(t, a, wait, "navigation.back", uiCommandArgs{})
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
	r := automation.GitRequest{Old: origin.commit.Parents[0], New: origin.repo.Head, Path: "other.txt", Side: "new"}
	p := showFile(t, a, req, wait)(r)
	i := s.navigation.index
	q := fileSelectionQueue(a)
	wait = waitReadQueue(a, q, t)
	change := a.ExecuteUICommand(a.pageCommandRequest("file.side", `{"side":"old"}`))
	readRun(t, a, wait, "page.activate", uiCommandArgs{Page: origin.id})
	latest := s.navigation.visits[s.navigation.index].saved
	if result := wait(change); result.Status != "completed" {
		t.Fatal(result)
	}
	if s.current() != origin || s.navigation.visits[s.navigation.index].saved != latest || s.navigation.visits[i].side != 1 {
		t.Fatal("completion replaced the active visit or lost the originating side")
	}
	readRun(t, a, wait, "navigation.back", uiCommandArgs{})
	if s.current() != p || p.displayedReading().side != "old" {
		t.Fatal("Back did not restore the successful background transition")
	}
}

func TestComparisonModePreservedAcrossVisitsInSameTab(t *testing.T) {
	a, origin, wait, req, _ := cliUIFixture(t)
	r := automation.GitRequest{Old: origin.commit.Parents[0], New: origin.repo.Head, Path: "other.txt", Side: "new"}
	p := showFile(t, a, req, wait)(r)
	readRun(t, a, wait, "detail.mode", uiCommandArgs{Mode: "tree"})
	readRun(t, a, wait, "comparison.swap", uiCommandArgs{})
	readRun(t, a, wait, "detail.mode", uiCommandArgs{Mode: "changes"})
	readRun(t, a, wait, "navigation.back", uiCommandArgs{})
	if a.current().current() != p || p.mode != 1 || p.sourceRev != r.New || !p.hasSource() || p.currentPath != r.Path {
		t.Fatalf("Back lost comparison tree reading: %+v mode=%d", p.displayedReading(), p.mode)
	}
	readRun(t, a, wait, "navigation.forward", uiCommandArgs{})
	if a.current().current() != p || p.mode != 0 || p.sourceRev != r.Old || !p.hasDiff() {
		t.Fatalf("Forward lost change reading: %+v mode=%d", p.displayedReading(), p.mode)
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
			open := func() UICommandResult {
				t.Helper()
				id := cliUIOperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: src.Ref, View: cliUIViewFor(t, a, req).View}, ""))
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
			if d == nil || d.Kind != "source" || d.Version != src.Version || d.Path != name || string(p.raw) != body || len(p.files) != 1 || bodyReaderViewForTest(t, p, "source").Cursor.Line != 1 {
				t.Fatalf("wrong source view: %+v %q", d, p.raw)
			}
			if err := os.WriteFile(path, []byte("changed\nsecond\nthird\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if got := open(); got.Error == nil || got.Error.Code != "source_changed" {
				t.Fatalf("accepted a changed address: %+v", got)
			}
			if a.current().current() != p || string(p.raw) != body {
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
			id := cliUIOperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: src.Ref, View: cliUIViewFor(t, a, req).View}, ""))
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
	g.Repository = a.collaborationSpace(a.current())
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

func showGitSourceForEntryPoint(t *testing.T, a *App, wait func(UICommandResult) UICommandResult, req automation.Request, ref string) UICommandResult {
	t.Helper()
	id := cliUIOperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: ref, View: cliUIViewFor(t, a, req).View}, ""))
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
					view.Old != old || view.New != newRev || p.singlePath != listPath || string(p.raw) != body ||
					bodyReaderViewForTest(t, p, "source").Cursor.Line != 1 || a.current().pages.Len() != 2 {
					t.Fatalf("wrong source view (open %d): %+v path=%s text=%q", i, view, p.singlePath, p.raw)
				}
			}
			// An anchor requiring a Diff coordinate cannot fall back to source.
			ref, err := a.cliGitReference(source.SourceRef)
			if err != nil {
				t.Fatal(err)
			}
			diffRef := a.rememberCLISource(req.Instance, cliSourcePlan{repository: ref.repository, binding: ref.binding},
				&sourceread.Reference{Anchor: ref.reference.Anchor})
			p := a.current().current()
			if got := showGitSourceForEntryPoint(t, a, wait, req, diffRef); got.Error == nil || got.Error.Code != "target_changed" || a.current().current() != p {
				t.Fatalf("unmapped Diff anchor did not fail on the source preview: %s, %+v", got.Status, got.Error)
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
			wantPath, side, wantKind, wantVersion := before, "old", "diff", "HEAD"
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
					p.singlePath != after || len(p.files) != 1 || string(p.raw) != body ||
					!standalone && (view.Side != "old" || view.Old != src.Old || view.New != src.New || p.file.OldPath != before) {
					t.Fatalf("wrong reader: %+v path=%s file=%+v text=%q", view, p.singlePath, p.file, p.raw)
				}
			}
			open := a.current().current()
			check(open)
			restored := dormantReader(t, a, origin, open)
			queue := fileSelectionQueue(a)
			wait = waitReadQueue(a, queue, t)
			readRun(t, a, wait, "page.activate", uiCommandArgs{Page: restored.id})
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
			readRun(t, a, wait, "page.refresh", uiCommandArgs{})
			check(restored)
		})
	}
}
