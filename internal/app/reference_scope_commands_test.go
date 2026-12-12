package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"os"
	"reflect"
	"strings"
	"testing"
)

func referenceFixture(t *testing.T) (*App, *page, func(UICommandResult) UICommandResult, string, string) {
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

func runScope(t *testing.T, a *App, wait func(UICommandResult) UICommandResult, mode, target string, enabled *bool) UICommandResult {
	t.Helper()
	return readRun(t, a, wait, "history.scope", uiCommandArgs{Mode: mode, Target: target, Enabled: enabled})
}

func TestReferenceScopeModesPreserveUnsubmittedInputsAndReadonly(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	s := a.current()
	applied := cloneUIQuery(p.query)
	p.queryText, p.queryKind, p.searchRegexp = "unsubmitted scope draft", "作者", true
	p.queryPath, p.since, p.until = "unsubmitted/path", "2031-01-01", "2032-01-01"
	draft := captureInputs(p)
	baseline := viewerFingerprint(t, p.repo.Path)
	r := runScope(t, a, wait, "only", topic, nil)
	if len(s.current().included) != 1 || !s.current().included[topic] || r.Receipts[0].Effects[0].Kind != "history.scope.applied" {
		t.Fatal(r)
	}
	if !reflect.DeepEqual(captureInputs(p), draft) || !reflect.DeepEqual(filterQuery(p.query), filterQuery(applied)) {
		t.Fatal("scope submitted an unrelated input")
	}
	runScope(t, a, wait, "include", main, nil)
	runScope(t, a, wait, "hide", topic, nil)
	if !s.current().hidden[topic] || s.current().included[topic] || !s.current().included[main] {
		t.Fatal("hide")
	}
	runScope(t, a, wait, "hide", topic, uiBool(false))
	if s.current().hidden[topic] || s.current().included[topic] {
		t.Fatal("unhide must not include")
	}
	runScope(t, a, wait, "hide", topic, uiBool(true))
	runScope(t, a, wait, "restore", topic, nil)
	if s.current().hidden[topic] || !s.current().included[topic] {
		t.Fatal("restore must rejoin a selected scope")
	}
	runScope(t, a, wait, "include", main, uiBool(false))
	if s.current().included[main] || !s.current().included[topic] {
		t.Fatal("remove include")
	}
	runScope(t, a, wait, "all", "", nil)
	generation := p.historyJob.seq
	r = runScope(t, a, wait, "all", "", nil)
	if len(r.Tasks)+len(r.Receipts) != 0 || p.historyJob.seq != generation {
		t.Fatal("no-op reloaded")
	}
	if !reflect.DeepEqual(viewerFingerprint(t, p.repo.Path), baseline) || !reflect.DeepEqual(captureInputs(p), draft) {
		t.Fatal("scope changed repository or drafts")
	}
}

func TestReferenceScopePureRejectionStaleRemovalAndBoundedCopies(t *testing.T) {
	a, p, wait, main, _ := referenceFixture(t)
	for _, args := range []uiCommandArgs{
		{Mode: "only", Target: "refs/tags/scope-blob"}, {Mode: "only", Target: "refs/heads/missing"},
		{Mode: "only", Target: main, Enabled: uiBool(false)}, {Mode: "all", Target: main}, {Mode: "include"},
	} {
		before, seq := a.UIState().Token, p.historyJob.seq
		args.Page = a.current().current().id
		r := a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(commandArguments(args))))
		if r.Status != "rejected" || a.UIState().Token != before || p.historyJob.seq != seq {
			t.Fatal(r)
		}
	}
	s := a.current()
	s.current().hidden["refs/heads/deleted"] = true
	r := runScope(t, a, wait, "hide", "refs/heads/deleted", uiBool(false))
	if len(s.current().hidden) != 0 {
		t.Fatal("stale name not removed")
	}
	r = runScope(t, a, wait, "only", main, nil)
	r.Receipts[0].Effects[0].After.ReferenceScope.Included[0] = "external"
	copy, _ := a.UICommandResult(r.RequestID)
	if copy.Receipts[0].Effects[0].After.ReferenceScope.Included[0] != main {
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
	v := referenceScopeValue(flags, nil)
	size := 0
	for _, name := range v.Included {
		size += len(name)
	}
	if size > referenceScopeSummaryBytes || len(v.Included) > 128 || v.IncludedOmitted != 500-len(v.Included) {
		t.Fatal(v)
	}
	flags["refs/heads/499-"+strings.Repeat("x", 100)] = false
	if referenceScopeValue(flags, nil).Key == v.Key {
		t.Fatal("omitted names absent from fingerprint")
	}
}

