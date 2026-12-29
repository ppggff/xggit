package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	undostack "xggit/internal/feature/undo"
	"xggit/internal/gitread"
	"xggit/internal/historyread"

	"github.com/egoist/mygo/ui"
)

func referenceFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result, string, string) {
	t.Helper()
	a, p, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	creationGit(t, p.repo.Path, "branch", "scope-topic", "HEAD~1")
	creationGit(t, p.repo.Path, "tag", "scope-blob", "HEAD:README.md")
	refs, err := p.repo.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a.current().refs = refs
	return a, p, wait, "refs/heads/" + p.repo.Branch, "refs/heads/scope-topic"
}

func runScope(t *testing.T, a *App, wait func(cmdexec.Result) cmdexec.Result, mode, target string, enabled *bool) cmdexec.Result {
	t.Helper()
	return readRun(t, a, wait, "history.scope", refExample{Mode: mode, Target: target, Enabled: enabled})
}

func TestReferenceScopeModesPreserveUnsubmittedInputsAndReadonly(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	s := a.current()
	applied := p.timeline.Query().Clone()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted scope draft").WithKind("作者").WithRegexp(true).WithFilter(gitread.HistoryFilter{Path: "unsubmitted/path", Since: "2031-01-01", Until: "2032-01-01"}))
	draft := captureInputs(p)
	baseline := viewerFingerprint(t, p.repo.Path)
	r := runScope(t, a, wait, "only", topic, nil)
	if len(s.current().timeline.Included()) != 1 || !s.current().timeline.Included()[topic] || r.Receipts[0].Effects[0].Kind != "history.scope.applied" {
		t.Fatal(r)
	}
	if !reflect.DeepEqual(captureInputs(p), draft) || !reflect.DeepEqual(historyread.FilterQuery(p.timeline.Query()), historyread.FilterQuery(applied)) {
		t.Fatal("scope submitted an unrelated input")
	}
	runScope(t, a, wait, "include", main, nil)
	runScope(t, a, wait, "hide", topic, nil)
	if !s.current().timeline.Hidden()[topic] || s.current().timeline.Included()[topic] || !s.current().timeline.Included()[main] {
		t.Fatal("hide")
	}
	runScope(t, a, wait, "hide", topic, cmdexec.Bool(false))
	if s.current().timeline.Hidden()[topic] || s.current().timeline.Included()[topic] {
		t.Fatal("unhide must not include")
	}
	runScope(t, a, wait, "hide", topic, cmdexec.Bool(true))
	runScope(t, a, wait, "restore", topic, nil)
	if s.current().timeline.Hidden()[topic] || !s.current().timeline.Included()[topic] {
		t.Fatal("restore must rejoin a selected scope")
	}
	runScope(t, a, wait, "include", main, cmdexec.Bool(false))
	if s.current().timeline.Included()[main] || !s.current().timeline.Included()[topic] {
		t.Fatal("remove include")
	}
	runScope(t, a, wait, "all", "", nil)
	generation := p.primaryJob.Seq
	r = runScope(t, a, wait, "all", "", nil)
	if len(r.Tasks)+len(r.Receipts) != 0 || p.primaryJob.Seq != generation {
		t.Fatal("no-op reloaded")
	}
	if !reflect.DeepEqual(viewerFingerprint(t, p.repo.Path), baseline) || !reflect.DeepEqual(captureInputs(p), draft) {
		t.Fatal("scope changed repository or drafts")
	}
}

func TestReferenceScopePureRejectionStaleRemovalAndBoundedCopies(t *testing.T) {
	a, p, wait, main, _ := referenceFixture(t)
	for _, args := range []refExample{
		{Mode: "only", Target: "refs/tags/scope-blob"}, {Mode: "only", Target: "refs/heads/missing"},
		{Mode: "only", Target: main, Enabled: cmdexec.Bool(false)}, {Mode: "all", Target: main}, {Mode: "include"},
	} {
		before, seq := a.UIState().Token, p.primaryJob.Seq
		args.Page = a.current().current().ID()
		r := a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || a.UIState().Token != before || p.primaryJob.Seq != seq {
			t.Fatal(r)
		}
	}
	s := a.current()
	{
		nextHidden := s.current().timeline.Hidden()
		nextHidden["refs/heads/deleted"] = true
		s.current().timeline = s.current().timeline.WithHidden(nextHidden)
	}
	r := runScope(t, a, wait, "hide", "refs/heads/deleted", cmdexec.Bool(false))
	if len(s.current().timeline.Hidden()) != 0 {
		t.Fatal("stale name not removed")
	}
	r = runScope(t, a, wait, "only", main, nil)
	referenceScopeFact.In(r.Receipts[0].Effects[0].After).Included[0] = "external"
	copy, _ := a.UICommandResult(r.RequestID)
	if referenceScopeFact.In(copy.Receipts[0].Effects[0].After).Included[0] != main {
		t.Fatal("receipt alias")
	}
	state := a.UIState()
	state.Repositories[0].ReferenceScope.Input.Included[0] = "external"
	if a.UIState().Repositories[0].ReferenceScope.Input.Included[0] != main {
		t.Fatal("state alias")
	}
	flags := map[string]bool{}
	for i := 0; i < 500; i++ {
		flags[fmt.Sprintf("refs/heads/%03d-%s", i, strings.Repeat("x", 100))] = true
	}
	v := history.SummarizeScope(flags, nil)
	size := 0
	for _, name := range v.Included {
		size += len(name)
	}
	if size > referenceScopeSummaryBytes || len(v.Included) > 128 || v.IncludedOmitted != 500-len(v.Included) {
		t.Fatal(v)
	}
	flags["refs/heads/499-"+strings.Repeat("x", 100)] = false
	if history.SummarizeScope(flags, nil).Key == v.Key {
		t.Fatal("omitted names absent from fingerprint")
	}
}

