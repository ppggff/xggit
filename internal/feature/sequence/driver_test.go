package sequence

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/workspacesnapshot"
)

// probeCoordinator retains no command handles. A test chooses the exact
// moment a pending leaf settles and the queued owner callback is delivered.
type probeCoordinator struct {
	closing, missing, waiting bool
	reject                    string
	failFrame                 int
	frames                    []Invocation
	closed                    []FrameResult
	done                      []Completion
	posts                     []func()
	steps                     []Leaf
	commits                   []cmdkernel.StateToken
	result                    cmdexec.Result
	canceled                  int
}

func (h *probeCoordinator) Closing() bool { return h.closing }
func (h *probeCoordinator) OpenFrame(r cmdexec.Result, v Invocation) (string, error) {
	h.frames = append(h.frames, v)
	if h.failFrame == len(h.frames) {
		return "", fmt.Errorf("no frame")
	}
	return "record-" + r.RequestID, nil
}
func (h *probeCoordinator) Observe() Observation {
	return Observation{Version: 1, RequestID: fmt.Sprintf("child-%d", len(h.frames))}
}
func (h *probeCoordinator) Invoke(leaf Leaf) cmdexec.Result {
	h.steps = append(h.steps, leaf)
	h.result = cmdexec.Result{RequestID: fmt.Sprintf("call-%d", len(h.steps)), RootRequestID: leaf.Root, ParentRequestID: leaf.Parent, StepID: leaf.ID, CommandID: leaf.Command, Status: "completed"}
	if h.waiting {
		h.result.Status = "accepted"
	}
	if h.reject != "" {
		h.result.Status = h.reject
		h.result.Error = &cmdkernel.Error{Code: "error", Message: "refused"}
	}
	return h.result
}
func (h *probeCoordinator) Await(request string) (bool, bool) {
	return !h.missing && request == h.result.RequestID, h.waiting
}
func (h *probeCoordinator) Result() (cmdexec.Result, Published, bool) {
	values, owner := feature.FileExports().Outputs(h.result)
	return h.result, Published{Outputs: values, Origin: Origin{Owner: owner}}, !h.waiting
}
func (h *probeCoordinator) CancelChild(cause, message string) cmdexec.Result {
	h.canceled++
	h.result.Status = "canceled"
	h.result.Error = &cmdkernel.Error{Code: cause, Message: message}
	return h.result
}
func (h *probeCoordinator) Committed(v cmdkernel.StateToken) { h.commits = append(h.commits, v) }
func (h *probeCoordinator) CloseFrame(v FrameResult)         { h.closed = append(h.closed, v) }
func (h *probeCoordinator) Post(fn func())                   { h.posts = append(h.posts, fn) }
func (h *probeCoordinator) Complete(info Completion)         { h.done = append(h.done, info) }

