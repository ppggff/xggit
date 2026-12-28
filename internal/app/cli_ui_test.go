package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature/cli"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/sourceread"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func cliUIFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result, automation.Request, automation.Request) {
	t.Helper()
	a, p, wait := collaborationFixture(t)
	repo := a.collaborationSpace(a.current())
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "create", Title: "View QA"})
	id, key := a.collaboration.local.Client(), a.collaboration.local.Secret()
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "scope", Target: id, Status: "selected", Body: repo, Source: "collaborate", ExpectedRevision: 1})
	instance, err := a.cliInstance()
	if err != nil {
		t.Fatal(err)
	}
	req := automation.Request{Protocol: automation.CLIProtocol, Instance: instance, Run: a.commandRun(), Grant: key}
	newAuthor := func(ch string) automation.Request {
		r := req
		r.Author = strings.Repeat(ch, 64)
		if _, err := a.collaboration.store.RegisterCLIAuthor(key, collaboration.Hash(r.Author), "View QA "+ch); err != nil {
			t.Fatal(err)
		}
		return r
	}
	a.prefs.AutomationEnabled, a.prefs.AutomationContentRead = true, true
	return a, p, wait, newAuthor("a"), newAuthor("b")
}

func cliUICall(t *testing.T, a *App, req automation.Request, method string, args automation.UIRequest, code string) json.RawMessage {
	t.Helper()
	req.Method = "cli.ui." + method
	v := a.executeCLIUI(req, args)
	if (v.Error == nil && code != "") || (v.Error != nil && v.Error.Code != code) {
		t.Fatalf("%s: response %v %s want %q", method, v.Error, v.Data, code)
	}
	return v.Data
}

func cliUIViewFor(t *testing.T, a *App, r automation.Request) cliUIView {
	t.Helper()
	var v cliUIView
	if err := json.Unmarshal(cliUICall(t, a, r, "state", automation.UIRequest{Include: []string{"targets", "jobs", "focus"}}, ""), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func cliTestLineRef(t *testing.T, a *App, instance string, anchor collaboration.Anchor) string {
	t.Helper()
	repo := a.collaborationSpace(a.current())
	b, err := a.cliSources().Default(repo)
	if err != nil {
		t.Fatal(err)
	}
	return a.automation.references.Remember(instance, repo, b,
		&sourceread.Reference{Anchor: anchor, Target: cli.AnchorTarget(anchor)})
}

func TestCLIUIReportsDisplayedCommitWhileReplacementReads(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	commits, err := p.repo.History(t.Context(), gitread.Query{Tips: []string{p.repo.Head}})
	if err != nil || len(commits) < 2 {
		t.Fatal("could not load fixture commits", err)
	}
	p.timeline = p.timeline.WithCommits(commits).WithGraph(graph.Build(commits, nil))
	before := cliUIViewFor(t, a, req)
	target := commits[1].OID
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{target}})
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	pending := cliUIViewFor(t, a, req)
	if pending.Readiness != "loading" || pending.Selected == nil || pending.Selected.Commit != target ||
		pending.Selected.Path != "" || !reflect.DeepEqual(before.Displayed, pending.Displayed) || len(pending.Targets) != 0 {
		t.Fatal("CLI mixed the requested and displayed commits", pending)
	}
	if done := wait(r); done.Status != "completed" {
		t.Fatal(done)
	}
	ready := cliUIViewFor(t, a, req)
	if ready.Readiness != "ready" || ready.Displayed == nil || ready.Displayed.Commit != target {
		t.Fatal("CLI did not report the completed replacement", ready)
	}
}