func TestReferenceScopeUndoRedoPreservesDraftAndSurvivesSave(t *testing.T) {
	a, p, wait, _, topic := referenceFixture(t)
	s := a.current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted undo draft").WithRegexp(true).WithFilter(gitread.HistoryFilter{Path: "draft/path", Since: "2040-01-01"}))
	draft := captureInputs(p)
	runScope(t, a, wait, "only", topic, nil)
	cmd, reason := a.undoReady(s, false)
	if reason != "" || cmd.Kind != "scope" || len(cmd.Before.Included) != 0 || !cmd.After.Included[topic] {
		t.Fatal(reason, cmd)
	}
	data, _ := json.Marshal(undostack.SaveEntries(s.undo.Entries(false)))
	var saved []savedUndo
	if json.Unmarshal(data, &saved) != nil {
		t.Fatal("saved undo")
	}
	s.undo = undostack.FromStacks[undoCommand](loadUndo(saved), s.undo.Entries(true))
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	if len(s.current().timeline.Included()) != 0 || !reflect.DeepEqual(captureInputs(p), draft) {
		t.Fatal("undo changed inputs")
	}
	readRun(t, a, wait, "history.redo", cmdexec.Empty{})
	if !s.current().timeline.Included()[topic] || !reflect.DeepEqual(captureInputs(p), draft) {
		t.Fatal("redo changed inputs")
	}
	if s.undo.Len(true) != 0 || s.undo.Len(false) != 1 {
		t.Fatal("stack")
	}
	// Workspace descriptors retain scope and drafts, not the runtime execution.
	a.captureSessions()
	snapshot := a.prefs.OpenSessions[0]
	if !snapshot.Pages[0].Included[topic] || snapshot.Pages[0].Inputs.Text != draft.Text {
		t.Fatal("saved scope/draft")
	}
}

func TestReferenceScopeInterruptsUndoFromRestoredPrestate(t *testing.T) {
	for _, mode := range []string{"include", "hide", "all"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait, main, topic := referenceFixture(t)
			s := a.current()
			runScope(t, a, wait, "only", main, nil)
			runScope(t, a, wait, "include", topic, nil)
			queue := fileSelectionQueue(a)
			undo := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
			if !s.undoRun.progress.Busy() || !s.current().timeline.Included()[topic] {
				t.Fatal("undo was not pending")
			}
			args := historyMenuInput{Mode: mode, Target: topic}
			if mode == "all" {
				args.Target = ""
			}
			args.Page = a.current().current().ID()
			r := a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(cmdexec.EncodeArgs(args))))
			r = waitReadLifecycle(t, a, queue, r)
			if r.Status != "completed" {
				t.Fatal(r)
			}
			if mode == "include" { // This is a no-op relative to the restored {A,B}.
				if !s.current().timeline.Included()[main] || !s.current().timeline.Included()[topic] || len(r.Receipts) != 0 {
					t.Fatal("lost canceled Undo prestate")
				}
			} else {
				before := referenceScopeFact.In(r.Receipts[0].Effects[0].Before)
				if before.IncludedCount != 2 {
					t.Fatal("receipt used transient undo input", before)
				}
				if mode == "hide" && (!s.current().timeline.Included()[main] || s.current().timeline.Included()[topic] || !s.current().timeline.Hidden()[topic]) {
					t.Fatal("hide")
				}
			}
			undo, _ = a.UICommandResult(undo.RequestID)
			if undo.Status != "canceled" || s.undoRun.progress.Busy() || p.primaryJob.Busy {
				t.Fatal("old undo still owns work", undo)
			}
		})
	}
}