func driverAdmission() Admission {
	step := func(id, cmd string) commandschema.Step {
		return commandschema.Step{ID: id, Command: cmd, Version: 1, Arguments: json.RawMessage("{}")}
	}
	def := func(id string, steps ...commandschema.Step) *commandschema.Definition {
		return &commandschema.Definition{ID: id, Name: id, Version: 1, Revision: 4, Kind: "composite", Steps: steps}
	}
	child := def("user.child", step("s", "extension.call"))
	root := def("user.root", step("a", child.ID), step("b", "extension.call"))
	defs := map[string]*commandschema.Definition{child.ID: child, root.ID: root}
	return Admission{Capacity: 10, Registry: func() commandschema.Registry {
		return commandschema.Registry{
			Exists: func(id string) bool { return id == "extension.call" },
			Lookup: func(id string) (commandschema.Spec, bool) {
				return commandschema.Spec{Version: 1, Reversible: true}, id == "extension.call"
			},
		}
	}, Lookup: func(id string) *commandschema.Definition { return defs[id] }}
}
func nested(t *testing.T) Prepared {
	t.Helper()
	p, err := driverAdmission().Prepare("user.root", nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func beginDriver(t *testing.T, h *probeCoordinator, p Prepared) *Driver {
	t.Helper()
	d, err := p.NewDriver("root", "shortcut", false, 0)
	if err != nil {
		t.Fatal(err)
	}
	req := cmdexec.Result{RequestID: "root", CommandID: p.ID(), RootRequestID: "root", Status: "accepted"}
	if err = d.Start(h, p, req); err != nil {
		t.Fatal(err)
	}
	return d
}
func TestDriverAdmissionAndRetainedScope(t *testing.T) {
	a := driverAdmission()
	tr := func(s string) string { return "text:" + s }
	issue := func(s string) string { return "issue:" + s }
	if a.Disabled("user.root", tr, issue) != "" || !strings.HasPrefix(a.Disabled("missing", tr, issue), "issue:") {
		t.Fatal("availability")
	}
	if _, err := a.Prepare("missing", nil); err == nil || err.Code != "unavailable" {
		t.Fatal(err)
	}
	if _, err := a.Prepare("user.root", []byte("[]")); err == nil || err.Code != "invalid_arguments" {
		t.Fatal(err)
	}
	p := nested(t)
	if p.Grouped() {
		t.Fatal("unexpected group")
	}
	a.Lookup("user.root").Undo = "group"
	grouped, err := a.Prepare("user.root", nil)
	if err != nil || !grouped.Grouped() {
		t.Fatal("reversible plan", err)
	}
	a.Closing = true
	if !strings.HasPrefix(a.Disabled("user.root", tr, issue), "text:") {
		t.Fatal("closing")
	}
	if _, err := a.Prepare("user.root", nil); err == nil || err.Code != "unavailable" {
		t.Fatal(err)
	}
	a.Closing = false
	a.Live = LiveLimit
	if a.Disabled("user.root", tr, issue) == "" {
		t.Fatal("limit")
	}
	if _, err := p.NewDriver("id", "button", false, LiveLimit); err == nil {
		t.Fatal("late limit check")
	}
	d, _ := p.NewDriver("root", "button", false, 0)
	h := &probeCoordinator{failFrame: 1}
	if err := d.Start(h, p, cmdexec.Result{RequestID: "other"}); err == nil {
		t.Fatal("wrong request")
	}
	if err := d.Start(h, p, cmdexec.Result{RequestID: "root"}); err == nil {
		t.Fatal("missing barrier")
	}
}
func checkRootSnapshot(t *testing.T, h *probeCoordinator, d *Driver) {
	t.Helper()
	r := d.Snapshot()
	if r.Finished.IsZero() || len(h.closed) == 0 {
		t.Fatal("no terminal root", r.Status)
	}
	root := h.closed[len(h.closed)-1]
	if root.RequestID != r.RequestID || root.Status != r.Status || !reflect.DeepEqual(root.Summary, r) {
		t.Errorf("frame and history disagree for %s, %s", r.RequestID, r.Status)
	}
}

func TestNestedDriverWaitsForPublicationAndReleasesFrames(t *testing.T) {
	h := &probeCoordinator{waiting: true}
	d := beginDriver(t, h, nested(t))
	d.Drive(h)
	d.Drive(h)
	if d.Stopped() || d.Released() || len(h.steps) != 1 || len(h.frames) != 2 || h.frames[0].Source != "shortcut" || h.frames[1].Source != "composite" || h.steps[0].Parent != "child-1" {
		t.Fatal(h)
	}
	token := cmdkernel.StateToken{Run: "a", Revision: 5}
	receipt := cmdkernel.Receipt{CommittedToken: token, Effects: []cmdkernel.Effect{{Kind: "page.created", After: cmdkernel.Target{Path: "file"}}}}
	if !d.Capture(h, receipt, h.result) || len(h.commits) != 1 || h.commits[0] != token {
		t.Fatal(h.commits)
	}
	live := ReportLive(State{}, map[string]*Driver{"root": d}, func(v *Driver) *Driver { return v })
	if live.Live != 1 || !live.Runs[0].HasEffects || !live.Runs[0].Steps[0].Effect || !live.Runs[0].Steps[1].Effect {
		t.Fatal(live)
	}
	live.Runs[0].Steps[1].Status = "tamper"
	if d.Snapshot().Steps[1].Status != "accepted" {
		t.Fatal("snapshot aliases live run")
	}
	h.result.Receipts = []cmdkernel.Receipt{receipt}
	h.result.CommittedToken = &token
	h.result.Status = "completed"
	h.waiting = false
	d.Schedule(h)
	d.Schedule(h)
	if len(h.posts) != 1 {
		t.Fatal("duplicate callback")
	}
	h.posts[0]()
	if !d.Released() || len(h.done) != 1 || !h.done[0].Seal || len(h.steps) != 2 || len(h.closed) != 2 || len(h.commits) != 2 {
		t.Fatal(h, d.Snapshot())
	}
	if child := h.closed[0]; child.Summary.Total != 1 || child.Summary.Completed != 1 || child.Summary.RequestID != "child-1" || len(child.Summary.Steps) != 1 || child.Summary.Steps[0].Outputs["path"] != "file" {
		t.Fatal(child)
	}
	if root := h.closed[1]; root.Status != "completed" || root.TaskStatus != "ok" || root.Summary.Completed != 2 || root.Summary.Steps[0].Outputs["requestId"] != "child-1" {
		t.Fatal(root)
	}
	checkRootSnapshot(t, h, d)
	saved := State{}.WithFinished(d)
	h.closed[1].Summary.Steps[1].Outputs["path"] = "root mutation"
	if d.Snapshot().Steps[1].Outputs["path"] != "file" {
		t.Fatal("terminal root lent its own result to the caller")
	}
	h.closed[0].Summary.Steps[0].Outputs["path"] = "wrong"
	if old, ok := saved.Result("root"); !ok || old.Steps[1].Outputs["path"] != "file" {
		t.Fatal(old)
	}
	if d.Capture(h, receipt, h.result) {
		t.Fatal("late effect")
	}
	d.Stop(h, "failed", nil)
	if len(h.done) != 1 {
		t.Fatal("finished twice")
	}
}
func TestNestedDestinationIsDetachedFromChildAndSavedHistory(t *testing.T) {
	for _, page := range []string{"", "opened"} {
		h := &probeCoordinator{}
		d := beginDriver(t, h, nested(t))
		parent := d.stack[0]
		if !d.advance(h, parent) || len(d.stack) != 2 {
			t.Fatal("nested definition missing")
		}
		child := d.stack[1]
		// A child without output still has a request identity. The parent
		// may only carry a page explicitly reported by its final step.
		last := Step{StepID: "s", Status: "completed"}
		if page != "" {
			target := cmdkernel.Target{Owner: cmdkernel.Owner{RepoIdentity: "repo", PageID: page}}
			receipt := cmdkernel.Receipt{Effects: []cmdkernel.Effect{{Kind: "page.activated", After: target}}}
			last.Outputs, _ = feature.FileExports().Outputs(cmdexec.Result{Receipts: []cmdkernel.Receipt{receipt}})
		}
		child.results[last.StepID] = last
		if !d.pop(h, child) {
			t.Fatal("expected a parent continuation")
		}
		got := parent.results["a"].Outputs
		if page != "" {
			last.Outputs["page"] = "replaced"
		}
		if got["requestId"] != child.requestID || got["page"] != page {
			t.Fatal(got)
		}
		// Interruption keeps committed outputs but never replays the child.
		d.Stop(h, "interrupted", &cmdkernel.Error{Code: "closed"})
		runs := []Run{d.Snapshot()}
		var stored workspacesnapshot.AppSavedPanels
		EncodeSequenceProgress(&runs, &stored)
		runs[0].Steps[0].Outputs["page"] = "late"
		var restored []Run
		DecodeSequenceProgress(&stored, &restored)
		stored.CommandSequences[0].Steps[0].Outputs["page"] = "later"
		if restored[0].Steps[0].Outputs["page"] != page || restored[0].Status != "interrupted" || restored[0].Error.Code != "closed" || len(h.steps) != 0 {
			t.Fatal(restored)
		}
	}
}

func TestCanceledBarrierAndStaleWakeCannotReplayAStep(t *testing.T) {
	h := &probeCoordinator{waiting: true}
	d := beginDriver(t, h, nested(t))
	d.Drive(h)
	receipt := cmdkernel.Receipt{Effects: []cmdkernel.Effect{{Kind: "page.created"}}}
	h.result.Receipts = []cmdkernel.Receipt{receipt}
	d.Capture(h, receipt, h.result)
	d.Schedule(h)
	d.Stop(h, "canceled", nil)
	checkRootSnapshot(t, h, d)
	if !d.Released() || h.canceled != 1 || d.Snapshot().Status != "partial" || len(h.closed) != 2 || h.closed[0].Summary.Cause != "canceled" || !h.closed[1].Summary.HasEffects {
		t.Fatal(h, d.Snapshot())
	}
	h.posts[0]()
	d.Drive(h)
	d.Schedule(h)
	if len(h.posts) != 1 || len(h.steps) != 1 || len(h.done) != 1 {
		t.Fatal("replayed", h)
	}
}
func TestDriverReportsTheOriginalFailure(t *testing.T) {
	for _, tc := range []struct {
		name         string
		host         probeCoordinator
		status, code string
	}{
		{"rejected", probeCoordinator{reject: "rejected"}, "failed", "error"},
		{"failed", probeCoordinator{reject: "failed"}, "failed", "error"},
		{"canceled", probeCoordinator{reject: "canceled"}, "canceled", "error"},
		{"closing", probeCoordinator{closing: true}, "interrupted", "app_closed"},
		{"missing", probeCoordinator{missing: true}, "failed", "execution_missing"},
		{"barrier", probeCoordinator{failFrame: 2}, "failed", "execution_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &tc.host
			d := beginDriver(t, h, nested(t))
			d.Drive(h)
			checkRootSnapshot(t, h, d)
			if got := d.Snapshot(); !d.Released() || got.Status != tc.status || got.Error == nil || got.Error.Code != tc.code || len(h.done) != 1 || h.done[0].Seal == tc.host.closing {
				t.Fatal(got, h.done)
			}
		})
	}
}
func TestInverseDriverUsesOnlyActualStackMovement(t *testing.T) {
	for _, redo := range []bool{true, false} {
		p := InverseSteps("user.group", "steps", 9, 1, redo)
		h := &probeCoordinator{waiting: true}
		d := beginDriver(t, h, p)
		d.Drive(h)
		mode := "undo"
		if redo {
			mode = "redo"
		}
		if d.Snapshot().Mode != mode || h.steps[0].Command != "history."+mode || h.steps[0].ID != "inverse-1" || h.frames[0].Prefix == "" {
			t.Fatal(h)
		}
		d.Capture(h, cmdkernel.Receipt{Effects: []cmdkernel.Effect{{Kind: "body.failed"}}}, h.result)
		if d.Snapshot().HasEffects || len(h.commits) != 0 {
			t.Fatal("read receipt moved stack")
		}
		receipt := cmdkernel.Receipt{Effects: []cmdkernel.Effect{{Kind: mode + ".applied"}}}
		d.Capture(h, receipt, h.result)
		h.result.Receipts = []cmdkernel.Receipt{receipt}
		h.result.Status = "completed"
		h.waiting = false
		d.Drive(h)
		if !d.Snapshot().HasEffects || !d.Released() || len(h.commits) != 1 {
			t.Fatal("no inverse publication")
		}
	}
}

func TestNestedArgumentFailuresNeverDispatchALeaf(t *testing.T) {
	for _, raw := range []string{"[", `{"unknown":true}`} {
		p := nested(t)
		p.root.Steps[0].Arguments = json.RawMessage(raw)
		h := &probeCoordinator{}
		d := beginDriver(t, h, p)
		d.Drive(h)
		v := d.Snapshot()
		if !d.Released() || len(h.steps) != 0 || v.Status != "failed" || v.Error == nil || v.Error.Code != "invalid_arguments" || len(v.Steps) != 1 || v.Steps[0].Status != "rejected" {
			t.Fatal(raw, v)
		}
	}
}

func TestChildReportIncludesOnlyItsOwnSubtree(t *testing.T) {
	a := driverAdmission()
	grandchild := commandschema.Clone(a.Lookup("user.child"))
	grandchild.ID = "user.grandchild"
	grandchild.Name = grandchild.ID
	grandchild.Revision = 8
	a.Lookup("user.child").Steps[0].Command = grandchild.ID
	previous := a.Lookup
	a.Lookup = func(id string) *commandschema.Definition {
		if id == grandchild.ID {
			return grandchild
		}
		return previous(id)
	}
	p, err := a.Prepare("user.root", nil)
	if err != nil {
		t.Fatal(err)
	}
	h := &probeCoordinator{}
	d := beginDriver(t, h, p)
	d.Drive(h)
	if len(h.closed) != 3 || h.closed[1].Summary.Definitions[grandchild.ID] != 8 || len(h.closed[1].Summary.Steps) != 2 || h.closed[1].Summary.Total != 1 || h.closed[1].Summary.Completed != 1 {
		t.Fatal(h.closed)
	}
	h.closed[2].Summary.Definitions[grandchild.ID] = 0
	if h.closed[1].Summary.Definitions[grandchild.ID] != 8 || d.Snapshot().Definitions[grandchild.ID] != 8 {
		t.Fatal("history alias")
	}
}

// Check the child summary at the reporting boundary, independently of the
// root's later terminal explanation. The child carries the original error.
func TestNestedFailureSummaryBeforeParentHasACause(t *testing.T) {
	h := &probeCoordinator{waiting: true}
	d := beginDriver(t, h, nested(t))
	d.Drive(h)
	if len(d.stack) != 2 || d.view.Cause != "" {
		t.Fatal("need an active child")
	}
	observer := &probeCoordinator{}
	reason := &cmdkernel.Error{Code: "invalid_target", Message: "source retired"}
	d.finishFrame(observer, d.stack[1], "failed", reason)
	reason.Message = "changed later"
	view := observer.closed[0].Summary
	if view.Status != "failed" || view.Cause != "failed" || view.Error.Message != "source retired" || view.DefinitionID != "user.child" || d.view.Cause != "" {
		t.Fatal("lost child-only failure", view)
	}
	d.Stop(h, "canceled", nil)
}
