package app

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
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
	run := func(id string, args uiCommandArgs) {
		t.Helper()
		result := a.ExecuteUICommand(a.pageCommandRequest(id, string(commandArguments(args))))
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
	run("repo.ssh.open", uiCommandArgs{Host: "history.test", Path: repo})
	p := a.current().current()
	if p.commit.Subject() != git("show", "-s", "--format=%s", tip) || p.commits[0].Subject() != p.commit.Subject() {
		t.Fatal("inconsistent multi-line subject", p.commit, p.commits[0])
	}
	tt := ui.NewTester(func(c *ui.Context) { a.bindDiagnosticServices(c) }, 300, 100)
	tt.Frame()
	check := func(selected bool) {
		t.Helper()
		run("page.refresh", uiCommandArgs{})
		title := git("show", "-s", "--format=%s", id)
		message := git("show", "-s", "--format=%B", id)
		parents := strings.Fields(git("show", "-s", "--format=%P", id))
		if len(p.commits) < 2 || p.commits[1].OID != id || p.commits[1].Subject() != title || !slices.Equal(p.commits[1].Parents, parents) {
			t.Fatalf("refresh retained old summary, want %q %v, got %+v", title, parents, p.commits)
		}
		if !selected && p.commit.OID != tip {
			t.Fatal("unexpected selection change")
		}
		run("clipboard.copy", uiCommandArgs{Kind: "message", Target: id})
		if strings.TrimSpace(tt.Clipboard()) != message {
			t.Fatal("stale clipboard", tt.Clipboard(), message)
		}
		if !selected {
			run("history.select", uiCommandArgs{Mode: "replace", Commits: []string{id}})
		}
		if p.commit.OID != id || p.commit.SummaryOnly || strings.TrimSpace(p.commit.Message) != message || !slices.Equal(p.commit.Parents, parents) {
			t.Fatal("stale selection", p.commit)
		}
		if len(parents) == 0 {
			if p.comparison.Old != p.repo.EmptyTree || len(p.files) != 1 || p.files[0].Path != "notes.txt" || p.files[0].Status != "A" {
				t.Fatalf("expected a root diff, got %+v %+v", p.comparison, p.files)
			}
		} else if p.comparison.Old != parent || len(p.files) != 0 {
			t.Fatal("expected original empty diff", p.comparison, p.files)
		}
	}
	run("clipboard.copy", uiCommandArgs{Kind: "message", Target: id})
	for i, body := range []string{"first body", "second body"} {
		replacement := git("commit-tree", id+"^{tree}", "-m", "Replacement", "-m", body)
		git("replace", "-f", id, replacement)
		check(i != 0)
	}
	git("replace", "-d", id)
	check(true)

	// A user comparison remains pinned to its explicit endpoints even if
	// the selected commit is replaced by a root with a different parent list.
	run("history.select", uiCommandArgs{Mode: "replace", Commits: []string{tip, id}})
	before := p.comparison
	if !p.explicitCommitComparison() {
		t.Fatal("missing two-commit comparison")
	}
	git("branch", "keep-middle", id)
	git("replace", tip, git("commit-tree", tip+"^{tree}", "-m", "New tip"))
	run("page.refresh", uiCommandArgs{})
	if p.comparison != before || p.selected.Len() != 2 || p.commit.Subject() != "New tip" {
		t.Fatal("refresh replaced comparison endpoints", before, p.comparison, p.commit)
	}
}

