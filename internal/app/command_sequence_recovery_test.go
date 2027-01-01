package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
)

// Closing checkpoints before stopping live commands so a failed save can keep
// the window open. The checkpoint must describe published effects, including
// the filter before an inverse read that has not committed yet.
func TestSequencePartialUndoCheckpointBeforeExitKeepsPublishedFilter(t *testing.T) {
	a, p, _ := definitionFixture(t)
	a.loadWorkspace()
	defer a.resume.store.Close()
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"checkpoint","undo":"group","steps":[{"command":"history.filter.add","arguments":{"path":"other.txt"}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}}]}`, p.CommitID()))
	if r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))); r.Status != "completed" {
		t.Fatal(r)
	}
	before := pageSnapshot(p)
	undo := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	defer a.cancelUICommands()
	if undo.Status != "accepted" || s.undo.Len(false) != 1 || s.undo.Len(true) != 1 {
		t.Fatal("did not reach partial inverse read", undo)
	}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	page := saved.Sessions[0].Pages[0]
	if !reflect.DeepEqual(page.Inputs, before.Inputs) || !reflect.DeepEqual(page.Query, before.Query) {
		t.Fatalf("checkpoint saved unpublished inverse filter: before=%+v saved=%+v", before.Inputs, page.Inputs)
	}
}

func TestSequenceInverseCheckpointKeepsLaterDraftAndUnpublishedFields(t *testing.T) {
	for _, redo := range []bool{false, true} {
		t.Run(fmt.Sprint(redo), func(t *testing.T) {
			a, p, _ := definitionFixture(t)
			a.loadWorkspace()
			defer a.resume.store.Close()
			s := a.current()
			q := make(chan func(), 100)
			a.uiPost = func(fn func()) { q <- fn }
			id := saveSequence(t, a, fmt.Sprintf(`{"name":"later draft","undo":"group","steps":[{"command":"history.filter.add","arguments":{"path":"other.txt"}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}}]}`, p.CommitID()))
			drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
			command := "history.undo"
			if redo {
				drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(command, `{}`)))
				command = "history.redo"
			}
			before := pageSnapshot(p)
			pending := a.ExecuteUICommand(a.pageCommandRequest(command, `{}`))
			defer a.cancelUICommands()
			if pending.Status != "accepted" {
				t.Fatal(pending)
			}
			p.files, p.timeline = p.files.WithOptions(p.files.Options().WithFilter("later file filter")), p.timeline.WithDraft(p.timeline.Draft().WithText("later unsubmitted draft"))
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithFilter(gitread.HistoryFilter{Path: "later condition"}))
			live := *captureInputs(p)
			raw, err := a.workspaceSnapshot()
			if err != nil {
				t.Fatal(err)
			}
			var saved workspaceState
			if err = json.Unmarshal(raw, &saved); err != nil {
				t.Fatal(err)
			}
			page := saved.Sessions[0].Pages[0]
			if page.Inputs.Text != live.Text || page.Inputs.FileFilter != live.FileFilter || page.Inputs.FilterDraft != live.FilterDraft || !reflect.DeepEqual(page.Inputs.Filters, before.Inputs.Filters) || !reflect.DeepEqual(page.Query, before.Query) {
				t.Fatal("later draft discarded or unpublished filter saved", page.Inputs, before.Inputs)
			}
			if !reflect.DeepEqual(live, *captureInputs(p)) || !s.undoRun.progress.Busy() {
				t.Fatal("checkpoint mutated live replay")
			}
		})
	}
}

func TestSequenceScopeInverseCheckpointKeepsPublishedFlags(t *testing.T) {
	a, p, _ := definitionFixture(t)
	a.loadWorkspace()
	defer a.resume.store.Close()
	s := a.current()
	refs, err := p.repo.Refs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s.refs = refs
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"scope checkpoint","undo":"group","steps":[{"command":"history.scope","arguments":{"mode":"only","target":%q}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}}]}`, "refs/heads/"+s.repo.Branch, p.CommitID()))
	r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	if r.Status != "completed" {
		t.Fatal(r)
	}
	before := history.ActiveFlags(s.current().timeline.Included())
	undo := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	defer a.cancelUICommands()
	if undo.Status != "accepted" || !reflect.DeepEqual(s.current().timeline.Included(), before) {
		t.Fatal("scope inverse changed published flags", undo)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("keep scope draft"))
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Sessions[0].Pages[0].Included, before) || saved.Sessions[0].Pages[0].Inputs.Text != p.timeline.Draft().Text() || !reflect.DeepEqual(s.current().timeline.Included(), before) {
		t.Fatal("scope checkpoint saved candidate flags or changed draft")
	}
}

