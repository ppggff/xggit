package app

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/history"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

// A replacement can change parents, or just the body, without changing the
// selected OID. Exercise the normal refresh/selection path and the clipboard.
func TestRemoteSummaryRefreshAfterReplacement(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	run := func(id string, args cmdexec.Payload) {
		t.Helper()
		result := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
		if result.Status == "accepted" {
			result = wait(result.RequestID)
		}
		if result.Status != "completed" {
			t.Fatalf("%s: %s %+v", id, result.Status, result.Error)
		}
	}
	git("commit", "--allow-empty", "-m", "Original middle")
	id, parent := git("rev-parse", "HEAD"), git("rev-parse", "HEAD~1")
	git("commit", "--allow-empty", "-m", "Tip\ncontinued\n\nbody")
	tip := git("rev-parse", "HEAD")
	run("repo.ssh.open", sourceExample{Host: "history.test", Path: repo})
	p := a.current().current()
	if p.CommitSubject() != git("show", "-s", "--format=%s", tip) || p.timeline.Commits()[0].Subject() != p.CommitSubject() {
		t.Fatal("inconsistent multi-line subject", p.Commit(), p.timeline.Commits()[0])
	}
	tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c) }, 300, 100)
	tt.Frame()
	check := func(selected bool) {
		t.Helper()
		run("page.refresh", cmdexec.Empty{})
		title := git("show", "-s", "--format=%s", id)
		message := git("show", "-s", "--format=%B", id)
		parents := strings.Fields(git("show", "-s", "--format=%P", id))
		if p.timeline.Len() < 2 || p.timeline.ID(1) != id || p.timeline.Commits()[1].Subject() != title || !slices.Equal(p.timeline.Commits()[1].Parents, parents) {
			t.Fatalf("refresh retained old summary, want %q %v, got %+v", title, parents, p.timeline.Commits())
		}
		if !selected && p.CommitID() != tip {
			t.Fatal("unexpected selection change")
		}
		run("clipboard.copy", copyExample{Kind: "message", Target: id})
		if strings.TrimSpace(tt.Clipboard()) != message {
			t.Fatal("stale clipboard", tt.Clipboard(), message)
		}
		if !selected {
			run("history.select", historyChoiceInput{Mode: "replace", Commits: []string{id}})
		}
		if p.CommitID() != id || p.SummaryOnly() || strings.TrimSpace(p.Commit().Message) != message || !slices.Equal(p.Commit().Parents, parents) {
			t.Fatal("stale selection", p.Commit())
		}
		if len(parents) == 0 {
			if p.Comparison().Old != p.repo.EmptyTree || p.files.Len() != 1 || p.files.Files()[0].Path != "notes.txt" || p.files.Files()[0].Status != "A" {
				t.Fatalf("expected a root diff, got %+v %+v", p.Comparison(), p.files)
			}
		} else if p.Comparison().Old != parent || p.files.Len() != 0 {
			t.Fatal("expected original empty diff", p.Comparison(), p.files)
		}
	}
	run("clipboard.copy", copyExample{Kind: "message", Target: id})
	for i, body := range []string{"first body", "second body"} {
		replacement := git("commit-tree", id+"^{tree}", "-m", "Replacement", "-m", body)
		git("replace", "-f", id, replacement)
		check(i != 0)
	}
	git("replace", "-d", id)
	check(true)

	// A user comparison remains pinned to its explicit endpoints even if
	// the selected commit is replaced by a root with a different parent list.
	run("history.select", historyChoiceInput{Mode: "replace", Commits: []string{tip, id}})
	before := p.Comparison()
	if !p.comparison().Explicit() {
		t.Fatal("missing two-commit comparison")
	}
	git("branch", "keep-middle", id)
	git("replace", tip, git("commit-tree", tip+"^{tree}", "-m", "New tip"))
	run("page.refresh", cmdexec.Empty{})
	if p.Comparison() != before || p.timeline.Selected().Len() != 2 || p.CommitSubject() != "New tip" {
		t.Fatal("refresh replaced comparison endpoints", before, p.Comparison(), p.Commit())
	}
}