func TestCLIUIReadsLoadingAndShowsWithoutStealingForeground(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	s := a.current()
	before := cliUIViewFor(t, a, req)
	r := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Path: "other.txt"}))))
	if r.Status != "accepted" {
		t.Fatal(r.Error, r.Status)
	}
	pending := cliUIViewFor(t, a, req)
	if pending.Readiness != "loading" || pending.Selected == nil || pending.Selected.Path != "other.txt" ||
		!reflect.DeepEqual(before.Displayed, pending.Displayed) || pending.View == before.View || len(pending.Targets) != 0 {
		t.Fatalf("requested and displayed file were conflated: %+v %+v", before, pending)
	}
	if done := wait(r); done.Status != "completed" {
		t.Fatal(done)
	}
	span, err := collaborationLineAnchor(p, "old", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	fixed := span
	fixed.OID, fixed.Old, fixed.New, fixed.Side = p.repo.Head, p.repo.Head, p.repo.Head, "new"
	gitText, err := p.repo.Blob(t.Context(), fixed.OID, fixed.Path, 4096)
	if err != nil {
		t.Fatal(err)
	}
	fixed.Context = cli.LineHash(string(gitText), 1, 1)
	ref := cliTestLineRef(t, a, req.Instance, fixed)
	ready := cliUIViewFor(t, a, req)
	cliUICall(t, a, req, "show", automation.UIRequest{Target: ref, View: before.View}, "view_changed")
	operation := cli.OperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: ref, View: ready.View}, ""))
	cliUICall(t, a, req, "show", automation.UIRequest{Target: ref, View: ready.View}, "view_changed")
	oldResult, ok := a.UICommandResult(operation)
	if !ok || oldResult.Status != "accepted" {
		t.Fatalf("missing async admission: %+v", oldResult)
	}
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := s.current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	if todo == p || s.current() != p {
		t.Fatal("fixture switch failed")
	}
	_ = wait(oldResult)
	var outcome cli.ShowProjection
	_ = json.Unmarshal(cliUICall(t, a, req, "result", automation.UIRequest{Operation: operation}, ""), &outcome)
	if outcome.Status == "arrived" || s.current() != p {
		t.Fatalf("late result reclaimed foreground: %+v", outcome)
	}
	operation = cli.OperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: ref, View: cliUIViewFor(t, a, req).View}, ""))
	admitted, ok := a.UICommandResult(operation)
	if !ok {
		t.Fatal("missing operation")
	}
	_ = wait(admitted)
	_ = json.Unmarshal(cliUICall(t, a, req, "result", automation.UIRequest{Operation: operation}, ""), &outcome)
	if outcome.Status != "arrived" || s.current() == p || s.current().SourcePath() != fixed.Path || s.current().SourceRevision() != fixed.OID {
		t.Fatalf("fixed source did not arrive: %+v %+v", outcome, admitted)
	}
}

func TestCLIUIAuthorsMarkSameDiffAndClearIndependently(t *testing.T) {
	a, p, wait, first, second := cliUIFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := collaborationLineAnchor(p, "new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	ref := cliTestLineRef(t, a, first.Instance, anchor)
	view := cliUIViewFor(t, a, first)
	tt := ui.NewTester(a.view, 1120, 700)
	tt.Frame()
	set := func(req automation.Request, label string) cli.MarkGroup {
		t.Helper()
		var v struct{ Group cli.MarkGroup }
		r := automation.UIRequest{View: view.View, Items: []automation.UIMarkItem{{At: ref, Label: label}}}
		if err := json.Unmarshal(cliUICall(t, a, req, "mark.set", r, ""), &v); err != nil {
			t.Fatal(err)
		}
		return v.Group
	}
	one, two := set(first, "First"), set(second, "Second")
	if one.Number <= two.Actor.PublicNumber || one.Number >= one.Items[0].Number ||
		one.Items[0].Number >= two.Number || two.Number >= two.Items[0].Number || one.Actor.ID == two.Actor.ID {
		t.Fatal(one, two)
	}
	tt.Frame()
	check := func(req automation.Request, group cli.MarkGroup, code string) cli.MarkGroup {
		t.Helper()
		var v struct{ Group cli.MarkGroup }
		raw := cliUICall(t, a, req, "mark.get", automation.UIRequest{Group: group.Number}, code)
		if code == "" && json.Unmarshal(raw, &v) != nil {
			t.Fatal(string(raw))
		}
		return v.Group
	}
	if mark := check(first, one, ""); len(mark.Items) != 1 || mark.Items[0].Visibility != "visible" {
		t.Fatalf("expected painted Diff range: %+v", mark)
	}
	check(first, two, "not_found")
	cliUICall(t, a, first, "mark.clear", automation.UIRequest{Group: one.Number, Revision: one.Revision + 1}, "revision_conflict")
	cliUICall(t, a, first, "mark.clear", automation.UIRequest{Group: one.Number, Revision: one.Revision}, "")
	check(first, one, "not_found")
	check(second, two, "")
	current := cliUIViewFor(t, a, second)
	res := a.ExecuteUICommand(a.pageCommandRequest("ui.mark.clear", string(cmdexec.EncodeArgs(actionExample{Page: p.ID(), Target: fmt.Sprint(two.Number), Revision: fmt.Sprint(two.Revision), ProjectionToken: current.View}))))
	if res.Status != "completed" {
		t.Fatal(res.Error, res.Status)
	}
	check(second, two, "not_found")
}

func TestCLIUISourceAndDiffSelectionCoordinates(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	selected := filebodyview.Reading{Diff: stdreader.DiffReadingState{HasSelection: true, Selected: editor.DiffLineRange{Side: editor.DiffOld, Start: 0, End: 0}}}
	spans := p.cliReading().Selections(selected)
	if len(spans) != 1 || spans[0].Side != "old" || spans[0].Start != 1 || spans[0].End != 1 {
		t.Fatal(spans)
	}
	r, where, ok := cliSelectionReference(p, spans[0])
	if !ok || where.Version == "" || !r.Target.PinLine || r.Anchor.Kind != "line" {
		t.Fatal(r, where, ok)
	}
	// Exercise the actual component report. One document can expose several
	// selections, including the same line number on opposite sides of a diff.
	repo := a.collaborationSpace(a.current())
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginWorkspaceFrame()
		defer a.endWorkspaceFrame(c)
		a.fileView(c, a.current(), p)
	}, 850, 500)
	selectRef := func(side editor.DiffSide, start, end int) string {
		t.Helper()
		restoreBodyDiffFixture(p, stdreader.DiffReadingState{HasSelection: true, Selected: editor.DiffLineRange{Side: side, Start: start, End: end}})
		settleKeyboard(tt)
		values := a.cliUISelection(req.Instance, repo, p)
		state := cliUIViewFor(t, a, req)
		if !reflect.DeepEqual(state.Selection, values) || len(state.Selection) == 0 || len(state.Targets) == 0 || state.Targets[len(state.Targets)-1] != values[len(values)-1] {
			t.Fatalf("CLI returned different selection or target: %v, %v", state.Selection, values)
		}
		if len(values) != 1 {
			t.Fatalf("selection %v at %d..%d: %v", side, start, end, values)
		}
		v := values[0]
		name := "new"
		if side == editor.DiffOld {
			name = "old"
		}
		if v.Side != name || v.Start != start+1 || v.End != end+1 || v.Ref == "" {
			t.Fatalf("wrong selection %v", v)
		}
		stored, err := a.automation.references.Reference(v.Ref)
		if err != nil || stored.SelectionTarget != v || stored.Reference.Anchor.Side != name || stored.Reference.Anchor.Line != v.Start || stored.Reference.Anchor.EndLine != v.End {
			t.Errorf("reference for %s %d..%d resolves to %s %d..%d: %v", v.Side, v.Start, v.End, stored.SelectionTarget.Side, stored.SelectionTarget.Start, stored.SelectionTarget.End, err)
		}
		return v.Ref
	}
	left := selectRef(editor.DiffOld, 0, 0)
	right := selectRef(editor.DiffNew, 0, 0)
	if left == right || selectRef(editor.DiffOld, 0, 0) != left {
		t.Error("different sides share a reference or a stable selection changed")
	}
	// Submit both addresses in one stable mark command. A reader may use a
	// previous reference while the selection is now on the opposite side.
	view := cliUIViewFor(t, a, req)
	var marks struct{ Group cli.MarkGroup }
	raw := cliUICall(t, a, req, "mark.set", automation.UIRequest{View: view.View, Items: []automation.UIMarkItem{{At: left, Label: "before"}, {At: right, Label: "after"}}}, "")
	if err := json.Unmarshal(raw, &marks); err != nil || len(marks.Group.Items) != 2 || marks.Group.Items[0].Target.Side != "old" || marks.Group.Items[1].Target.Side != "new" {
		t.Fatal("CLI marks did not preserve both sides", marks.Group, err)
	}
	cliUICall(t, a, req, "mark.clear", automation.UIRequest{Group: marks.Group.Number, Revision: marks.Group.Revision}, "")
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	first := selectRef(editor.DiffNew, 0, 0)
	last := selectRef(editor.DiffNew, 2, 2)
	both := selectRef(editor.DiffNew, 0, 2)
	if first == right || first == last || first == both || last == both || selectRef(editor.DiffNew, 0, 0) != first {
		t.Error("different documents or line ranges share a reference")
	}
}

