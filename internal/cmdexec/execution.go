// Package cmdexec holds what one invocation of a command carries while it runs:
// its arguments, prepared target, tasks and result.
package cmdexec

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Execution is one invocation of a command. It names no feature: the prepared
// target and what coordinators keep with it are looked up by type.
type Execution struct {
	intent   any
	attached []any // One value of each type, kept until detached.
	// A non-nil queue delivers this command's reads on its calling goroutine
	// when neither a window nor an owner-thread dispatcher is present.
	LocalReadCompletions []func()             `json:"-"`
	OperationKind        string               `json:"-"` // Semantic purpose of this formal invocation; independent of recording.
	Observation          bool                 `json:"-"` // A sequence query result can be inspected but owns no business task.
	Admission            uint64               `json:"-"`
	DismissSource        bool                 `json:"-"` // The panel that submitted this command closes once it is accepted.
	ApplicationControl   bool                 `json:"-"` // Panel dismissal cannot cancel workspace Undo/read work.
	Result               Result               `json:"-"`
	Kernel               *cmdkernel.Execution `json:"-"`
}

// New starts an execution of a command prepared as intent, a pointer to its
// feature's own type. The prepared target stays the same for its whole life.
func New(result Result, kernel *cmdkernel.Execution, intent any) *Execution {
	return &Execution{Result: result, Kernel: kernel, intent: intent}
}

// IntentAs returns the prepared target when it has the methods of T.
func IntentAs[T any](e *Execution) (T, bool) {
	v, ok := e.intent.(T)
	return v, ok
}

// Typed reports whether the command was prepared with a target.
func (e *Execution) Typed() bool { return e.intent != nil }

// Attach keeps v, a pointer, with the execution in place of a value of its type.
func (e *Execution) Attach(v any) {
	for i, old := range e.attached {
		if reflect.TypeOf(old) == reflect.TypeOf(v) {
			e.attached[i] = v
			return
		}
	}
	e.attached = append(e.attached, v)
}

// ValueOf returns the T an execution was prepared with or was given, if any.
func ValueOf[T any](e *Execution) *T {
	if v, ok := e.intent.(*T); ok {
		return v
	}
	for _, v := range e.attached {
		if v, ok := v.(*T); ok {
			return v
		}
	}
	return nil
}

// Detach drops the T an execution was given.
func Detach[T any](e *Execution) {
	e.attached = slices.DeleteFunc(e.attached, func(v any) bool { _, ok := v.(*T); return ok })
}

// Fail records a failure while the execution runs. A later one replaces it; after
// the execution has ended nothing changes.
func (e *Execution) Fail(code, message string) {
	reason := &cmdkernel.Error{Code: code, Message: message}
	if e.Kernel.MarkFailure(reason) {
		e.Result.Error = cmdkernel.CloneError(reason)
	}
}

// Snapshot copies the result. Data is shared, since only its command knows it.
func (e *Execution) Snapshot() Result {
	v := e.Result
	v.Tasks = append([]TaskState(nil), v.Tasks...)
	if v.Error != nil {
		copy := *v.Error
		v.Error = &copy
	}
	if v.CommittedToken != nil {
		copy := *v.CommittedToken
		v.CommittedToken = &copy
	}
	kernel := e.Kernel.Snapshot()
	if !e.Observation {
		target := kernel.Target
		v.Target = &target
	}
	// A sequence may carry the latest actual child publication. Model changes
	// without a receipt never provide a committed token.
	for _, receipt := range kernel.Receipts {
		token := receipt.CommittedToken
		if v.CommittedToken == nil || token.Run == v.CommittedToken.Run && token.Revision >= v.CommittedToken.Revision {
			v.CommittedToken = &token
		}
	}
	v.Receipts = kernel.Receipts
	v.Status, v.Error = kernel.Status, kernel.Error
	for i := range v.Tasks {
		if binding := v.Tasks[i].Binding; binding != nil {
			copy := *binding
			v.Tasks[i].Binding = &copy
		}
		// Whole-execution shutdown can close a task before its worker callback.
		if v.Tasks[i].Status == "running" && i < len(kernel.Tasks) {
			v.Tasks[i].Status = kernel.Tasks[i].Status
		}
	}
	return v
}

// Task is one background step of an execution, bound to the slot it runs in.
type Task struct {
	Slot       *Slot           `json:"-"`
	Generation uint64          `json:"-"`
	Kernel     *cmdkernel.Task `json:"-"`
	Override   string          `json:"-"`
	Kind       string          `json:"-"`
	Execution  *Execution      `json:"-"`
	Index      int             `json:"-"`
	Done       bool            `json:"-"`
}

// Finish settles the task once, with its override if it has one.
func (t *Task) Finish(result string) {
	if t == nil {
		return
	}
	defer func() { t.Slot = nil }()
	if t.Done || t.Kernel.Done || !t.Execution.Kernel.Running() {
		return
	}
	t.Done = true
	if t.Override != "" {
		result = t.Override
	}
	e := t.Execution
	if t.Index >= 0 {
		e.Result.Tasks[t.Index].Status = result
	}
	var reason *cmdkernel.Error
	if result != "ok" && result != "canceled" {
		reason = &cmdkernel.Error{Code: "task_failed", Message: fmt.Sprintf("%s: %s", t.Kind, result)}
	}
	t.Kernel.FinishResult(result, reason)
	e.Result.Error = cmdkernel.CloneError(e.Kernel.Result.Error)
}

// Slot runs one task at a time for its owner. Seq tells a late result from the
// current one.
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
	if j.Command != nil {
		j.Command.Finish("canceled")
		j.Command = nil
	}
	j.Seq++
	if j.Cancel != nil {
		j.Cancel()
	}
	j.Busy = false
}