func TestActivityPanelObservesPartialUndoWithoutCancelingIt(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"activity observer","undo":"group","steps":[{"command":"history.filter.add","arguments":{"path":"other.txt"}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}}]}`, p.CommitID()))
	drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	run := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	defer a.cancelUICommands()
	for _, visible := range []bool{true, false, true} {
		result := a.ExecuteUICommand(a.pageCommandRequest("activity.panel", fmt.Sprintf(`{"visible":%v}`, visible)))
		current, _ := a.UICommandResult(run.RequestID)
		if result.Status != "completed" || current.Status != "accepted" || !s.undoRun.progress.Busy() || !p.primaryJob.Busy || s.undo.Len(false) != 1 || s.undo.Len(true) != 1 {
			t.Fatal("activity visibility canceled Undo", result, current)
		}
	}
	for _, j := range a.activityJobs() {
		if j.Cancel != nil && j.Name == "history" {
			a.cancelTaskFromUI(offered(j.Cancel))
		}
	}
	for len(q) > 0 {
		(<-q)()
	}
	current, _ := a.UICommandResult(run.RequestID)
	if current.Status != "partial" || s.undoRun.progress.Busy() || p.primaryJob.Busy || !a.activity.State.Open() {
		t.Fatal("explicit activity stop failed", current)
	}
}

// Finishing a run publishes one snapshot to the execution and the history.
// Workspace decoding loses Go's monotonic clock and marks the saved run as
// historical. Its wall time and the step results must stay exactly the same.
func TestSequenceTerminalEventSurvivesColdInstall(t *testing.T) {
	a, _, _ := definitionFixture(t)
	child := saveSequence(t, a, `{"name":"child","steps":[{"command":"ui.state"}]}`)
	root := saveSequence(t, a, fmt.Sprintf(`{"name":"parent","steps":[{"command":%q},{"command":"ui.commands"}]}`, child))
	reply := a.ExecuteUICommand(commandRequest(root, `{}`))
	if reply.Status != "completed" {
		t.Fatal(reply.Status, reply.Error)
	}
	original := sequenceView(t, reply)
	query := func(a *App) UISequenceRun {
		r := a.ExecuteUICommand(commandRequest("commands.sequence.result", fmt.Sprintf(`{"target":%q}`, reply.RequestID)))
		if r.Status != "completed" {
			t.Fatal(r.Status, r.Error)
		}
		return sequenceView(t, r)
	}
	if original.Finished.IsZero() || !reflect.DeepEqual(original, query(a)) {
		t.Fatal("different terminal events")
	}
	inner, ok := a.UICommandResult(original.Steps[0].RequestID)
	if !ok || sequenceView(t, inner).Finished.After(original.Finished) {
		t.Fatal("child lost its own terminal event")
	}
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.resume.store.Close()
	b := &App{}
	b.load()
	b.loadWorkspace()
	if b.resume == nil || b.resume.blocked || b.resume.store == nil {
		t.Fatal("failed to read workspace", b.error)
	}
	defer b.resume.store.Close()
	b.restoreSequences(b.resume.panels.CommandSequences)
	cold := query(b)
	if !cold.Historical || !original.Finished.Equal(cold.Finished) || cold.RequestID != original.RequestID || original.Status != cold.Status || !reflect.DeepEqual(original.Steps, cold.Steps) || b.commands.Len() != 0 || len(b.sequences.live) != 0 {
		t.Fatal("cold installation changed the terminal event or ran a step", cold.Status, cold.Finished)
	}
}