func TestCLIUIActionsRespectAuthorAndModal(t *testing.T) {
	a, _, _, req, _ := cliUIFixture(t)
	actions := func(r automation.Request) cliUIView {
		var v cliUIView
		if err := json.Unmarshal(cliUICall(t, a, r, "state", automation.UIRequest{Include: []string{"actions", "targets"}}, ""), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	guest := req
	guest.Author = ""
	v := actions(guest)
	if v.Actions["ui.show"] != "collaboration_access_required" || v.Actions["ui.mark.set"] != "author_required" {
		t.Fatal(v.Actions)
	}
	cliUICall(t, a, guest, "show", automation.UIRequest{Target: "1", View: v.View}, "permission_denied")
	if len(v.Targets) == 0 {
		t.Fatal("missing test mark region")
	}
	cliUICall(t, a, guest, "mark.set", automation.UIRequest{View: v.View, Items: []automation.UIMarkItem{{At: v.Targets[0].Ref}}}, "permission_denied")
	v = actions(req)
	if v.Actions["ui.show"] != "available" || v.Actions["ui.mark.set"] != "available" {
		t.Fatal(v.Actions)
	}
	a.current().unavailable = savedPlaceholder(savedSession{})
	v = actions(req)
	if v.Actions["ui.mark.set"] != "view_not_ready" || v.Readiness != "unavailable" {
		t.Fatal(v.Actions, v.Readiness)
	}
	a.current().unavailable = unavailableSession{}
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	v = actions(req)
	if v.Actions["ui.show"] != "view_not_ready" || v.Actions["ui.mark.set"] != "view_not_ready" {
		t.Fatal(v.Actions)
	}
	cliUICall(t, a, req, "show", automation.UIRequest{Target: "1", View: v.View}, "view_not_ready")
}