func TestReferenceScopeUndoRedoPreservesDraftAndSurvivesSave(t *testing.T) {
	a, p, wait, _, topic := referenceFixture(t)
	s := a.current()
	p.queryText = "unsubmitted undo draft"
	p.queryPath, p.since, p.searchRegexp = "draft/path", "2040-01-01", true
	draft := captureInputs(p)
	runScope(t, a, wait, "only", topic, nil)
	cmd, reason := a.undoReady(s, false)
	if reason != "" || cmd.kind != "scope" || len(cmd.before.Included) != 0 || !cmd.after.Included[topic] {
		t.Fatal(reason, cmd)
	}
	data, _ := json.Marshal(saveUndo(s.undo.past))
	var saved []savedUndo
	if json.Unmarshal(data, &saved) != nil {
		t.Fatal("saved undo")
	}
	s.undo.past = loadUndo(saved)
	readRun(t, a, wait, "history.undo", uiCommandArgs{})
	if len(s.current().included) != 0 || !reflect.DeepEqual(captureInputs(p), draft) {
		t.Fatal("undo changed inputs")
	}
	readRun(t, a, wait, "history.redo", uiCommandArgs{})
	if !s.current().included[topic] || !reflect.DeepEqual(captureInputs(p), draft) {
		t.Fatal("redo changed inputs")
	}
	if len(s.undo.future) != 0 || len(s.undo.past) != 1 {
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
			if !s.undo.busy || !s.current().included[topic] {
				t.Fatal("undo was not pending")
			}
			args := uiCommandArgs{Mode: mode, Target: topic}
			if mode == "all" {
				args.Target = ""
			}
			args.Page = a.current().current().id
			r := a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(commandArguments(args))))
			r = waitReadLifecycle(t, a, queue, r)
			if r.Status != "completed" {
				t.Fatal(r)
			}
			if mode == "include" { // This is a no-op relative to the restored {A,B}.
				if !s.current().included[main] || !s.current().included[topic] || len(r.Receipts) != 0 {
					t.Fatal("lost canceled Undo prestate")
				}
			} else {
				before := r.Receipts[0].Effects[0].Before.ReferenceScope
				if before.IncludedCount != 2 {
					t.Fatal("receipt used transient undo input", before)
				}
				if mode == "hide" && (!s.current().included[main] || s.current().included[topic] || !s.current().hidden[topic]) {
					t.Fatal("hide")
				}
			}
			undo, _ = a.UICommandResult(undo.RequestID)
			if undo.Status != "canceled" || s.undo.busy || p.historyJob.busy {
				t.Fatal("old undo still owns work", undo)
			}
		})
	}
}

func TestReferenceScopeFailureAndCancelDoNotMoveUndo(t *testing.T) {
	a, _, wait, main, topic := referenceFixture(t)
	s := a.current()
	runScope(t, a, wait, "only", main, nil)
	count := len(s.undo.past)
	git := a.prefs.GitExecutable
	a.prefs.GitExecutable = "/nonexistent/k2m-git"
	r := wait(a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(commandArguments(uiCommandArgs{Page: a.current().current().id, Mode: "only", Target: topic})))))
	if r.Status != "failed" || len(s.undo.past) != count || !s.current().included[topic] {
		t.Fatal(r.Status, "failed input or undo")
	}
	state := referenceScopeState(s)
	if state.Applied == nil || state.Input.Key == state.Applied.Key || state.Error == "" {
		t.Fatal("failed scope hidden", state)
	}
	a.prefs.GitExecutable = git
	runScope(t, a, wait, "all", "", nil)
	queue := fileSelectionQueue(a)
	r = a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	before := cloneFlags(s.undo.past[len(s.undo.past)-1].after.Included)
	readRun(t, a, waitReadQueue(a, queue, t), "page.cancel", uiCommandArgs{})
	r = waitReadLifecycle(t, a, queue, r)
	if r.Status != "canceled" || s.undo.busy || !reflect.DeepEqual(s.current().included, before) {
		t.Fatal("cancel did not restore range", r)
	}
}

func TestReferenceScopeConditionRemovalAndBackgroundSource(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	s := a.current()
	runScope(t, a, wait, "only", main, nil)
	runScope(t, a, wait, "include", topic, nil)
	r := readRun(t, a, wait, "history.condition.remove", uiCommandArgs{Target: "include:" + topic})
	if r.CommandID != "history.condition.remove" || r.Receipts[0].Effects[0].Kind != "history.scope.applied" || s.current().included[topic] {
		t.Fatal(r)
	}
	stateDir := os.Getenv("XGGIT_STATE_DIR")
	b, q, _, otherMain, _ := referenceFixture(t)
	other := b.current()
	a.sessions.Append(other)
	t.Setenv("XGGIT_STATE_DIR", stateDir)
	s.workJob.busy, s.locateJob.busy = true, true
	r = readRun(t, a, wait, "history.scope", uiCommandArgs{Repository: q.repo.Identity(), Page: q.id, Mode: "only", Target: otherMain})
	if a.current() != s || !s.workJob.busy || !s.locateJob.busy || !other.current().included[otherMain] || r.Target.Owner.Worktree != q.repo.Path {
		t.Fatal("background scope stole foreground")
	}
	s.workJob.stop()
	s.locateJob.stop()
	// Restoration must finish before reference scope can replace its query.
	p.restoreDetail = &savedPage{}
	before := a.UIState().Token
	r = a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(commandArguments(uiCommandArgs{Page: a.current().current().id, Mode: "all"}))))
	if r.Status != "rejected" || a.UIState().Token != before {
		t.Fatal("restore rejection mutated state")
	}
	p.restoreDetail = nil
}