func TestRemoteSummaryMetadataProgressCancelsOnlyOriginalRead(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	if out, err := exec.Command("git", "-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "Tip").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	request := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(commandArguments(uiCommandArgs{Host: "history.test", Path: repo}))))
	if r := wait(request.RequestID); r.Status != "completed" {
		t.Fatal(r.Error)
	}
	p := a.current().current()
	selected := p.commit.OID
	target := p.commits[1].OID
	queue, _ := gitSettingQueue(t, a)
	start := func() UICommandResult {
		r := a.ExecuteUICommand(a.pageCommandRequest("message.open", string(commandArguments(uiCommandArgs{Target: target}))))
		if r.Status != "accepted" || !p.metadataJob.busy {
			t.Fatal(r)
		}
		return r
	}
	first := start()
	deliver := receiveProfileCallback(t, queue)
	began := p.metadataJob.started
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
	if done, _ := a.UICommandResult(first.RequestID); done.Status != "canceled" || p.metadataJob.busy {
		t.Fatal("failed to cancel metadata read", done)
	}
	second := start()
	deliver()
	if a.messageOpen || !p.metadataJob.busy || p.commit.OID != selected {
		t.Fatal("canceled read changed the page")
	}
	if stale := a.ExecuteUICommand(*progress.Cancel); stale.Status != "rejected" || !p.metadataJob.busy {
		t.Fatal("stale button canceled replacement")
	}
	receiveProfileCallback(t, queue)()
	if done, _ := a.UICommandResult(second.RequestID); done.Status != "completed" || !a.messageOpen || a.messageCommit.OID != target || p.commit.OID != selected {
		t.Fatal("failed to display new message", done)
	}
}

func TestSummaryRefreshFreezesCompleteDisplayedMetadata(t *testing.T) {
	a, p, _ := historyReadFixture(t)
	p.selected.replace([]string{p.commit.OID})
	p.commit.Message = "Old title\n\nOld complete message"
	rememberDetail(p)
	summary := p.commit
	summary.SummaryOnly, summary.Message = true, "New title"
	p.commits = []gitread.Commit{summary}
	next := a.installHistoryReading(p, historyInstallation{cursor: summary.OID}, true)
	if !next.needsFiles || !p.commit.SummaryOnly || p.commit.Message != "New title" {
		t.Fatal("refresh did not request new metadata", p.commit)
	}
	p.detailJob.busy = true
	shown := renderedDetailPage(p)
	if !shown.loadingSnapshot || shown.commit.Message != "Old title\n\nOld complete message" {
		t.Fatal("refresh presented a partial message alongside old files", shown.commit)
	}
}

// Exercise the real OpenSSH adapter against a local shell and a real Git
// repository. Neither the transport nor the fixture needs a network login.
func TestRemoteSummaryWindowAndFullActions(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	var input strings.Builder
	for i := 1; i <= 2100; i++ {
		message := fmt.Sprintf("Summary %d\n\nonly-in-body-%04d\n", i, i)
		fmt.Fprintf(&input, "commit refs/heads/summaries\ncommitter Example <person@example.test> %d +0000\ndata %d\n%s\n", 1700000000+i, len(message), message)
	}
	cmd := exec.Command("git", "-C", repo, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(input.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	run := func(id string, args uiCommandArgs) UICommandResult {
		t.Helper()
		result := a.ExecuteUICommand(a.pageCommandRequest(id, string(commandArguments(args))))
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
	r := run("repo.ssh.open", uiCommandArgs{Host: "history.test", Path: repo})
	p := a.current().current()
	if len(p.commits) != 2101 || p.more || !p.historyIndex.TotalKnown() {
		t.Fatal(historyWindow(p))
	}
	var windows []int
	for _, effect := range presentationFacts(r, "page.body.ready") {
		if h := effect.After.HistoryWindow; h != nil {
			windows = append(windows, h.Loaded)
		}
	}
	if fmt.Sprint(windows) != "[200 2000 2101]" {
		t.Fatal("staged windows", windows)
	}
	if p.commit.SummaryOnly || !p.commits[1].SummaryOnly || p.commits[1].Identity().Email != "" || strings.Contains(p.commits[1].Message, "only-in-body") {
		t.Fatal("summary leaked details or initial selection was not hydrated")
	}
	target := p.commits[2]
	run("message.open", uiCommandArgs{Target: target.OID})
	if !strings.Contains(a.messageCommit.Message, "only-in-body") || a.messageCommit.Identity().Email != "person@example.test" || p.commit.OID == target.OID {
		t.Fatal("unselected message did not resolve")
	}
	run("panel.close", uiCommandArgs{Panel: "message"})
	tt := ui.NewTester(func(c *ui.Context) { a.bindDiagnosticServices(c) }, 300, 100)
	tt.Frame()
	run("clipboard.copy", uiCommandArgs{Kind: "message", Target: target.OID})
	if !strings.Contains(tt.Clipboard(), "only-in-body") {
		t.Fatal("only the subject was copied")
	}
	run("clipboard.copy", uiCommandArgs{Kind: "committer-email", Target: target.OID})
	if tt.Clipboard() != "person@example.test" {
		t.Fatal("unselected committer email missing")
	}
	run("history.select", uiCommandArgs{Mode: "replace", Commits: []string{target.OID}})
	if p.commit.SummaryOnly || p.commit.OID != target.OID || !strings.Contains(p.commit.Message, "only-in-body") || p.commit.Identity().Email != "person@example.test" {
		t.Fatal("selected commit metadata missing")
	}
	run("page.refresh", uiCommandArgs{})
	if p.commit.OID != target.OID || p.commit.SummaryOnly || len(p.commits) != 2101 {
		t.Fatal("refresh lost selected commit or history", historyWindow(p))
	}
	a.prefs.AutoHistoryLimit = 0
	run("identity.search", uiCommandArgs{Kind: "committer", Target: p.commits[8].OID, Mode: "current"})
	if p.query.Text != "<person@example.test>" || len(p.commits) != 200 || !p.more {
		t.Fatal("identity search failed", p.query.Text, len(p.commits))
	}
	run("history.load", uiCommandArgs{Mode: "next"})
	if len(p.commits) != 400 || !p.more || !p.commits[399].SummaryOnly {
		t.Fatal("next", historyWindow(p))
	}
	run("history.load", uiCommandArgs{Mode: "all"})
	if len(p.commits) != 2100 || p.more || !p.commits[2099].SummaryOnly {
		t.Fatal("all", historyWindow(p))
	}
	run("history.search", uiCommandArgs{Kind: "message", Query: uiText("only-in-body-0023")})
	if len(p.commits) != 1 || p.commit.Subject() != "Summary 23" {
		t.Fatal("Git body search lost matches", len(p.commits), p.commit.Subject())
	}
}

func TestCLIUIReportsSummaryProgress(t *testing.T) {
	a, p, _, req, _ := cliUIFixture(t)
	p.historyJob.result = "timeout"
	p.more = true
	p.metadataJob.busy, p.treeJob.busy, p.statsJob.busy = true, true, true
	view := cliUIViewFor(t, a, req)
	if !slices.Equal(view.Jobs, []string{"commit-info"}) {
		t.Fatal("CLI job allowlist changed", view.Jobs)
	}
	if view.HistoryWindow == nil || view.HistoryWindow.Loaded != len(p.commits) || !view.HistoryWindow.HasMore || view.HistoryResult != "timeout" {
		t.Fatal("missing progress on the authorized page", view.HistoryWindow, view.HistoryResult)
	}
}
