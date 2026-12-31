package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature/history"
	"xggit/internal/feature/sequence"
	undostack "xggit/internal/feature/undo"
)

func favoriteSteps(oid string) string {
	return fmt.Sprintf(`{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":false}}`, oid, oid)
}
func TestSequenceUndoGroupRoundTripAndDetachedMetadata(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	id := saveSequence(t, a, `{"name":"favorites","undo":"group","steps":[`+favoriteSteps(p.CommitID())+`]}`)
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "completed" || s.undo.Len(false) != 2 || s.undo.At(false, 0).Group == nil {
		t.Fatal("actual payloads not grouped", r, s.undo.Len(false))
	}
	original := undostack.SaveEntries(s.undo.Entries(false))
	s.undo = undostack.FromStacks[undoCommand](loadUndo(original), s.undo.Entries(true))
	if !reflect.DeepEqual(original, undostack.SaveEntries(s.undo.Entries(false))) {
		t.Fatal("group recovery changed inverse")
	}
	snap := a.UIState().Repositories[0].Undo.NextUndo
	if snap.Group == nil {
		t.Fatal("group not queryable")
	}
	snap.Group.Name = "detached"
	if s.undo.At(false, 0).Group.Name == "detached" {
		t.Fatal("query aliases group")
	}
	undo := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	if undo.Status != "completed" || s.undo.Len(false) != 0 || s.undo.Len(true) != 2 || sequenceView(t, undo).Mode != "undo" {
		t.Fatal("group undo", undo, s.undo.Len(false), s.undo.Len(true))
	}
	s.undo = undostack.FromStacks[undoCommand](s.undo.Entries(false), loadUndo(undostack.SaveEntries(s.undo.Entries(true))))
	redo := a.ExecuteUICommand(a.pageCommandRequest("history.redo", `{}`))
	if redo.Status != "completed" || s.undo.Len(false) != 2 || s.undo.Len(true) != 0 || len(a.prefs.Stars[s.repo.Identity()]) != 0 {
		t.Fatal("group redo", redo)
	}
	for _, c := range s.undo.Entries(false) {
		if c.Group.Root != r.RequestID || c.Latest == nil || c.Latest.CommandID != "history.redo" {
			t.Fatal("replay replaced provenance", c)
		}
	}
	// Invalid group metadata loses grouping only; original payload/hash survives.
	bad := undostack.SaveEntries(s.undo.Entries(false))
	bad[0].Group.Count = 100
	recovered := loadUndo(bad)
	if len(recovered) != 2 || recovered[0].Group != nil || recovered[0].Origin == nil || undostack.Key(recovered[0]) != undostack.Key(s.undo.At(false, 0)) {
		t.Fatal("bad group destroyed inverse")
	}
}
func TestSequenceUndoGroupMixedAsyncCancelAndResume(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"mixed","undo":"group","steps":[{"command":"history.filter.add","arguments":{"path":"other.txt"}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}}]}`, p.CommitID()))
	run := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	if run.Status != "completed" || s.undo.Len(false) != 2 || s.undo.At(false, 0).Group == nil {
		t.Fatal("mixed group", run, s.undo.Len(false))
	}
	before := currentFilter(s, p)
	undo := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	if undo.Status != "accepted" || s.undo.Len(true) != 1 {
		t.Fatal("did not stop at async second inverse", undo)
	}
	auxiliaryRun(t, a, "commands.sequence.cancel", formExample{Target: undo.RequestID})
	canceled, _ := a.UICommandResult(undo.RequestID)
	if canceled.Status != "partial" || !history.SameFilter(before, currentFilter(s, p)) || s.undoRun.progress.Busy() || s.undo.Len(false) != 1 || s.undo.Len(true) != 1 {
		t.Fatal("cancel lost filter or progress", canceled, s.undoRun.progress.Busy())
	}
	s.undo = undostack.FromStacks[undoCommand](loadUndo(undostack.SaveEntries(s.undo.Entries(false))), loadUndo(undostack.SaveEntries(s.undo.Entries(true))))
	// Consume old queued callbacks before the explicit retry.
	for len(q) > 0 {
		(<-q)()
	}
	retry := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
	if retry.Status != "completed" || s.undo.Len(false) != 0 || s.undo.Len(true) != 2 {
		t.Fatal("remaining group retry", retry)
	}
	redo := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.redo", `{}`)))
	if redo.Status != "completed" || s.undo.Len(false) != 2 || !history.SameFilter(before, currentFilter(s, p)) {
		t.Fatal("redo mixed after recovery", redo)
	}
}
func TestSequenceUndoGroupRejectsNonInverseAndIncompleteSeal(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	bad := createDefinition(t, a, "composite")
	setDefinitionSource(t, a, bad.ID, `{"name":"bad","undo":"group","steps":[{"command":"editor.configure","arguments":{"scope":"defaults","columns":"1"}}]}`)
	if _, issues := a.checkDefinitionDraft(a.commandBook.Draft(bad.ID)); len(issues) == 0 {
		t.Fatal("noninverse definition enabled")
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest(bad.ID, `{}`)); r.Status != "rejected" {
		t.Fatal("noninverse group ran", r)
	}
	// Real completed prefix remains reversible on later validation failure.
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"partial","undo":"group","steps":[{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"favorite.set","arguments":{"kind":"commit","target":"ignored","repository":"missing-repository","enabled":false}}]}`, p.CommitID()))
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "partial" || s.undo.Len(false) != 1 || s.undo.At(false, 0).Group == nil {
		t.Fatal("prefix not sealed", r)
	}
	// Simulate eviction/interleaving: never claim a partial retained suffix is
	// the complete generated group.
	c := s.undo.At(false, 0)
	runt := &commandSequenceRun{groupOwner: s, groupEntries: []string{"missing", c.ID}}
	info := sequence.Completion{RequestID: r.RequestID, DefinitionID: id, Revision: 1}
	past := s.undo.Entries(false)
	past[0].Group = nil
	s.undo = undostack.FromStacks[undoCommand](past, s.undo.Entries(true))
	a.sealSequenceUndo(runt, info)
	if s.undo.At(false, 0).Group != nil {
		t.Fatal("incomplete payload set sealed")
	}
	runt.groupEntries = []string{c.ID}
	runt.groupIncomplete = true
	a.sealSequenceUndo(runt, info)
	if s.undo.At(false, 0).Group != nil {
		t.Fatal("rejected payload sealed")
	}
	// Old snapshots still have ordinary single-step Undo.
	raw, _ := json.Marshal(undostack.SaveEntries(s.undo.Entries(false)))
	if strings.Contains(string(raw), `"Group"`) {
		t.Fatal("legacy empty marker serialized")
	}
}