func TestReferenceScopeDelayedBackgroundAndRetirement(t *testing.T) {
	for _, mode := range []string{"background", "epoch", "close"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _, _, topic := referenceFixture(t)
			s := a.current()
			other := newPage(p.repo, "other", "compare")
			s.pages.Append(other)
			queue := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("history.scope", string(commandArguments(uiCommandArgs{Page: a.current().current().id, Mode: "only", Target: topic}))))
			if r.Status != "accepted" || len(r.Receipts) != 1 {
				t.Fatal(r)
			}
			readRun(t, a, waitReadQueue(a, queue, t), "page.activate", uiCommandArgs{Page: other.id})
			s.workJob.busy, s.locateJob.busy = true, true
			if mode == "epoch" {
				s.commandEpoch++
			}
			if mode == "close" {
				readRun(t, a, waitReadQueue(a, queue, t), "repo.close", uiCommandArgs{Repository: s.repo.Identity()})
			}
			r = waitReadLifecycle(t, a, queue, r)
			if mode == "background" {
				if r.Status != "completed" || s.current() != other || !s.workJob.busy || !s.locateJob.busy {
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
	readRun(t, a, wait, "history.filter.add", uiCommandArgs{Path: "README.md"})
	count := len(a.commands.order)
	r := readRun(t, a, wait, "history.condition.remove", uiCommandArgs{Target: "all"})
	if r.CommandID != "history.condition.remove" || len(a.commands.order) != count+1 || r.Receipts[0].Effects[0].Kind != "history.scope.applied" || len(s.current().included)+len(s.current().hidden) != 0 || len(p.historyFilters) != 0 || p.query.Text != "" {
		t.Fatal(r)
	}
	if s.undo.past[len(s.undo.past)-1].kind != "filter" {
		t.Fatal("mixed condition undo lost its query ownership")
	}
	readRun(t, a, wait, "history.undo", uiCommandArgs{})
	if !s.current().included[main] || len(p.historyFilters) != 1 || p.query.Text != "Second" {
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
	if !s.undo.busy || s.current().included[main] {
		t.Fatal("pending Undo changed published input")
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("history.condition.remove", `{"target":"all"}`))
	r = waitReadLifecycle(t, a, queue, r)
	if r.Status != "completed" || len(s.current().included)+len(s.current().hidden) != 0 || s.pages.At(0).query.Text != "" {
		t.Fatal(r)
	}
	undo, _ = a.UICommandResult(undo.RequestID)
	if undo.Status != "canceled" || s.undo.busy {
		t.Fatal("old undo survived")
	}
}

func TestReferenceScopeCommandFormOnlySendsApplicableArguments(t *testing.T) {
	a, _, wait, main, _ := referenceFixture(t)
	openTestPanel(t, a, "commands.open", uiCommandArgs{Target: "history.scope"})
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
	a.commands.panel.values["mode"] = "include"
	json.Unmarshal(a.panelCommandArguments(spec.UICommandSpec), &values)
	if values["enabled"] != true {
		t.Fatal("include default differs from API", values)
	}
	a.commands.panel.values["mode"] = "all"
	a.commands.panel.values["target"] = "unsubmitted target"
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
	if b.commands.panel.values["target"] != "unsubmitted target" || b.commands.panel.values["mode"] != "all" || len(b.commands.order) != 0 {
		t.Fatal("dormant draft lost or executed")
	}
}

func TestRemoveLastBranchChipRestoresEntireGitHistoryAndLaneColor(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	readRun(t, a, wait, "history.condition.remove", uiCommandArgs{Target: "all"})
	runScope(t, a, wait, "only", topic, nil)
	ui.NewTester(func(c *ui.Context) {
		f := a.projectHistory(c, a.current(), p)
		found := false
		for _, chip := range f.model.Values().Conditions {
			if chip.Tooltip != topic {
				continue
			}
			found = true
			var oid string
			for _, ref := range a.current().refs {
				if ref.Name == topic {
					oid = ref.OID
				}
			}
			i, ok := historyProjection(p).index.Lookup(oid)
			if !ok || chip.LaneColor.A == 0 || f.model.Row(i).Color != chip.LaneColor {
				t.Fatal("chip lost graph color")
			}
		}
		if !found {
			t.Fatal("branch chip missing")
		}
	}, 900, 650)
	readRun(t, a, wait, "history.condition.remove", uiCommandArgs{Target: "include:" + topic})
	if p.referenceMode != "all" || len(historyConditions(a.current(), p)) != 0 || len(p.commits) == 0 {
		t.Fatal("last removal did not clear scope")
	}
	found := false
	for _, co := range p.commits {
		if co.OID == p.repo.Head {
			found = true
		}
	}
	if !found {
		t.Fatal("restored list omitted the other branch tip", main)
	}
}