func TestReferenceScopeFailureAndCancelDoNotMoveUndo(t *testing.T) {
	a, _, wait, main, topic := referenceFixture(t)
	s := a.current()
	runScope(t, a, wait, "only", main, nil)
	count := s.undo.Len(false)
	git := a.prefs.GitExecutable
	a.prefs.GitExecutable = "/nonexistent/k2m-git"
	r := wait(a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(cmdexec.EncodeArgs(historyMenuInput{Page: a.current().current().ID(), Mode: "only", Target: topic})))))
	if r.Status != "failed" || s.undo.Len(false) != count || !s.current().timeline.Included()[topic] {
		t.Fatal(r.Status, "failed input or undo")
	}
	state := pageReferenceScopeState(s.current())
	if state.Applied == nil || state.Input.Key == state.Applied.Key || state.Error == "" {
		t.Fatal("failed scope hidden", state)
	}
	a.prefs.GitExecutable = git
	runScope(t, a, wait, "all", "", nil)
	queue := fileSelectionQueue(a)
	r = a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	before := history.ActiveFlags(s.undo.At(false, s.undo.Len(false)-1).After.Included)
	readRun(t, a, waitReadQueue(a, queue, t), "page.cancel", cmdexec.Empty{})
	r = waitReadLifecycle(t, a, queue, r)
	if r.Status != "canceled" || s.undoRun.progress.Busy() || !reflect.DeepEqual(s.current().timeline.Included(), before) {
		t.Fatal("cancel did not restore range", r)
	}
}

func TestReferenceScopeConditionRemovalAndBackgroundSource(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	s := a.current()
	runScope(t, a, wait, "only", main, nil)
	runScope(t, a, wait, "include", topic, nil)
	r := readRun(t, a, wait, "history.condition.remove", historyMenuInput{Target: "include:" + topic})
	if r.CommandID != "history.condition.remove" || r.Receipts[0].Effects[0].Kind != "history.scope.applied" || s.current().timeline.Included()[topic] {
		t.Fatal(r)
	}
	stateDir := os.Getenv("XGGIT_STATE_DIR")
	b, q, _, otherMain, _ := referenceFixture(t)
	other := b.current()
	a.sessions.Append(other)
	t.Setenv("XGGIT_STATE_DIR", stateDir)
	s.workJob.Busy, s.locateJob.Busy = true, true
	r = readRun(t, a, wait, "history.scope", historyMenuInput{Repository: q.repo.Identity(), Page: q.ID(), Mode: "only", Target: otherMain})
	if a.current() != s || !s.workJob.Busy || !s.locateJob.Busy || !other.current().timeline.Included()[otherMain] || r.Target.Owner.Worktree != q.repo.Path {
		t.Fatal("background scope stole foreground")
	}
	s.workJob.Stop()
	s.locateJob.Stop()
	// Restoration must finish before reference scope can replace its query.
	p.awaitList(&savedPage{})
	before := a.UIState().Token
	r = a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(cmdexec.EncodeArgs(historyMenuInput{Page: a.current().current().ID(), Mode: "all"}))))
	if r.Status != "rejected" || a.UIState().Token != before {
		t.Fatal("restore rejection mutated state")
	}
	p.primary = p.primary.Clear()
}

func TestReferenceScopeDelayedBackgroundAndRetirement(t *testing.T) {
	for _, mode := range []string{"background", "epoch", "close"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _, _, topic := referenceFixture(t)
			s := a.current()
			other := newPage(p.repo, "other", "compare")
			s.pages.Append(other)
			queue := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(cmdexec.EncodeArgs(historyMenuInput{Page: a.current().current().ID(), Mode: "only", Target: topic}))))
			if r.Status != "accepted" || len(r.Receipts) != 1 {
				t.Fatal(r)
			}
			readRun(t, a, waitReadQueue(a, queue, t), "page.activate", cmdexec.Address{Page: other.ID()})
			s.workJob.Busy, s.locateJob.Busy = true, true
			if mode == "epoch" {
				s.commandEpoch++
			}
			if mode == "close" {
				readRun(t, a, waitReadQueue(a, queue, t), "repo.close", cmdexec.Address{Repository: s.repo.Identity()})
			}
			r = waitReadLifecycle(t, a, queue, r)
			if mode == "background" {
				if r.Status != "completed" || s.current() != other || !s.workJob.Busy || !s.locateJob.Busy {
					t.Fatal("late read changed foreground", r)
				}
			} else if r.Status != "canceled" || len(bodyFacts(r)) != 0 {
				t.Fatal("retired body published", r)
			}
			s.stop()
		})
	}
}

