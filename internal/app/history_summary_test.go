package app

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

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
	if p.commit.SummaryOnly || !p.commits[1].SummaryOnly || p.commits[1].Email != "" || strings.Contains(p.commits[1].Message, "only-in-body") {
		t.Fatal("summary leaked details or initial selection was not hydrated")
	}
	target := p.commits[2]
	run("message.open", uiCommandArgs{Target: target.OID})
	if !strings.Contains(a.messageCommit.Message, "only-in-body") || a.messageCommit.Email != "person@example.test" || p.commit.OID == target.OID {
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
	if p.commit.SummaryOnly || p.commit.OID != target.OID || !strings.Contains(p.commit.Message, "only-in-body") || p.commit.Email != "person@example.test" {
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
	view := cliUIViewFor(t, a, req)
	if view.HistoryWindow == nil || view.HistoryWindow.Loaded != len(p.commits) || !view.HistoryWindow.HasMore || view.HistoryResult != "timeout" {
		t.Fatal("missing progress on the authorized page", view.HistoryWindow, view.HistoryResult)
	}
}
