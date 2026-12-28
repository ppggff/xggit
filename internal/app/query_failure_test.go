package app

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
	"xggit/internal/feature/history"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func failQueryCommand(t *testing.T, a *App, wait func(cmdexec.Result) cmdexec.Result, id string, args cmdexec.Payload) {
	t.Helper()
	got := wait(a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args)))))
	if got.Status != "failed" {
		t.Fatalf("%s did not fail: %+v", id, got)
	}
}
func restoreQueryFixture(t *testing.T, a *App, p *page, wait func(cmdexec.Result) cmdexec.Result) *page {
	t.Helper()
	data, err := json.Marshal(capturePage(p))
	if err != nil {
		t.Fatal(err)
	}
	var saved savedPage
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	q := newPage(p.repo, p.Title(), p.Kind())
	applyPageInputs(q, saved)
	q.primary = q.primary.Begin(primaryTarget{saved: &saved, unverified: true}, q.primaryJob.Seq)
	a.current().pages.Replace(a.current().pages.Index(), q)
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	return q
}
func TestFailedQueriesRestoreRefreshAndRetryWithoutSubmittingDraft(t *testing.T) {
	for _, kind := range []string{"history", "code"} {
		t.Run(kind, func(t *testing.T) {
			a, p, wait := readingFixture(t, "sha256")
			if kind == "code" {
				readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
				p = a.current().current()
			}
			before := viewerFingerprint(t, p.repo.Path)
			// B fails while A remains the applied query/results.
			if kind == "code" {
				// New failed page has no applied results; it must not execute C on refresh.
				readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
				p = a.current().current()
				q := newPage(p.repo, "代码搜索测试", "search")
				q.installPageState(q.WithRevision(p.SourceRevision()))
				a.current().pages.Replace(a.current().pages.Index(), q)
				p = q
				submitRecoveryCodeUI(t, a, p, "[", true)
			} else {
				failQueryCommand(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("["), Kind: "message", Regexp: cmdexec.Bool(true)})
			}
			f := failedQuery(p)
			if f == nil || f.Query.Text != "[" || !f.Query.Regexp || f.Error == "" {
				t.Fatal("failed request missing", f)
			}
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("C draft 未提交").WithRegexp(false))
			p = restoreQueryFixture(t, a, p, wait)
			if p.timeline.Draft().Text() != "C draft 未提交" || p.timeline.Draft().Regexp() || failedQuery(p) == nil || failedQuery(p).Query.Text != "[" {
				t.Fatal("restore mixed draft/failure", capturePage(p))
			}
			if kind == "code" {
				if appliedCodeQueryState(p) != nil {
					t.Fatal("unapplied failed query exposed as applied")
				}
				if p.search.Shown() || len(p.search.Matches()) != 0 {
					t.Fatal("first failed code request was replayed")
				}
			} else if p.timeline.Query().Text != "Second" || p.timeline.Len() != 1 {
				t.Fatal("last good history not restored", p.timeline.Query(), p.timeline.Len())
			}
			readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
			if p.timeline.Draft().Text() != "C draft 未提交" || failedQuery(p) == nil {
				t.Fatal("refresh lost draft or failure")
			}
			// Explicit retry repeats B, not C; another failure remains editable/retryable.
			failQueryCommand(t, a, wait, "page.query.retry", cmdexec.Empty{})
			if p.timeline.Draft().Text() != "C draft 未提交" || p.timeline.Draft().Regexp() || failedQuery(p).Query.Text != "[" {
				t.Fatal("retry submitted draft", capturePage(p))
			}
			// A new successful query clears the saved failure.
			if kind == "code" {
				readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
			} else {
				readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("Second"), Kind: "message", Regexp: cmdexec.Bool(false)})
			}
			if failedQuery(a.current().current()) != nil {
				t.Fatal("success retained failure")
			}
			if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
				t.Fatal("query recovery modified repository")
			}
		})
	}
}