func TestReferenceScopeMixedConditionRemovalKeepsOneCommand(t *testing.T) {
	a, p, wait, main, _ := referenceFixture(t)
	s := a.current()
	runScope(t, a, wait, "only", main, nil)
	readRun(t, a, wait, "history.filter.add", historyMenuInput{Path: "README.md"})
	count := a.commands.Len()
	r := readRun(t, a, wait, "history.condition.remove", historyMenuInput{Target: "all"})
	if r.CommandID != "history.condition.remove" || a.commands.Len() != count+1 || r.Receipts[0].Effects[0].Kind != "history.scope.applied" || len(s.current().timeline.Included())+len(s.current().timeline.Hidden()) != 0 || len(p.timeline.Query().Filters) != 0 || p.timeline.Query().Text != "" {
		t.Fatal(r)
	}
	if s.undo.At(false, s.undo.Len(false)-1).Kind != "filter" {
		t.Fatal("mixed condition undo lost its query ownership")
	}
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	if !s.current().timeline.Included()[main] || len(p.timeline.Query().Filters) != 1 || p.timeline.Query().Text != "Second" {
		t.Fatal("mixed conditions not restored")
	}
}

func TestReferenceScopeConditionAllAfterCancelingUndoCanLoseScopeRoute(t *testing.T) {
	a, _, wait, main, _ := referenceFixture(t)
	s := a.current()
	runScope(t, a, wait, "only", main, nil)
	runScope(t, a, wait, "all", "", nil)
	queue := fileSelectionQueue(a)
	undo := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	if !s.undoRun.progress.Busy() || s.current().timeline.Included()[main] {
		t.Fatal("pending Undo changed published input")
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("history.condition.remove", `{"target":"all"}`))
	r = waitReadLifecycle(t, a, queue, r)
	if r.Status != "completed" || len(s.current().timeline.Included())+len(s.current().timeline.Hidden()) != 0 || s.pages.At(0).timeline.Query().Text != "" {
		t.Fatal(r)
	}
	undo, _ = a.UICommandResult(undo.RequestID)
	if undo.Status != "canceled" || s.undoRun.progress.Busy() {
		t.Fatal("old undo survived")
	}
}

func TestReferenceScopeCommandFormOnlySendsApplicableArguments(t *testing.T) {
	a, _, wait, main, _ := referenceFixture(t)
	openTestPanel(t, a, "commands.open", formExample{Target: "history.scope"})
	spec, _ := findCommand("history.scope")
	args := a.panelCommandArguments(spec.UICommandSpec)
	var values map[string]any
	json.Unmarshal(args, &values)
	if _, ok := values["enabled"]; ok || values["target"] != main {
		t.Fatal("only form sends invalid optional flags", values)
	}
	r := wait(a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(args))))
	if r.Status != "completed" {
		t.Fatal(r)
	}
	a.commandPanel.State = a.commandPanel.WithField("mode", "include")
	json.Unmarshal(a.panelCommandArguments(spec.UICommandSpec), &values)
	if values["enabled"] != true {
		t.Fatal("include default differs from API", values)
	}
	a.commandPanel.State = a.commandPanel.WithField("mode", "all")
	a.commandPanel.State = a.commandPanel.WithField("target", "unsubmitted target")
	values = map[string]any{}
	json.Unmarshal(a.panelCommandArguments(spec.UICommandSpec), &values)
	if _, ok := values["target"]; ok {
		t.Fatal("all form sends dormant target", values)
	}
	if _, ok := values["enabled"]; ok {
		t.Fatal("all form sends dormant bool", values)
	}
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(a.snapshotCommandPanel())
	if b.commandPanel.Value("target") != "unsubmitted target" || b.commandPanel.Value("mode") != "all" || b.commands.Len() != 0 {
		t.Fatal("dormant draft lost or executed")
	}
}

func TestRemoveLastBranchScopeRestoresEntireGitHistory(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	readRun(t, a, wait, "history.condition.remove", historyMenuInput{Target: "all"})
	runScope(t, a, wait, "only", topic, nil)
	ui.NewTester(func(c *ui.Context) {
		v := a.projectHistory(c, a.current(), p).model.Values()
		if len(v.Conditions) != 0 || len(v.ScopeMenu) != 1 {
			t.Fatal("scope is not separate from conditions", v.Conditions, v.ScopeMenu)
		}
	}, 900, 650)
	readRun(t, a, wait, "history.condition.remove", historyMenuInput{Target: "include:" + topic})
	if p.timeline.ReferenceMode() != "all" || len(p.timeline.PageFilters(p.Kind(), english.Text(nil))) != 0 || p.timeline.Len() == 0 {
		t.Fatal("last removal did not clear scope")
	}
	found := false
	for _, co := range p.timeline.Commits() {
		if co.OID == p.repo.Head {
			found = true
		}
	}
	if !found {
		t.Fatal("restored list omitted the other branch tip", main)
	}
}
