package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
)

func favoriteSteps(oid string) string {
	return fmt.Sprintf(`{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":false}}`, oid, oid)
}
func TestSequenceUndoGroupRoundTripAndDetachedMetadata(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	id := saveSequence(t, a, `{"name":"favorites","undo":"group","steps":[`+favoriteSteps(p.commit.OID)+`]}`)
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "completed" || len(s.undo.past) != 2 || s.undo.past[0].group == nil {
		t.Fatal("actual payloads not grouped", r, len(s.undo.past))
	}
	original := saveUndo(s.undo.past)
	s.undo.past = loadUndo(original)
	if !reflect.DeepEqual(original, saveUndo(s.undo.past)) {
		t.Fatal("group recovery changed inverse")
	}
	snap := a.UIState().Repositories[0].Undo.NextUndo
	if snap.Group == nil {
		t.Fatal("group not queryable")
	}
	snap.Group.Name = "detached"
	if s.undo.past[0].group.Name == "detached" {
		t.Fatal("query aliases group")
	}
	undo := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	if undo.Status != "completed" || len(s.undo.past) != 0 || len(s.undo.future) != 2 || sequenceView(t, undo).Mode != "undo" {
		t.Fatal("group undo", undo, len(s.undo.past), len(s.undo.future))
	}
	s.undo.future = loadUndo(saveUndo(s.undo.future))
	redo := a.ExecuteUICommand(a.pageCommandRequest("history.redo", `{}`))
	if redo.Status != "completed" || len(s.undo.past) != 2 || len(s.undo.future) != 0 || len(a.prefs.Stars[s.repo.Identity()]) != 0 {
		t.Fatal("group redo", redo)
	}
	for _, c := range s.undo.past {
		if c.group.Root != r.RequestID || c.latest == nil || c.latest.CommandID != "history.redo" {
			t.Fatal("replay replaced provenance", c)
		}
	}
	// Invalid group metadata loses grouping only; original payload/hash survives.
	bad := saveUndo(s.undo.past)
	bad[0].Group.Count = 100
	recovered := loadUndo(bad)
	if len(recovered) != 2 || recovered[0].group != nil || recovered[0].origin == nil || undoPayloadKey(recovered[0]) != undoPayloadKey(s.undo.past[0]) {
		t.Fatal("bad group destroyed inverse")
	}
}
func TestSequenceUndoGroupMixedAsyncCancelAndResume(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"mixed","undo":"group","steps":[{"command":"history.filter.add","arguments":{"path":"other.txt"}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}}]}`, p.commit.OID))
	run := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	if run.Status != "completed" || len(s.undo.past) != 2 || s.undo.past[0].group == nil {
		t.Fatal("mixed group", run, len(s.undo.past))
	}
	before := currentFilter(s, p)
	undo := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	if undo.Status != "accepted" || len(s.undo.future) != 1 {
		t.Fatal("did not stop at async second inverse", undo)
	}
	auxiliaryRun(t, a, "commands.sequence.cancel", cmdexec.Args{Target: undo.RequestID})
	canceled, _ := a.UICommandResult(undo.RequestID)
	if canceled.Status != "partial" || !sameFilterState(before, currentFilter(s, p)) || s.undo.busy || len(s.undo.past) != 1 || len(s.undo.future) != 1 {
		t.Fatal("cancel lost filter or progress", canceled, s.undo.busy)
	}
	s.undo.past = loadUndo(saveUndo(s.undo.past))
	s.undo.future = loadUndo(saveUndo(s.undo.future))
	// Consume old queued callbacks before the explicit retry.
	for len(q) > 0 {
		(<-q)()
	}
	retry := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
	if retry.Status != "completed" || len(s.undo.past) != 0 || len(s.undo.future) != 2 {
		t.Fatal("remaining group retry", retry)
	}
	redo := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.redo", `{}`)))
	if redo.Status != "completed" || len(s.undo.past) != 2 || !sameFilterState(before, currentFilter(s, p)) {
		t.Fatal("redo mixed after recovery", redo)
	}
}
func TestSequenceUndoGroupRejectsNonInverseAndIncompleteSeal(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	bad := saveSequence(t, a, `{"name":"bad","undo":"group","steps":[{"command":"editor.configure","arguments":{"scope":"defaults","columns":"1"}}]}`)
	if r := a.ExecuteUICommand(a.pageCommandRequest(bad, `{}`)); r.Status != "rejected" {
		t.Fatal("noninverse group ran", r)
	}
	// Real completed prefix remains reversible on later validation failure.
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"partial","undo":"group","steps":[{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"favorite.set","arguments":{"kind":"commit","target":"ignored","repository":"missing-repository","enabled":false}}]}`, p.commit.OID))
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "partial" || len(s.undo.past) != 1 || s.undo.past[0].group == nil {
		t.Fatal("prefix not sealed", r)
	}
	// Simulate eviction/interleaving: never claim a partial retained suffix is
	// the complete generated group.
	c := s.undo.past[0]
	runt := &commandSequenceRun{groupOwner: s, groupEntries: []string{"missing", c.id}, view: UISequenceRun{RequestID: r.RequestID, DefinitionID: id, Revision: 1}}
	s.undo.past[0].group = nil
	a.sealSequenceUndo(runt)
	if s.undo.past[0].group != nil {
		t.Fatal("incomplete payload set sealed")
	}
	runt.groupEntries = []string{c.id}
	runt.groupIncomplete = true
	a.sealSequenceUndo(runt)
	if s.undo.past[0].group != nil {
		t.Fatal("rejected payload sealed")
	}
	// Old snapshots still have ordinary single-step Undo.
	raw, _ := json.Marshal(saveUndo(s.undo.past))
	if strings.Contains(string(raw), `"Group"`) {
		t.Fatal("legacy empty marker serialized")
	}
}

