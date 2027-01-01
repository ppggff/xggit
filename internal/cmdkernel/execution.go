// Package cmdkernel runs commands: guards, tasks, commits and receipts.
package cmdkernel

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"xggit/internal/gitread"
)

const taskDisplayLimit = 128
const reuseLimit = 128

var ErrClosed = errors.New("command execution or task is closed")

type Start struct {
	ExecutionID, CommandID string
	Target                 Target
	Guard                  Guard
	Binding                *gitread.Binding
}

// All mutation is serial on the model-owner (UI) thread. Workers may use ctx
// and the immutable Binding only, then post their result back to that owner.
// Every command publisher uses its captured target guards and commit API.
type Execution struct {
	EffectContract *ResultContract    `json:"-"` // Immutable registry contract installed before user execution.
	OnReceipt      func(Receipt)      `json:"-"` // After an actual commit; never from snapshot/query.
	AfterCommit    func()             `json:"-"` // Optional internal coordination, after swap/observers and outside applying.
	OnTask         func(TaskState)    `json:"-"` // Actual task closure, including terminal cancellation.
	BeforeSuccess  func()             `json:"-"` // After every required task succeeds, before final receipts are frozen.
	OnTerminal     func()             `json:"-"` // Owner-thread lifecycle cleanup; never a worker callback.
	Ctx            context.Context    `json:"-"`
	CancelCtx      context.CancelFunc `json:"-"`
	Binding        *gitread.Binding   `json:"-"`
	Guard          Guard              `json:"-"`
	Result         Result             `json:"-"`
	Sealed         bool               `json:"-"`
	Applying       bool               `json:"-"`
	Reused         bool               `json:"-"`
	Pending        int                `json:"-"`
	nextTask       uint64
	active         map[uint64]*Task
	waiters        map[*Task]struct{}
}

type Task struct {
	Owner    *Execution `json:"-"`
	Guard    Guard      `json:"-"`
	State    TaskState  `json:"-"`
	index    int
	Done     bool `json:"-"`
	producer *Execution
}