// Exercise the existing in-page button (code.search intentionally opens a
// new page). Drain only this fixture's UI queue; no live application is used.
func submitRecoveryCodeUI(t *testing.T, a *App, p *page, text string, regex bool) {
	t.Helper()
	prior := a.uiPost
	queue := make(chan func(), 100)
	a.uiPost = func(fn func()) { queue <- fn }
	defer func() { a.uiPost = prior }()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText(text).WithRegexp(regex))
	tt := ui.NewTester(a.view, 1100, 800)
	tt.Frame()
	if err := tt.Click(a.tr("搜索")); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(10 * time.Second)
	for p.primaryJob.Busy || p.fileJob.Busy || p.searchJob.Busy {
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("query fixture did not finish")
		}
	}
}
func TestFailedCodeQueryKeepsPreviousSuccessAcrossRestore(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
	p := a.current().current()
	submitRecoveryCodeUI(t, a, p, "[", true)
	if f := failedQuery(p); f == nil || f.Query.Text != "[" || p.search.Query().Text != "new" || len(p.search.Matches()) == 0 {
		t.Fatal("failure lost last results", f, p.search.Query())
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("C draft 未提交").WithRegexp(false))
	p = restoreQueryFixture(t, a, p, wait)
	applied := appliedCodeQueryState(p)
	if applied == nil || applied.Text != "new" || applied.Regexp || applied.Revision != p.SourceRevision() {
		t.Fatal("applied code query not exposed independently", applied)
	}
	if p.search.Query().Text != "new" || len(p.search.Matches()) == 0 || p.timeline.Draft().Text() != "C draft 未提交" || failedQuery(p) == nil {
		t.Fatal("restore did not separate success/failure/draft", capturePage(p))
	}
	failQueryCommand(t, a, wait, "page.query.retry", cmdexec.Empty{})
	if p.timeline.Draft().Text() != "C draft 未提交" || p.search.Query().Text != "new" {
		t.Fatal("retry replaced draft or last results")
	}
}
func TestHistoryEmptySuccessRefreshKeepsAppliedQuery(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("NO_SUCH_COMMIT_MESSAGE"), Kind: "message"})
	if p.timeline.Len() != 0 || p.CommitID() != "" {
		t.Fatal("fixture not empty")
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("Second"))
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	if p.timeline.Query().Text != "NO_SUCH_COMMIT_MESSAGE" || p.timeline.Draft().Text() != "Second" || p.timeline.Len() != 0 {
		t.Fatal("empty refresh submitted draft", p.timeline.Query(), p.timeline.Draft().Text(), p.timeline.Len())
	}
}
func TestQueryFailureDetachedStateTokenAndUI(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	p.queries = history.RestoreQueries(&QueryFailure{Kind: "history", Query: gitread.Query{Text: "[", Kind: "提交信息", Regexp: true, Tips: []string{"a"}}, Error: "invalid expression"}, nil)
	one := a.UIState()
	two := a.UIState()
	if one.Token != two.Token {
		t.Fatal("query changed token")
	}
	one.Repositories[0].Pages[0].FailedQuery.Query.Tips[0] = "mutated"
	if p.queries.Failed().Query.Tips[0] != "a" {
		t.Fatal("state aliases request")
	}
	settleKeyboard(tt)
	if _, ok := tt.Find(a.tr("重试失败查询")); !ok {
		t.Fatal("retry button missing")
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("typed later"))
	if a.UIState().Token == two.Token {
		t.Fatal("draft change absent")
	}
	// A history-only task must be cancelable using the stable page command.
	p.primaryJob.Busy = true
	p.primaryJob.Result = "running"
	generation := p.primaryJob.Seq
	commit := p.CommitID()
	draft := p.timeline.Draft().Text()
	themeRun(t, a, "page.cancel", cmdexec.Empty{})
	if p.primaryJob.Busy || p.CommitID() != commit {
		t.Fatal("history query cancellation lost reading state")
	}
	a.completeTask(&p.primaryJob, generation, func() { p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("late result")) }, errors.New("late error"), cmdkernel.DiscardCanceledRead)
	if p.timeline.Draft().Text() != draft || failedQuery(p) == nil || failedQuery(p).Query.Text != "[" {
		t.Fatal("late query replaced draft or saved failure")
	}
}
func TestQueryFailureLegacyNoFailureAndCommandDraftNoReplay(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	applyPageInputs(p, savedPage{})
	if failedQuery(p) != nil {
		t.Fatal("legacy data invented a failure")
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "page.query.retry"})
	saved := a.snapshotCommandPanel()
	b, _, q := operationFixture(t)
	b.restoreCommandPanel(saved)
	if q.primaryJob.Busy || failedQuery(q) != nil || !b.commandPanel.Open() || len(b.actions.Snapshot()) != 0 {
		t.Fatal("restoring command form replayed retry")
	}
	tt.Key(0, ui.KeyEscape)
}