func TestSequenceUndoGroupAllFourPayloadsAndActualTrigger(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	opened := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("file.blame", fmt.Sprintf(`{"revision":%q,"path":"README.md"}`, p.commit.OID))))
	if opened.Status != "completed" {
		t.Fatal(opened)
	}
	refs, err := p.repo.Refs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s.refs = refs
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"four","undo":"group","steps":[{"command":"page.close"},{"command":"history.scope","arguments":{"mode":"only","target":%q}},{"command":"history.filter.add","arguments":{"path":"other.txt"}},{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}}]}`, "refs/heads/"+s.repo.Branch, p.commit.OID))
	r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	if r.Status != "completed" || len(s.undo.past) != 4 {
		t.Fatal("forward four payloads", r.Error, sequenceView(t, r).Steps, len(s.undo.past))
	}
	for _, c := range s.undo.past {
		if c.group == nil {
			t.Fatal("missing group", c.kind)
		}
	}
	undo := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
	if undo.Status != "completed" || s.pages.Len() != 2 || len(s.undo.future) != 4 {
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
	s.undo.past = loadUndo(saveUndo(s.undo.past))
	s.undo.future = loadUndo(saveUndo(s.undo.future))
	s.normalizeUndoGroups()
	redo := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.redo", `{}`)))
	if redo.Status != "completed" || s.pages.Len() != 1 || len(s.undo.past) != 4 || len(s.undo.future) != 0 {
		t.Fatalf("redo closed-page context: %+v pages=%d", redo.Error, s.pages.Len())
	}
}
func TestSequenceUndoGroupInterruptedAndCapacityKeepSinglePayloads(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"interrupted","undo":"group","steps":[{"command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"history.search","arguments":{"kind":"message","query":"First"}}]}`, p.commit.OID))
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	a.cancelUICommands()
	if len(s.undo.past) != 1 || s.undo.past[0].group != nil {
		t.Fatal("interrupted forward prefix sealed")
	}
	s.undo.past = loadUndo(saveUndo(s.undo.past))
	if len(s.undo.past) != 1 || s.undo.past[0].group != nil || s.undo.past[0].origin == nil {
		t.Fatal("interrupted prefix not independently recoverable")
	}
	// Capacity eviction invalidates remaining associations, not their payloads.
	c := s.undo.past[0]
	c.group = &undoGroup{Root: r.RequestID, Definition: id, Revision: 1, Name: "capacity", Count: 2}
	s.undo.past = []undoCommand{c, c}
	s.undo.past[1].id = "second"
	for len(s.undo.past) < undoCapacity {
		s.undo.past = append(s.undo.past, undoCommand{kind: "favorite"})
	}
	s.pushUndo(undoCommand{kind: "favorite"})
	if s.undo.past[0].group != nil {
		t.Fatal("eviction left incomplete group")
	}
	c.group.Count = 2
	s.undo.past = []undoCommand{c}
	s.normalizeUndoGroups()
	if s.undo.past[0].group != nil || s.undo.past[0].origin == nil {
		t.Fatal("damaged recovery lost inverse or claimed completeness")
	}
}
func TestSequenceUndoGroupStopsAtInterveningEntry(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	id := saveSequence(t, a, `{"name":"guard","undo":"group","steps":[`+favoriteSteps(p.commit.OID)+`]}`)
	a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	plan, root := a.sequenceUndoPlan(false)
	// Admit an immutable inverse plan, then change the stack before a leaf.
	expected := s.undo.past[len(s.undo.past)-1]
	r := &commandSequenceRun{plan: plan, owner: s, page: s.pages.At(0)}
	s.pushUndo(undoCommand{kind: "favorite"})
	if err := a.checkSequenceInverse(r, 0); err == nil {
		t.Fatal("crossed intervening entry", root, expected.id)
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
	auxiliaryRun(t, a, "commands.sequence.cancel", cmdexec.Args{Target: undo.RequestID})
	result, _ := a.UICommandResult(undo.RequestID)
	if result.Status != "canceled" || sequenceView(t, result).HasEffects || len(s.undo.past) != 1 || len(s.undo.future) != 0 || !sameFilterState(before, currentFilter(s, p)) || s.undo.busy {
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
	before, payload := currentFilter(s, p), saveUndo(s.undo.past)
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
	if !failedRead || r.Status != "failed" || view.Status != "failed" || view.HasEffects || view.Completed != 0 || !reflect.DeepEqual(payload, saveUndo(s.undo.past)) || len(s.undo.future) != 0 || !sameFilterState(before, currentFilter(s, p)) || s.undo.busy {
		t.Fatal("failed read counted as an applied inverse", r.Status, view.Status, view.HasEffects, view.Completed, failedRead)
	}
}