func TestSequenceUndoGroupAllFourPayloadsAndActualTrigger(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	opened := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("file.blame", fmt.Sprintf(`{"revision":%q,"path":"README.md"}`, p.CommitID()))))
	if opened.Status != "completed" {
		t.Fatal(opened)
	}
	refs, err := p.repo.Refs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s.refs = refs
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"four","undo":"group","steps":[{"command":"page.close"},{"command":"history.scope","arguments":{"mode":"only","target":%q}},{"command":"history.filter.add","arguments":{"path":"other.txt"}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}}]}`, "refs/heads/"+s.repo.Branch, p.CommitID()))
	r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	if r.Status != "completed" || s.undo.Len(false) != 4 {
		t.Fatal("forward four payloads", r.Error, sequenceView(t, r).Steps, s.undo.Len(false))
	}
	for _, c := range s.undo.Entries(false) {
		if c.Group == nil {
			t.Fatal("missing group", c.Kind)
		}
	}
	undo := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
	if undo.Status != "completed" || s.pages.Len() != 2 || s.undo.Len(true) != 4 {
		t.Fatal("undo four payloads", undo, s.pages.Len())
	}
	parentFound := false
	for _, record := range a.actions.Snapshot() {
		if record.ID == undo.ActionID {
			parentFound = record.Command.ID == "history.undo"
		}
	}
	if !parentFound {
		t.Fatal("parent record described a forward definition run")
	}
	s.undo = undostack.FromStacks[undoCommand](loadUndo(undostack.SaveEntries(s.undo.Entries(false))), loadUndo(undostack.SaveEntries(s.undo.Entries(true))))
	s.undo = s.undo.Normalized()
	redo := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.redo", `{}`)))
	if redo.Status != "completed" || s.pages.Len() != 1 || s.undo.Len(false) != 4 || s.undo.Len(true) != 0 {
		t.Fatalf("redo closed-page context: %+v pages=%d", redo.Error, s.pages.Len())
	}
}
func TestSequenceUndoGroupInterruptedAndCapacityKeepSinglePayloads(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"interrupted","undo":"group","steps":[{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"history.search","arguments":{"kind":"message","query":"First"}}]}`, p.CommitID()))
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	a.cancelUICommands()
	if s.undo.Len(false) != 1 || s.undo.At(false, 0).Group != nil {
		t.Fatal("interrupted forward prefix sealed")
	}
	s.undo = undostack.FromStacks[undoCommand](loadUndo(undostack.SaveEntries(s.undo.Entries(false))), s.undo.Entries(true))
	if s.undo.Len(false) != 1 || s.undo.At(false, 0).Group != nil || s.undo.At(false, 0).Origin == nil {
		t.Fatal("interrupted prefix not independently recoverable")
	}
	// Capacity eviction invalidates remaining associations, not their payloads.
	c := s.undo.At(false, 0)
	c.Group = &undoGroup{Root: r.RequestID, Definition: id, Revision: 1, Name: "capacity", Count: 2}
	past := []undoCommand{c, c}
	past[1].ID = "second"
	for len(past) < undoCapacity {
		past = append(past, undoCommand{Stored: savedUndo{Kind: "favorite"}})
	}
	s.undo = undostack.FromStacks[undoCommand](past, s.undo.Entries(true))
	s.pushUndo(undoCommand{Stored: savedUndo{Kind: "favorite"}})
	if s.undo.At(false, 0).Group != nil {
		t.Fatal("eviction left incomplete group")
	}
	c.Group.Count = 2
	s.undo = undostack.FromStacks[undoCommand]([]undoCommand{c}, s.undo.Entries(true))
	s.undo = s.undo.Normalized()
	if s.undo.At(false, 0).Group != nil || s.undo.At(false, 0).Origin == nil {
		t.Fatal("damaged recovery lost inverse or claimed completeness")
	}
}
func TestSequenceUndoGroupStopsAtInterveningEntry(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	id := saveSequence(t, a, `{"name":"guard","undo":"group","steps":[`+favoriteSteps(p.CommitID())+`]}`)
	a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	plan := a.sequenceUndoPlan(false)
	root := plan.prepared.ID()
	// Admit an immutable inverse plan, then change the stack before a leaf.
	expected := s.undo.At(false, s.undo.Len(false)-1)
	r := &commandSequenceRun{inverse: plan.replay, redo: plan.redo, owner: s, page: s.pages.At(0)}
	s.pushUndo(undoCommand{Stored: savedUndo{Kind: "favorite"}})
	if err := a.checkSequenceInverse(r, 0); err == nil {
		t.Fatal("crossed intervening entry", root, expected.ID)
	}
}