func TestFailedQueryRetrySucceedsWithoutSubmittingNewDraft(t *testing.T) {
	a, _, wait := readingFixture(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "fail")
	script := filepath.Join(dir, "git-fixture")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'" }
	body := "#!/bin/sh\nfor arg do\n if [ \"$arg\" = grep ] && [ -e " + quote(marker) + " ]; then printf 'transient fixture error' >&2;exit 128;fi\ndone\nexec " + quote(git) + " \"$@\"\n"
	if err = os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(marker, []byte("fail"), 0600); err != nil {
		t.Fatal(err)
	}
	a.prefs.GitExecutable = script
	failQueryCommand(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
	p := a.current().current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("C unsubmitted").WithRegexp(true))
	if err = os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "page.query.retry", cmdexec.Empty{})
	if p.timeline.Draft().Text() != "C unsubmitted" || !p.timeline.Draft().Regexp() || p.search.Query().Text != "new" || p.search.Query().Regexp || len(p.search.Matches()) == 0 || failedQuery(p) != nil {
		t.Fatal("retry did not apply original request independently", capturePage(p))
	}
	if got := a.ExecuteUICommand(a.pageCommandRequest("page.query.retry", "{}")); got.Status != "rejected" {
		t.Fatal("retry remained available after success", got)
	}
}
func TestQueryFailureErrorBoundAndClone(t *testing.T) {
	p := newPage(&gitread.Repo{}, "", "search")
	p.primaryJob.Seq = 4
	p.primaryJob.Busy = true
	p.primaryJob.Err = strings.Repeat("错误", 2000)
	p.primaryJob.Result = "error"
	trackQuery(p, QueryFailure{Kind: "code", Query: gitread.Query{Text: "a", Limit: 17, Tips: []string{"tip"}}})
	a := &App{}
	a.completeTask(&p.primaryJob, p.primaryJob.Seq, nil, errors.New(p.primaryJob.Err), cmdkernel.DiscardCanceledRead)
	f := failedQuery(p)
	if len(f.Error) > 8200 || !utf8.ValidString(f.Error) || f.Query.Limit != 17 {
		t.Fatal("bounded failure invalid", len(f.Error), f.Query.Limit)
	}
	f.Query.Tips[0] = "changed"
	if p.queries.Failed().Query.Tips[0] != "tip" {
		t.Fatal("failure clone aliases request")
	}
}

func TestFailedQueryTerminalStateSurvivesNavigation(t *testing.T) {
	a, p, wait := readingFixture(t)
	failQueryCommand(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("["), Kind: "message", Regexp: cmdexec.Bool(true)})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("later draft").WithRegexp(false))
	readRun(t, a, wait, "history.locate", historyMenuInput{Target: p.CommitID()})
	if failedQuery(p) == nil {
		t.Fatal("location discarded completed failure")
	}
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("Second"), Kind: "message", Regexp: cmdexec.Bool(false)})
	readRun(t, a, wait, "history.locate", historyMenuInput{Target: p.CommitID()})
	p.primaryJob.Stop()
	if failedQuery(p) != nil || capturePage(p).FailedQuery != nil {
		t.Fatal("navigation resurrected old failure")
	}
}
func TestFailedSearchCloseUndoAndFreshAppRestore(t *testing.T) {
	a, history, wait := readingFixture(t, "sha256")
	ensureUndoStorage(t, a)
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
	p := a.current().current()
	submitRecoveryCodeUI(t, a, p, "[", true)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("C draft 未提交").WithRegexp(false))
	closePageForTest(t, a, a.current())
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	p = a.current().current()
	if p.Kind() != "search" || p.timeline.Draft().Text() != "C draft 未提交" || failedQuery(p) == nil || p.search.Query().Text != "new" {
		t.Fatal("close undo lost query states", capturePage(p))
	}
	a.captureSessions()
	data, _ := json.Marshal(a.prefs.OpenSessions)
	var saved []savedSession
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 100)
	b := &App{prefs: defaults(), actions: operation.New(), startup: startupState{}.WithSessions(saved), uiPost: func(fn func()) { queue <- fn }}
	s := &session{repo: history.repo, pages: workspacenav.Of(newPage(history.repo, "history", "history"))}
	b.sessions = workspacenav.Of(s)
	t.Cleanup(s.stop)
	b.restoreSession(s)
	q := s.current()
	b.readRestoredPage(s, q)
	deadline := time.After(10 * time.Second)
	for q.primaryJob.Busy || q.fileJob.Busy || q.searchJob.Busy {
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("fresh app restore did not finish")
		}
	}
	if q.timeline.Draft().Text() != "C draft 未提交" || q.timeline.Draft().Regexp() || q.search.Query().Text != "new" || len(q.search.Matches()) == 0 || failedQuery(q) == nil || failedQuery(q).Query.Text != "[" || b.commands.Len() != 0 || len(b.actions.Snapshot()) != 0 {
		t.Fatal("fresh restore replayed failure or lost A/B/C", capturePage(q))
	}
}
