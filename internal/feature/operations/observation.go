package operations

import (
	"encoding/json"

	"xggit/internal/cmdkernel"
	"xggit/internal/operation"
)

// Observation belongs to one admitted execution. It never retains a page,
// an executor or a callback. Only committed receipts mark an applied prefix.
type Observation struct {
	hasReceipts bool
	store       *operation.Store
	id          string
	after       []byte
	tasks       map[uint64]int
}

func BeginObservation(store *operation.Store, kind, label, repository, path string, before []byte) (string, *Observation) {
	id := store.Begin(kind, label, repository, path, before)
	if id == "" {
		return "", nil
	}
	return id, &Observation{store: store, id: id, after: before, tasks: map[uint64]int{}}
}

// Invocation describes an admitted request, not an executable command.
type Invocation struct {
	Command, Source, Request, Execution string
	Parent, Root, Step                  string
	BeforeRevision, DefinitionRevision  uint64
	Arguments                           json.RawMessage
	Private                             bool
}

func (r *Observation) Describe(v Invocation) {
	args := v.Arguments
	if v.Private {
		args = nil
	}
	r.store.Command(r.id, v.Command, CommandSource(v.Source), v.Request, args, v.BeforeRevision)
	r.store.LinkCommand(r.id, v.Parent, v.Root, v.Step, v.DefinitionRevision)
	r.store.Capture(r.id, v.Execution, v.Command, "dedicated")
}
func (r *Observation) Track(task uint64, kind, run string, trace uint64) {
	if _, seen := r.tasks[task]; seen {
		return
	}
	if index := r.store.Task(r.id, kind, run, trace); index >= 0 {
		r.tasks[task] = index
	}
}
func (r *Observation) Settle(task cmdkernel.TaskState) {
	if index, ok := r.tasks[task.ID]; ok {
		r.store.TaskResult(r.id, index, task.Status)
	}
}

func (r *Observation) Repository(label, path string) { r.store.Repository(r.id, label, path) }

// Finish reports when the host should release its observation.
func (r *Observation) Finish(terminal string) bool {
	status, ended := RecordStatus(terminal, r.hasReceipts)
	if !ended {
		return false
	}
	r.store.Finish(r.id, status, r.after, r.hasReceipts)
	r.after = nil
	r.tasks = nil
	r.store = nil
	return true
}

// RetainPublication receives the leaf followed by its nearest ancestors.
// A disabled leaf can be absent. Store the receipt exactly once, but detach
// each observer's last applied state for its eventual terminal record.
func RetainPublication(command string, receipt cmdkernel.Receipt, snapshot []byte, observers []*Observation) {
	var recipient *Observation
	var ancestors []string
	for _, record := range observers {
		if record == nil {
			continue
		}
		record.hasReceipts = true
		record.after = append([]byte(nil), snapshot...)
		if recipient == nil {
			recipient = record
		} else {
			ancestors = append(ancestors, record.id)
		}
	}
	if recipient != nil {
		recipient.store.ObservePublication(recipient.id, command, Publication(receipt), snapshot, ancestors)
	}
}