func TestSequenceUndoGroupCancelBeforeFirstPublication(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	id := saveSequence(t, a, `{"name":"filter","undo":"group","steps":[{"command":"history.filter.add","arguments":{"path":"other.txt"}}]}`)
	forward := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	if forward.Status != "completed" {
		t.Fatal(forward)
	}
	before := currentFilter(s, p)
	undo := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	auxiliaryRun(t, a, "commands.sequence.cancel", formExample{Target: undo.RequestID})
	result, _ := a.UICommandResult(undo.RequestID)
	if result.Status != "canceled" || sequenceView(t, result).HasEffects || s.undo.Len(false) != 1 || s.undo.Len(true) != 0 || !history.SameFilter(before, currentFilter(s, p)) || s.undoRun.progress.Busy() {
		t.Fatal("clean inverse cancellation invented partial", result.Status, sequenceView(t, result))
	}
}

func TestSequenceUndoGroupReadFailureBeforeFirstInverseIsNotPartial(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := fileSelectionQueue(a)
	id := saveSequence(t, a, `{"name":"filter failure","undo":"group","steps":[{"command":"history.filter.add","arguments":{"path":"other.txt"}}]}`)
	forward := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	if forward.Status != "completed" {
		t.Fatal(forward.Status, forward.Error)
	}
	before, payload := currentFilter(s, p), undostack.SaveEntries(s.undo.Entries(false))
	program := filepath.Join(t.TempDir(), "git")
	if err := os.WriteFile(program, []byte("#!/bin/sh\ncase \" $* \" in *' log '*) printf 'owned inverse read failure\\n' >&2; exit 7;; esac\nexec /usr/bin/git \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	a.prefs.GitExecutable = program
	r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
	view := sequenceView(t, r)
	failedRead := false
	for _, step := range view.Steps {
		child, _ := a.UICommandResult(step.RequestID)
		failedRead = failedRead || len(presentationFacts(child, "page.body.failed")) == 1
	}
	if !failedRead || r.Status != "failed" || view.Status != "failed" || view.HasEffects || view.Completed != 0 || !reflect.DeepEqual(payload, undostack.SaveEntries(s.undo.Entries(false))) || s.undo.Len(true) != 0 || !history.SameFilter(before, currentFilter(s, p)) || s.undoRun.progress.Busy() {
		t.Fatal("failed read counted as an applied inverse", r.Status, view.Status, view.HasEffects, view.Completed, failedRead)
	}
}
