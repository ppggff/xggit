package cmdexec

import (
	"context"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Slot runs one task at a time for its owner. Seq tells a late result from the
// current one. The fields are observable by hosts and projections. Only
// lifecycle methods change them in production (checked by commandaudit).
type Slot struct {
	// OnResult is consumed on the UI thread at completion or cancellation.
	OnResult  func(error)        `json:"-"`
	SourceID  string             `json:"-"`
	Operation string             `json:"-"`
	Location  string             `json:"-"`
	Binding   *gitread.Binding   `json:"-"`
	Executor  gitread.Executor   `json:"-"`
	Command   *Task              `json:"-"`
	Completed bool               `json:"-"`
	Result    string             `json:"-"`
	Seq       uint64             `json:"-"`
	Started   time.Time          `json:"-"`
	Cancel    context.CancelFunc `json:"-"`
	Busy      bool               `json:"-"`
	Err       string             `json:"-"`
}

// Root is the command whose task runs in a slot.
type Root struct {
	RequestID, CommandID string
	Ended                bool // the command or this task has settled
	Running              bool // the command goes on and has not been canceled
}

// Root describes that command. It reports false for work without one.
func (j *Slot) Root() (Root, bool) {
	c := j.Command
	if c == nil || c.Execution == nil {
		return Root{}, false
	}
	e := c.Execution
	r := Root{RequestID: e.Result.RequestID, CommandID: e.Result.CommandID, Ended: true}
	if c.Kernel != nil && e.Kernel != nil {
		r.Ended = c.Done || c.Kernel.Done
		r.Running = !r.Ended && e.Kernel.Running() && e.Kernel.Ctx.Err() == nil
	}
	return r, true
}

// Stop cancels the running task and makes its result stale.
func (j *Slot) Stop() {
	if done := j.OnResult; done != nil {
		j.OnResult = nil
		done(context.Canceled)
	}
	if j.Busy {
		j.Result = "canceled"
	}
	j.Command.Finish("canceled") // Finish also accepts an independent job with no command.
	j.Command = nil
	j.Seq++
	if j.Cancel != nil {
		j.Cancel()
	}
	j.Busy = false
}

// Start invalidates the previous read before publishing a running generation.
// Stop can deliver a final callback, so record the new start time afterwards.
func (j *Slot) Start(location, operation string) uint64 {
	j.Stop()
	j.Location, j.Operation, j.Err = location, operation, ""
	j.Started = time.Now()
	j.Busy, j.Completed, j.Result = true, false, "running"
	return j.Seq
}

func (j *Slot) BindRead(executor gitread.Executor, binding *gitread.Binding, source string, cancel context.CancelFunc) {
	j.Executor, j.Binding, j.SourceID, j.Cancel = executor, binding, source, cancel
}

// TaskRejection validates ownership before a scheduler replaces a slot.
// A sealed execution may still acquire a required continuation from its
// original, unfinished parent. A nil execution denotes independent work.
func (execution *Execution) TaskRejection(parent *Task) string {
	message := ""
	if execution != nil && (execution.Kernel == nil || execution.Observation || !execution.Typed()) {
		message = "query or unprepared execution cannot own business tasks"
	} else if execution != nil && (!execution.Kernel.Running() || execution.Kernel.Applying || execution.Kernel.Sealed && parent == nil) {
		message = "execution is closed for task registration"
	} else if parent != nil && (execution == nil || parent.Execution != execution || parent.Kernel == nil || parent.Kernel.Owner != execution.Kernel || parent.Done || parent.Kernel.Done) {
		message = "task parent does not belong to the original execution"
	}
	return message
}

// RegisterTask links the job to the task accepted by the kernel. The caller
// checked the root, parent and feature policy before replacing this slot.
// The result preview is bounded. All tasks still participate in settlement.
func (j *Slot) RegisterTask(execution *Execution, parent *Task, guard cmdkernel.Guard, kind, run string, traceID, generation uint64) (*Task, error) {
	if kind == "" {
		kind = "background"
	}
	var task *cmdkernel.Task
	var err error
	if parent != nil {
		task, err = parent.Kernel.ContinueTask(kind, guard, true)
	} else {
		task, err = execution.Kernel.BeginTask(kind, guard, true)
	}
	if err != nil {
		return nil, err
	}
	index := len(execution.Result.Tasks)
	if index >= 128 {
		index = -1
		execution.Result.OmittedTasks++
	}
	if index >= 0 {
		state := TaskState{ExecutionID: execution.Result.RequestID, ExecutionTaskID: task.State.ID, SourceID: j.SourceID, Location: j.Location, Run: run, ID: traceID, Kind: kind, Generation: generation, Status: "running"}
		if j.Binding != nil {
			info := j.Binding.Info()
			state.Binding = &info
		}
		execution.Result.Tasks = append(execution.Result.Tasks, state)
	}

	linked := &Task{Execution: execution, Kernel: task, Index: index, Kind: kind, Slot: j, Generation: generation}
	j.Command = linked
	return linked, nil
}

// EndRead transfers the accepted task back to the scheduler. A successful
// read may still fail to publish, and a callback may start another read.
func (j *Slot) EndRead(err error) *Task {
	j.Busy = false
	j.Result, _ = gitread.ClassifyDiagnosticError(err)
	j.Completed = err == nil
	task := j.Command
	j.Command = nil
	return task
}

// Observe installs one completion callback, including on cancellation.
func (j *Slot) Observe(done func(error)) { j.OnResult = done }

// TakeObserver detaches the callback before invoking it, even for a reentrant
// completion or cancellation.
func (j *Slot) TakeObserver() func(error) {
	done := j.OnResult
	j.OnResult = nil
	return done
}

// ReportError changes the visible message without settling a running job.
func (j *Slot) ReportError(message string) { j.Err = message }

// Invalidate rejects publication while preserving the diagnostic.
func (j *Slot) Invalidate(status string) { j.Result, j.Completed = status, false }

// SetOutcome records the result of publication. Completed describes the
// read, which is not necessarily equivalent to status == "ok".
func (j *Slot) SetOutcome(status string, completed bool, message string) {
	j.Result, j.Completed, j.Err = status, completed, message
}

// AlsoObserve chains another wait without taking ownership of the read.
func (j *Slot) AlsoObserve(done func(error)) {
	previous := j.OnResult
	j.OnResult = func(err error) {
		if previous != nil {
			previous(err)
		}
		done(err)
	}
}

// SignalCancel requests cancellation without discarding a transaction's
// completion. The owner must first check that cancellation is available.
func (j *Slot) SignalCancel() { j.Cancel() }

// Reset drops a retired slot's resources without allowing a late result
// from an earlier generation to become current again.
func (j *Slot) Reset() { *j = Slot{Seq: j.Seq} }

// SlotInfo is the public, detached part of a task slot. It cannot cancel,
// complete or replace an execution.
type SlotInfo struct {
	SourceID    string
	Executor    gitread.Executor
	Generation  uint64
	Busy        bool
	Error       string
	ExecutionID string
	TaskID      uint64
	Binding     *gitread.BindingInfo
}

func (j *Slot) Info() SlotInfo {
	info := SlotInfo{SourceID: j.SourceID, Executor: j.Executor, Generation: j.Seq, Busy: j.Busy, Error: j.Err}
	if task := j.Command; task != nil {
		info.ExecutionID = task.Execution.Result.RequestID
		info.TaskID = task.Kernel.State.ID
	}
	if j.Binding != nil {
		binding := j.Binding.Info()
		info.Binding = &binding
	}
	return info
}

// LoadStatus is the content readiness view of a slot. It carries neither a
// cancel callback nor a live task, command or source binding.
type LoadStatus struct {
	Seq             uint64
	Busy, Completed bool
	Err, Result     string
}

func (j Slot) LoadStatus() LoadStatus {
	return LoadStatus{Seq: j.Seq, Busy: j.Busy, Completed: j.Completed, Err: j.Err, Result: j.Result}
}

// State describes installed content independently of whether its task
// has finished. Both command observation and search navigation use this
// order, including a canceled refresh of content that remains visible.
func (j LoadStatus) State(loaded, pending bool) string {
	if j.Busy {
		return "loading"
	}
	if j.Err != "" {
		return "error"
	}
	if pending {
		return "unloaded"
	}
	if loaded || j.Completed {
		return "loaded"
	}
	if j.Result == "canceled" {
		return "canceled"
	}
	return "unloaded"
}