func TestRemoteSummaryMetadataProgressCancelsOnlyOriginalRead(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	if out, err := exec.Command("git", "-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "Tip").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	request := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(sourceExample{Host: "history.test", Path: repo}))))
	if r := wait(request.RequestID); r.Status != "completed" {
		t.Fatal(r.Error)
	}
	p := a.current().current()
	selected := p.CommitID()
	target := p.timeline.ID(1)
	queue, _ := gitSettingQueue(t, a)
	start := func() cmdexec.Result {
		r := a.ExecuteUICommand(a.pageCommandRequest("message.open", string(cmdexec.EncodeArgs(historyMenuInput{Target: target}))))
		if r.Status != "accepted" || !p.metadataJob.Busy {
			t.Fatal(r)
		}
		return r
	}
	first := start()
	deliver := receiveProfileCallback(t, queue)
	began := p.metadataJob.Started
	if v := a.shellProgressUIState(began.Add(shellProgressDelay - time.Millisecond)); v != nil {
		t.Fatal("early progress", v)
	}
	progress := a.shellProgressUIState(began.Add(shellProgressDelay))
	if progress == nil || progress.Name != "commit-info" || progress.Cancel == nil || progress.Cancel.ID != "task.cancel" {
		t.Fatal("missing cancelable metadata read", progress)
	}
	if jobs := a.activityJobs(); len(jobs) != 1 || jobs[0].Name != progress.Name || jobs[0].Generation != progress.Generation || jobs[0].Identity != progress.Identity {
		t.Fatal("inconsistent task identities", jobs)
	}
	clickShellProgressCancel(t, a, "commit-info")
	if done, _ := a.UICommandResult(first.RequestID); done.Status != "canceled" || p.metadataJob.Busy {
		t.Fatal("failed to cancel metadata read", done)
	}
	second := start()
	deliver()
	if a.messagePanel.Open() || !p.metadataJob.Busy || p.CommitID() != selected {
		t.Fatal("canceled read changed the page")
	}
	if stale := a.ExecuteUICommand(*offered(progress.Cancel)); stale.Status != "rejected" || !p.metadataJob.Busy {
		t.Fatal("stale button canceled replacement")
	}
	receiveProfileCallback(t, queue)()
	if done, _ := a.UICommandResult(second.RequestID); done.Status != "completed" || !a.messagePanel.Open() || a.messagePanel.Commit().OID != target || p.CommitID() != selected {
		t.Fatal("failed to display new message", done)
	}
}

func TestSummaryRefreshFreezesCompleteDisplayedMetadata(t *testing.T) {
	a, p, _ := historyReadFixture(t)
	p.timeline = p.timeline.Selecting([]string{p.CommitID()})
	{
		updatedCommit := p.Commit()
		updatedCommit.Message = "Old title\n\nOld complete message"
		p.installPageState(p.WithCommit(updatedCommit))
	}
	rememberDetail(p)
	summary := p.Commit()
	summary.SummaryOnly, summary.Message = true, "New title"
	p.timeline = p.timeline.WithCommits([]gitread.Commit{summary})
	next := a.installHistoryReading(p, historyInstallation{cursor: summary.OID}, true)
	if !next.needsFiles || !p.SummaryOnly() || p.Commit().Message != "New title" {
		t.Fatal("refresh did not request new metadata", p.Commit())
	}
	p.detailJob.Busy = true
	shown := renderedDetailPage(p)
	if !shown.loadingSnapshot || shown.Commit().Message != "Old title\n\nOld complete message" {
		t.Fatal("refresh presented a partial message alongside old files", shown.Commit())
	}
}

func importSummaryHistory(t *testing.T, repo string, count int) {
	t.Helper()
	var input strings.Builder
	for i := 1; i <= count; i++ {
		message := fmt.Sprintf("Summary %d\n\nonly-in-body-%04d\n", i, i)
		fmt.Fprintf(&input, "commit refs/heads/summaries\ncommitter Example <person@example.test> %d +0000\ndata %d\n%s\n", 1700000000+i, len(message), message)
	}
	cmd := exec.Command("git", "-C", repo, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(input.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
}

// A long single branch can look small when opening a repository. Exercise
// both initial strategies through the same commands used by the history view.
func TestLocalSummaryOnFirstOpen(t *testing.T) {
	for _, tc := range []struct {
		count, limit int
		windows      []int
		summary      bool
	}{
		{1999, 100000, []int{1999}, false},
		{1999, -1, []int{1999}, false},
		{2000, 100000, []int{200, 2000}, true},
		{2100, -1, []int{2100}, true},
		{2100, 2000, []int{200}, true},
		{2100, 0, []int{200}, false},
	} {
		t.Run(fmt.Sprintf("%d/limit_%d", tc.count, tc.limit), func(t *testing.T) {
			a, _, wait := readingFixture(t)
			repo := t.TempDir()
			if out, err := exec.Command("git", "-C", repo, "init", "-qb", "summaries").CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			importSummaryHistory(t, repo, tc.count)
			a.prefs.HistoryBatch = 200
			a.prefs.AutoHistoryLimit = tc.limit
			run := func(id string, args cmdexec.Payload) cmdexec.Result {
				t.Helper()
				return readRun(t, a, wait, id, args)
			}
			r := run("repo.open", sourceExample{Path: repo})
			t.Cleanup(a.current().stop)
			p := a.current().current()
			var windows []int
			for _, e := range presentationFacts(r, "page.body.ready") {
				if h := history.HistoryWindowFact.In(e.After); h != nil {
					windows = append(windows, h.Loaded)
				}
			}
			loaded := tc.windows[len(tc.windows)-1]
			if !slices.Equal(windows, tc.windows) || p.timeline.Len() != loaded || p.timeline.More() != (loaded < tc.count) || !p.historyIndex.TotalKnown() || p.historyIndex.Len() != tc.count {
				t.Fatal("unexpected history on open", windows, historyWindow(p))
			}
			if p.SummaryOnly() || !strings.Contains(p.Commit().Message, "only-in-body") || (p.loadedFilter == nil) != tc.summary {
				t.Fatal("missing selected detail or wrong search cache", p.Commit(), p.loadedFilter != nil)
			}
			for i, c := range p.timeline.Commits() {
				if c.SummaryOnly != tc.summary || (c.Identity().Email == "") != tc.summary || strings.Contains(c.Message, "only-in-body") == tc.summary {
					t.Fatalf("row %d, unexpected summary or body %+v", i, c)
				}
			}
			if p.timeline.More() {
				run("history.load", historyMenuInput{Mode: "all"})
				if p.timeline.Len() != tc.count || p.timeline.More() || !p.timeline.Commits()[tc.count-1].SummaryOnly {
					t.Fatal("cannot finish fixed traversal", historyWindow(p))
				}
			}
			if !tc.summary {
				// A full first batch can be followed by summary-only pages.
				// Such a window must never serve as a complete body index.
				run("history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("only-in-body-0023")})
				if p.timeline.Len() != 1 || p.CommitSubject() != "Summary 23" {
					t.Fatal("body search lost matches after loading all", p.timeline.Len(), p.CommitSubject())
				}
				return
			}
			target := p.timeline.Commits()[tc.count-23]
			if tc.count == 2000 {
				a.commandLibrary = a.commandLibrary.WithVisibility(true, a.commandLibrary.Session())
				row := p.timeline.Row()
				p.timeline = p.timeline.WithRow(tc.count - 23)
				got := run("search.open", cmdexec.Empty{})
				if len(got.Tasks) != 1 || !a.commandLibrary.Open() || a.messagePanel.Commit().OID != target.OID || len(presentationFacts(got, "panel.closed")) != 0 {
					t.Fatal("search metadata changed its source", got)
				}
				run("panel.close", panelExample{Panel: "message"})
				p.timeline = p.timeline.WithRow(row)
			}
			opened := run("message.open", tabExample{Target: target.OID})
			if tc.count == 2000 && (len(opened.Tasks) != 1 || a.commandLibrary.Open() || len(presentationFacts(opened, "panel.closed")) != 1) {
				t.Fatal("direct metadata missed its source", opened)
			}
			const message = "Summary 23\n\nonly-in-body-0023"
			if a.messagePanel.Commit().Message != message || a.messagePanel.Commit().Identity().Email != "person@example.test" || p.CommitID() == target.OID {
				t.Fatal("incorrect detail for unselected summary", a.messagePanel.Commit())
			}
			run("panel.close", panelExample{Panel: "message"})
			tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c) }, 300, 100)
			tt.Frame()
			run("clipboard.copy", copyExample{Kind: "message", Target: target.OID})
			if tt.Clipboard() != message {
				t.Fatal("body not copied", tt.Clipboard())
			}
			run("history.select", historyChoiceInput{Mode: "replace", Commits: []string{target.OID}})
			run("page.refresh", cmdexec.Empty{})
			if p.CommitID() != target.OID || p.SummaryOnly() || p.Commit().Message != message {
				t.Fatal("refresh lost reading", p.Commit())
			}
			run("history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("only-in-body-0023")})
			if p.timeline.Len() != 1 || p.CommitID() != target.OID || p.Commit().Message != message {
				t.Fatal("body search failed", p.timeline.Len(), p.Commit())
			}
		})
	}
}

func TestPagedHistoryDeepLocationAndRefresh(t *testing.T) {
	a, _, wait := readingFixture(t)
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-qb", "summaries")
	importSummaryHistory(t, dir, 2100)
	target := git("rev-parse", "HEAD~1543")
	a.prefs.HistoryBatch = 200
	a.prefs.AutoHistoryLimit = 2000
	run := func(id string, args cmdexec.Payload) { t.Helper(); readRun(t, a, wait, id, args) }
	run("repo.open", sourceExample{Path: dir})
	s := a.current()
	t.Cleanup(s.stop)
	p := s.current()
	idx := p.historyIndex
	if !idx.HasPackedIDs() || idx.Position(target) != 1543 || p.timeline.Len() != 200 || !p.timeline.More() {
		t.Fatal("expected a paged traversal", historyWindow(p))
	}
	run("history.load", historyMenuInput{Mode: "next"})
	if p.timeline.Len() != 400 || p.historyIndex != idx || !p.timeline.More() || idx.Position(p.timeline.ID(399)) != 399 {
		t.Fatal("lost traversal on next", historyWindow(p))
	}
	run("history.locate", refExample{Repository: p.repo.Identity(), Page: p.ID(), Worktree: p.repo.Path, Target: target})
	verify := func() {
		t.Helper()
		if s.current() != p || p.CommitID() != target || p.SummaryOnly() || !strings.Contains(p.Commit().Message, "only-in-body-0557") || p.timeline.Start() <= 0 || !p.timeline.More() || p.timeline.Len() != 200 || p.historyIndex.Len() != 2100 {
			t.Fatal("lost destination", historyWindow(p))
		}
		for i := range p.timeline.Commits() {
			if idx.Position(p.timeline.ID(i)) != p.timeline.Start()+i {
				t.Fatal("shifted traversal", i)
			}
		}
	}
	verify()
	start := p.timeline.Start()
	run("page.refresh", cmdexec.Empty{})
	verify()
	if p.timeline.Start() != start {
		t.Fatal("refresh moved the history window")
	}
}

// Exercise the real OpenSSH adapter against a local shell and a real Git
// repository. Neither the transport nor the fixture needs a network login.
func TestRemoteSummaryWindowAndFullActions(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	importSummaryHistory(t, repo, 2100)
	run := func(id string, args cmdexec.Payload) cmdexec.Result {
		t.Helper()
		result := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
		if result.Status == "accepted" {
			result = wait(result.RequestID)
		}
		if result.Status != "completed" {
			t.Fatalf("%s: %s %+v", id, result.Status, result.Error)
		}
		return result
	}
	a.prefs.HistoryBatch = 200
	a.prefs.AutoHistoryLimit = 100000
	r := run("repo.ssh.open", sourceExample{Host: "history.test", Path: repo})
	p := a.current().current()
	if p.timeline.Len() != 2101 || p.timeline.More() || !p.historyIndex.TotalKnown() {
		t.Fatal(historyWindow(p))
	}
	var windows []int
	for _, effect := range presentationFacts(r, "page.body.ready") {
		if h := history.HistoryWindowFact.In(effect.After); h != nil {
			windows = append(windows, h.Loaded)
		}
	}
	if fmt.Sprint(windows) != "[200 2000 2101]" {
		t.Fatal("staged windows", windows)
	}
	if p.SummaryOnly() || !p.timeline.Commits()[1].SummaryOnly || p.timeline.Commits()[1].Identity().Email != "" || strings.Contains(p.timeline.Commits()[1].Message, "only-in-body") {
		t.Fatal("summary leaked details or initial selection was not hydrated")
	}
	target := p.timeline.Commits()[2]
	run("message.open", tabExample{Target: target.OID})
	if !strings.Contains(a.messagePanel.Commit().Message, "only-in-body") || a.messagePanel.Commit().Identity().Email != "person@example.test" || p.CommitID() == target.OID {
		t.Fatal("unselected message did not resolve")
	}
	run("panel.close", panelExample{Panel: "message"})
	tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c) }, 300, 100)
	tt.Frame()
	run("clipboard.copy", copyExample{Kind: "message", Target: target.OID})
	if !strings.Contains(tt.Clipboard(), "only-in-body") {
		t.Fatal("only the subject was copied")
	}
	run("clipboard.copy", copyExample{Kind: "committer-email", Target: target.OID})
	if tt.Clipboard() != "person@example.test" {
		t.Fatal("unselected committer email missing")
	}
	run("history.select", historyChoiceInput{Mode: "replace", Commits: []string{target.OID}})
	if p.SummaryOnly() || p.CommitID() != target.OID || !strings.Contains(p.Commit().Message, "only-in-body") || p.Commit().Identity().Email != "person@example.test" {
		t.Fatal("selected commit metadata missing")
	}
	run("page.refresh", cmdexec.Empty{})
	if p.CommitID() != target.OID || p.SummaryOnly() || p.timeline.Len() != 2101 {
		t.Fatal("refresh lost selected commit or history", historyWindow(p))
	}
	a.prefs.AutoHistoryLimit = 0
	run("identity.search", historyMenuInput{Kind: "committer", Target: p.timeline.ID(8), Mode: "current"})
	if p.timeline.Query().Text != "<person@example.test>" || p.timeline.Len() != 200 || !p.timeline.More() {
		t.Fatal("identity search failed", p.timeline.Query().Text, p.timeline.Len())
	}
	run("history.load", historyMenuInput{Mode: "next"})
	if p.timeline.Len() != 400 || !p.timeline.More() || !p.timeline.Commits()[399].SummaryOnly {
		t.Fatal("next", historyWindow(p))
	}
	run("history.load", historyMenuInput{Mode: "all"})
	if p.timeline.Len() != 2100 || p.timeline.More() || !p.timeline.Commits()[2099].SummaryOnly {
		t.Fatal("all", historyWindow(p))
	}
	run("history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("only-in-body-0023")})
	if p.timeline.Len() != 1 || p.CommitSubject() != "Summary 23" {
		t.Fatal("Git body search lost matches", p.timeline.Len(), p.CommitSubject())
	}
}

func TestCLIUIReportsSummaryProgress(t *testing.T) {
	a, p, _, req, _ := cliUIFixture(t)
	p.primaryJob.Result = "timeout"
	p.timeline = p.timeline.WithMore(true)
	p.metadataJob.Busy, p.treeJob.Busy, p.statsJob.Busy = true, true, true
	view := cliUIViewFor(t, a, req)
	if !slices.Equal(view.Jobs, []string{"commit-info"}) {
		t.Fatal("CLI job allowlist changed", view.Jobs)
	}
	if view.HistoryWindow == nil || view.HistoryWindow.Loaded != p.timeline.Len() || !view.HistoryWindow.HasMore || view.HistoryResult != "timeout" {
		t.Fatal("missing progress on the authorized page", view.HistoryWindow, view.HistoryResult)
	}
}