// Admission is pure: callers must resolve/validate their domain intent before
// creating an execution. A rejected start does not cancel any existing work.
func New(ctx context.Context, start Start) (*Execution, error) {
	if ctx == nil || start.ExecutionID == "" || start.CommandID == "" {
		return nil, fmt.Errorf("missing command context or identity")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := start.Guard.validate(); err != nil {
		return nil, err
	}
	if start.Target.Owner != start.Guard.Owner {
		return nil, fmt.Errorf("command target and guard owners differ")
	}
	// Capture the effective binding, including one inherited through ctx. A nil
	// argument must not hide an existing binding from read-reuse comparisons.
	binding := start.Binding
	if binding == nil {
		binding = gitread.BindingFromContext(ctx)
	}
	ctx = gitread.WithBinding(ctx, binding)
	ctx, cancel := context.WithCancel(ctx)
	return &Execution{
		Ctx: ctx, CancelCtx: cancel, Binding: binding, Guard: start.Guard.Clone(),
		Result: Result{ExecutionID: start.ExecutionID, CommandID: start.CommandID, Status: "accepted", Target: start.Target.Clone()},
		active: map[uint64]*Task{}, waiters: map[*Task]struct{}{},
	}, nil
}

// Snapshot is pure and detached. Parent-context cancellation is reconciled by
// the next owner-thread operation, never by a worker or a state query.
func (e *Execution) Snapshot() Result {
	v := e.Result
	v.Target = v.Target.Clone()
	v.Error = CloneError(v.Error)
	v.Tasks = slices.Clone(v.Tasks)
	v.Receipts = slices.Clone(v.Receipts)
	for i := range v.Receipts {
		v.Receipts[i] = v.Receipts[i].Clone()
	}
	return v
}

func (e *Execution) Running() bool { return e.Result.Status == "accepted" }

func (e *Execution) CheckContext() bool {
	if !e.Running() {
		return false
	}
	if err := e.Ctx.Err(); err != nil {
		status, code := "canceled", "canceled"
		if !errors.Is(err, context.Canceled) {
			status, code = "failed", "deadline_exceeded"
		}
		e.Terminate(status, &Error{Code: code, Message: err.Error()})
		return false
	}
	return true
}

func (e *Execution) BeginTask(kind string, guard Guard, required bool) (*Task, error) {
	if e.Sealed {
		return nil, ErrClosed
	}
	return e.addTask(kind, guard, required)
}

func (e *Execution) addTask(kind string, guard Guard, required bool) (*Task, error) {
	if e.EffectContract != nil && slices.Contains(e.EffectContract.TaskPolicies, "sequence-barrier") && kind != "sequence" {
		return nil, fmt.Errorf("compiled sequence contract only owns its original barrier")
	}
	if e.EffectContract != nil && len(e.EffectContract.TaskPolicies) == 0 {
		return nil, fmt.Errorf("command contract forbids tasks: %s", e.Result.CommandID)
	}
	if e.Applying || !e.CheckContext() {
		return nil, ErrClosed
	}
	if kind == "" {
		return nil, fmt.Errorf("missing task kind")
	}
	if err := guard.validate(); err != nil {
		return nil, err
	}
	// A different page may be a continuation target (e.g. Blame -> history),
	// but a captured Binding must never be reused for another repository/source.
	owner, root := guard.Owner, e.Guard.Owner
	if owner.SourceID != root.SourceID || owner.RepoIdentity != root.RepoIdentity || owner.Worktree != root.Worktree || guard.SourceEpoch != e.Guard.SourceEpoch {
		return nil, fmt.Errorf("task source differs from the captured execution")
	}
	e.nextTask++
	t := &Task{Owner: e, Guard: guard.Clone(), index: -1, State: TaskState{ID: e.nextTask, Kind: kind, Status: "running", Required: required}}
	if len(e.Result.Tasks) < taskDisplayLimit {
		t.index = len(e.Result.Tasks)
		e.Result.Tasks = append(e.Result.Tasks, t.State)
	} else {
		e.Result.OmittedTasks++
	}
	e.active[t.State.ID] = t
	if required {
		e.Pending++
	}
	return t, nil
}

// A live task may register a continuation before finishing, even after the
// synchronous command body sealed. This keeps the completion barrier intact.
func (t *Task) ContinueTask(kind string, guard Guard, required bool) (*Task, error) {
	if t.Done || t.producer != nil || (!t.State.Required && required) {
		return nil, ErrClosed
	}
	return t.Owner.addTask(kind, guard, required)
}

// FinishBody closes synchronous registration. A mandatory read and all of its
// mandatory continuations must finish before a normal terminal outcome.
func (e *Execution) FinishBody(err error) bool {
	if e.Sealed || e.Applying || !e.CheckContext() {
		return false
	}
	e.Sealed = true
	if errors.Is(err, context.Canceled) {
		return e.Cancel("canceled", err.Error())
	}
	if err != nil && e.Result.Error == nil {
		e.Result.Error = &Error{Code: "execution_failed", Message: err.Error()}
	}
	e.finishIfReady()
	return true
}

func (e *Execution) finishIfReady() {
	if !e.Running() || !e.Sealed || e.Pending != 0 {
		return
	}
	// A coordinator may still publish a guarded companion (e.g. retire
	// the initiating window). It cannot run on an intermediate success,
	// on cancellation or after an error in a later task.
	if before := e.BeforeSuccess; before != nil && e.Result.Error == nil {
		e.BeforeSuccess = nil
		before()
		if !e.Running() || e.Pending != 0 {
			return
		}
	}
	status := "completed"
	if e.Result.Error != nil {
		status = "failed"
	}
	e.Terminate(status, e.Result.Error)
}

func (e *Execution) Cancel(code, message string) bool {
	if e.Applying || !e.Running() {
		return false
	}
	e.Terminate("canceled", &Error{Code: code, Message: message})
	return true
}

func (e *Execution) Terminate(status string, reason *Error) {
	if !e.Running() {
		return
	}
	e.Result.Status, e.Result.Error = status, CloneError(reason)
	e.OnReceipt = nil
	e.AfterCommit = nil
	e.BeforeSuccess = nil
	e.Sealed = true
	e.CancelCtx()
	// Terminal state logically cancels remaining tasks. Late worker callbacks
	// can release their own resources but cannot change this frozen result.
	for _, task := range e.active {
		task.Close("canceled")
	}
	e.OnTask = nil
	e.Pending = 0
	for waiter := range e.waiters {
		waiter.finishReused(status, reason)
	}
	if done := e.OnTerminal; done != nil {
		e.OnTerminal = nil
		done()
	}
}

func (t *Task) Close(status string) {
	t.Done, t.State.Status = true, status
	delete(t.Owner.active, t.State.ID)
	if t.producer != nil {
		delete(t.producer.waiters, t)
		t.producer = nil
	}
	if t.index >= 0 {
		t.Owner.Result.Tasks[t.index] = t.State
	}
	if observe := t.Owner.OnTask; observe != nil {
		observe(t.State)
	}
}

func (t *Task) Finish(err error) bool {
	if t.producer != nil {
		return false // Only the producer may resolve a reused-read dependency.
	}
	status := "ok"
	var reason *Error
	if err != nil {
		status = "failed"
		if errors.Is(err, context.Canceled) {
			status = "canceled"
		}
		reason = &Error{Code: "task_failed", Message: err.Error()}
	}
	return t.FinishResult(status, reason)
}

func (t *Task) FinishResult(status string, reason *Error) bool {
	e := t.Owner
	if t.Done || t.producer != nil || e.Applying || !e.CheckContext() {
		return false
	}
	t.Close(status)
	if t.State.Required {
		e.Pending--
		if status == "canceled" {
			message := context.Canceled.Error()
			if reason != nil {
				message = reason.Message
			}
			e.Cancel("canceled", message)
			return true
		}
		if reason != nil && e.Result.Error == nil {
			e.Result.Error = CloneError(reason)
		}
	}
	e.finishIfReady()
	return true
}

// MarkFailure preserves domain error codes without letting a late callback
// rewrite a terminal outcome. Finishing the body/tasks still owns the barrier.
func (e *Execution) MarkFailure(reason *Error) bool {
	if e.Applying || reason == nil || !e.CheckContext() {
		return false
	}
	e.Result.Error = CloneError(reason)
	return true
}

func (e *Execution) Commit(live Guard, effects []Effect, apply func() StateToken) error {
	if e.Sealed {
		return ErrClosed
	}
	return e.CommitGuard(e.Guard, live, effects, apply)
}

func (t *Task) Commit(live Guard, effects []Effect, apply func() StateToken) error {
	if t.Done || t.producer != nil || !t.State.Required {
		return ErrClosed
	}
	return t.Owner.CommitGuard(t.Guard, live, effects, apply)
}

// apply is a prepared, non-failing model swap on the UI thread. All validation
// happens first. It must not reenter command execution or perform blocking I/O.
// apply returns the token captured after the swap, not a pre-write/query token.
func (e *Execution) CommitGuard(expected, live Guard, effects []Effect, apply func() StateToken) error {
	return e.commit("", expected, live, effects, apply)
}

// CommitRelated keeps the guard, receipt ordering and lifetime of the same
// execution. Source is supplied by a coordinator, never by a request.
func (e *Execution) CommitRelated(source string, expected, live Guard, effects []Effect, apply func() StateToken) error {
	if source == "" {
		return fmt.Errorf("missing consequence source")
	}
	return e.commit(source, expected, live, effects, apply)
}
func (e *Execution) commit(source string, expected, live Guard, effects []Effect, apply func() StateToken) error {
	if e.Applying || !e.CheckContext() {
		return ErrClosed
	}
	if !expected.Matches(live) {
		e.Cancel("superseded", "command target or request generation changed")
		return ErrClosed
	}
	if apply == nil || len(effects) == 0 {
		return fmt.Errorf("a commit requires prepared state and actual effects")
	}
	receipt := Receipt{Source: source, ExecutionID: e.Result.ExecutionID, Sequence: uint64(len(e.Result.Receipts) + 1), Effects: slices.Clone(effects)}
	for i, effect := range receipt.Effects {
		if err := e.require(source, effect.Kind); err != nil {
			return err
		}
		if effect.Kind == "" || effect.Before.Owner != expected.Owner || effect.After.Owner != expected.Owner {
			return fmt.Errorf("effect kind or owner does not match guarded state")
		}
		receipt.Effects[i] = effect.clone()
	}
	e.Applying = true
	defer func() { e.Applying = false }()
	receipt.CommittedToken = apply()
	e.Result.Receipts = append(e.Result.Receipts, receipt)
	if observe := e.OnReceipt; observe != nil {
		observe(receipt.Clone())
	}
	// A successful publication can have application-level consequences (e.g.
	// dismissing its source panel). These use the same root execution but a
	// separate explicit owner guard, after the primary swap has finished.
	e.Applying = false
	if coordinate := e.AfterCommit; coordinate != nil {
		coordinate()
	}
	return nil
}

// Reuse only an original, already launched execution with the exact same
// target/guard/Binding. Reuse is one level, bounded, and cannot form a cycle.
// The producer retains task/Effect ownership, including its continuations.
func (e *Execution) ReuseRead(producer *Execution) (*Task, error) {
	if e.Sealed || e.Applying || e.Reused || !e.CheckContext() {
		return nil, ErrClosed
	}
	if producer == nil || producer == e || !producer.Sealed || producer.Reused ||
		e.Result.CommandID != producer.Result.CommandID || !e.Result.Target.Equal(producer.Result.Target) || e.Binding != producer.Binding ||
		!e.Guard.Matches(producer.Guard) || !producer.Guard.Matches(e.Guard) {
		return nil, fmt.Errorf("read reuse requires the original matching execution")
	}
	if len(producer.waiters) >= reuseLimit {
		return nil, fmt.Errorf("too many readers waiting for the same execution")
	}
	t, err := e.BeginTask("reused-read", e.Guard, true)
	if err != nil {
		return nil, err
	}
	e.Reused = true
	t.producer, t.State.ReusedExecutionID = producer, producer.Result.ExecutionID
	if t.index >= 0 {
		e.Result.Tasks[t.index] = t.State
	}
	producer.waiters[t] = struct{}{}
	if !producer.Running() {
		t.finishReused(producer.Result.Status, producer.Result.Error)
	}
	return t, nil
}

func (t *Task) finishReused(status string, reason *Error) {
	if t.producer == nil || t.Done {
		return
	}
	delete(t.producer.waiters, t)
	t.producer = nil
	if status == "completed" {
		status = "ok"
	}
	t.FinishResult(status, reason)
}

// RequirePlan validates an external operation's complete set of direct
// stages before any checkpoint, prompt or transaction. Individual tasks
// and publications still recheck their own policy, generation and owner.
func (e *Execution) RequirePlan(kinds, tasks []string) error {
	if e.Applying || !e.CheckContext() {
		return ErrClosed
	}
	if r := e.EffectContract; r != nil {
		for _, policy := range tasks {
			if !slices.Contains(r.TaskPolicies, policy) {
				return fmt.Errorf("command %s lacks required task policy %s", e.Result.CommandID, policy)
			}
		}
	}
	return e.RequireEffects(kinds...)
}

// Check declared effect capability before an external save as well as before a
// model swap. It is pure: it neither publishes nor settles the original root.
func (e *Execution) RequireEffects(kinds ...string) error {
	for _, kind := range kinds {
		if err := e.require("", kind); err != nil {
			return err
		}
	}
	return nil
}

func (e *Execution) RequireRelated(source, kind string) error {
	if source == "" {
		return fmt.Errorf("missing consequence source")
	}
	return e.require(source, kind)
}
func (e *Execution) require(source, kind string) error {
	if e.EffectContract == nil {
		return nil
	}
	// A successful no-op can dismiss its own source. That receipt cannot
	// promote the execution to one that already changed its primary target.
	committed := source != "" && slices.ContainsFunc(e.Result.Receipts, func(r Receipt) bool {
		return r.Source == "" && r.ExecutionID == e.Result.ExecutionID
	})
	if !e.EffectContract.Allows(e.Result.CommandID, source, kind, committed) {
		return fmt.Errorf("effect %s is absent from command %s contract %s (source %q)", kind, e.Result.CommandID, e.EffectContract.ID, source)
	}
	return nil
}
