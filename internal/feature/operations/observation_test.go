package operations

import (
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/operation"
)

func TestObservationKeepsAppliedPrefixAndSingleTask(t *testing.T) {
	store := operation.New()
	store.SetEnabled(false)
	if id, r := BeginObservation(store, "test", "disabled", "", "", nil); id != "" || r != nil {
		t.Fatal("disabled history created a record")
	}
	store.SetEnabled(true)
	rootID, root := BeginObservation(store, "test", "root", "", "", nil)
	root.Describe(Invocation{Command: "root.request", Request: "root", Source: "menu", Execution: "root", Root: "root", Arguments: []byte("{}")})
	leafID, leaf := BeginObservation(store, "test", "leaf", "", "", nil)
	leaf.Describe(Invocation{Command: "leaf.request", Request: "leaf", Source: "button", Execution: "leaf", Root: "root", Parent: "root", Step: "step", BeforeRevision: 5, DefinitionRevision: 7, Arguments: []byte(`{"text":"private"}`), Private: true})
	leaf.Repository("target", "/repo")
	leaf.Track(3, "read", "run", 90)
	leaf.Track(3, "repeat", "other", 91)
	leaf.Settle(cmdkernel.TaskState{ID: 7, Status: "unknown"})
	leaf.Settle(cmdkernel.TaskState{ID: 3, Status: "ok"})
	if leaf.Finish("accepted") {
		t.Fatal("accepted is not terminal")
	}
	receipt := cmdkernel.Receipt{ExecutionID: "leaf", Sequence: 1, CommittedToken: cmdkernel.StateToken{Run: "run", Revision: 6}, Effects: []cmdkernel.Effect{{Kind: "page.changed"}}}
	snapshot := []byte(`{"value":1}`)
	RetainPublication("leaf.request", receipt, snapshot, []*Observation{nil})
	RetainPublication("leaf.request", receipt, snapshot, []*Observation{nil, leaf, root})
	snapshot[0] = '!'
	if !leaf.Finish("failed") || !root.Finish("completed") {
		t.Fatal("missing terminal")
	}
	for _, v := range []*Observation{leaf, root} {
		if v.store != nil || v.tasks != nil || v.after != nil {
			t.Fatal("retained terminal authority")
		}
	}
	records := store.Snapshot()
	if len(records) != 2 {
		t.Fatal(len(records))
	}
	for _, r := range records {
		if !r.AfterApplied || string(r.After) != `{"value":1}` || r.Receipts.Summary().Count != 1 {
			t.Fatal(r)
		}
		switch r.ID {
		case rootID:
			if r.Status != "succeeded" || string(r.Command.Arguments) != "{}" {
				t.Fatal(r)
			}
		case leafID:
			if r.Status != "partial" || r.Repository != "target" || r.Command.Arguments != nil || r.Command.ParentRequestID != "root" || r.Command.StepID != "step" || r.Command.BeforeRevision != 5 || r.Command.DefinitionRevision != 7 || len(r.Tasks) != 1 || r.Tasks[0].ID != 90 || r.Tasks[0].Result != "ok" {
				t.Fatal(r)
			}
		default:
			t.Fatal("unexpected record")
		}
	}
}
