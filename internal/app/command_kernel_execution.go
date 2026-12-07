package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"xggit/internal/gitread"
)

const commandKernelTaskDisplayLimit = 128
const commandKernelReuseLimit = 128

var errCommandKernelClosed = errors.New("command execution or task is closed")

type commandKernelStart struct {
	ExecutionID, CommandID string
	Target                 commandKernelTarget
	Guard                  commandKernelGuard
	Binding                *gitread.Binding
}

// All mutation is serial on the model-owner (UI) thread. Workers may use ctx
// and the immutable Binding only, then post their result back to that owner.
// Every command publisher uses its captured target guards and commit API.
type commandKernelExecution struct {
	effectContract *UICommandResultContract     // Immutable registry contract installed before user execution.
	onReceipt      func(commandKernelReceipt)   // After an actual commit; never from snapshot/query.
	afterCommit    func()                       // Optional internal coordination, after swap/observers and outside applying.
	onTask         func(commandKernelTaskState) // Actual task closure, including terminal cancellation.
	onTerminal     func()                       // Owner-thread lifecycle cleanup; never a worker callback.
	ctx            context.Context
	cancelCtx      context.CancelFunc
	binding        *gitread.Binding
	guard          commandKernelGuard
	result         commandKernelResult
	sealed         bool
	applying       bool
	reused         bool
	pending        int
	nextTask       uint64
	active         map[uint64]*commandKernelTask
	waiters        map[*commandKernelTask]struct{}
}

type commandKernelTask struct {
	owner    *commandKernelExecution
	guard    commandKernelGuard
	state    commandKernelTaskState
	index    int
	done     bool
	producer *commandKernelExecution
}

// Admission is pure: callers must resolve/validate their domain intent before
// creating an execution. A rejected start does not cancel any existing work.
func startCommandKernel(ctx context.Context, start commandKernelStart) (*commandKernelExecution, error) {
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
	return &commandKernelExecution{
		ctx: ctx, cancelCtx: cancel, binding: binding, guard: start.Guard.clone(),
		result: commandKernelResult{ExecutionID: start.ExecutionID, CommandID: start.CommandID, Status: "accepted", Target: start.Target.clone()},
		active: map[uint64]*commandKernelTask{}, waiters: map[*commandKernelTask]struct{}{},
	}, nil
}

// snapshot is pure and detached. Parent-context cancellation is reconciled by
// the next owner-thread operation, never by a worker or a state query.
func (e *commandKernelExecution) snapshot() commandKernelResult {
	v := e.result
	v.Target = v.Target.clone()
	v.Error = cloneKernelError(v.Error)
	v.Tasks = slices.Clone(v.Tasks)
	v.Receipts = slices.Clone(v.Receipts)
	for i := range v.Receipts {
		v.Receipts[i] = v.Receipts[i].clone()
	}
	return v
}

func (e *commandKernelExecution) running() bool { return e.result.Status == "accepted" }

func (e *commandKernelExecution) checkContext() bool {
	if !e.running() {
		return false
	}
	if err := e.ctx.Err(); err != nil {
		status, code := "canceled", "canceled"
		if !errors.Is(err, context.Canceled) {
			status, code = "failed", "deadline_exceeded"
		}
		e.terminate(status, &UICommandError{Code: code, Message: err.Error()})
		return false
	}
	return true
}

func (e *commandKernelExecution) beginTask(kind string, guard commandKernelGuard, required bool) (*commandKernelTask, error) {
	if e.sealed {
		return nil, errCommandKernelClosed
	}
	return e.addTask(kind, guard, required)
}

func (e *commandKernelExecution) addTask(kind string, guard commandKernelGuard, required bool) (*commandKernelTask, error) {
	if e.effectContract != nil && slices.Contains(e.effectContract.TaskPolicies, "sequence-barrier") && kind != "sequence" {
		return nil, fmt.Errorf("compiled sequence contract only owns its original barrier")
	}
	if e.effectContract != nil && len(e.effectContract.TaskPolicies) == 0 {
		return nil, fmt.Errorf("command contract forbids tasks: %s", e.result.CommandID)
	}
	if e.applying || !e.checkContext() {
		return nil, errCommandKernelClosed
	}
	if kind == "" {
		return nil, fmt.Errorf("missing task kind")
	}
	if err := guard.validate(); err != nil {
		return nil, err
	}
	// A different page may be a continuation target (e.g. Blame -> history),
	// but a captured Binding must never be reused for another repository/source.
	owner, root := guard.Owner, e.guard.Owner
	if owner.SourceID != root.SourceID || owner.RepoIdentity != root.RepoIdentity || owner.Worktree != root.Worktree || guard.SourceEpoch != e.guard.SourceEpoch {
		return nil, fmt.Errorf("task source differs from the captured execution")
	}
	e.nextTask++
	t := &commandKernelTask{owner: e, guard: guard.clone(), index: -1, state: commandKernelTaskState{ID: e.nextTask, Kind: kind, Status: "running", Required: required}}
	if len(e.result.Tasks) < commandKernelTaskDisplayLimit {
		t.index = len(e.result.Tasks)
		e.result.Tasks = append(e.result.Tasks, t.state)
	} else {
		e.result.OmittedTasks++
	}
	e.active[t.state.ID] = t
	if required {
		e.pending++
	}
	return t, nil
}

// A live task may register a continuation before finishing, even after the
// synchronous command body sealed. This keeps the completion barrier intact.
func (t *commandKernelTask) continueTask(kind string, guard commandKernelGuard, required bool) (*commandKernelTask, error) {
	if t.done || t.producer != nil || (!t.state.Required && required) {
		return nil, errCommandKernelClosed
	}
	return t.owner.addTask(kind, guard, required)
}

// finishBody closes synchronous registration. A mandatory read and all of its
// mandatory continuations must finish before a normal terminal outcome.
func (e *commandKernelExecution) finishBody(err error) bool {
	if e.sealed || e.applying || !e.checkContext() {
		return false
	}
	e.sealed = true
	if errors.Is(err, context.Canceled) {
		return e.cancel("canceled", err.Error())
	}
	if err != nil && e.result.Error == nil {
		e.result.Error = &UICommandError{Code: "execution_failed", Message: err.Error()}
	}
	e.finishIfReady()
	return true
}

func (e *commandKernelExecution) finishIfReady() {
	if !e.running() || !e.sealed || e.pending != 0 {
		return
	}
	status := "completed"
	if e.result.Error != nil {
		status = "failed"

	}
	e.terminate(status, e.result.Error)
}

func (e *commandKernelExecution) cancel(code, message string) bool {
	if e.applying || !e.running() {
		return false
	}
	e.terminate("canceled", &UICommandError{Code: code, Message: message})
	return true
}

func (e *commandKernelExecution) terminate(status string, reason *UICommandError) {
	if !e.running() {
		return
	}
	e.result.Status, e.result.Error = status, cloneKernelError(reason)
	e.onReceipt = nil
	e.afterCommit = nil
	e.sealed = true
	e.cancelCtx()
	// Terminal state logically cancels remaining tasks. Late worker callbacks
	// can release their own resources but cannot change this frozen result.
	for _, task := range e.active {
		task.close("canceled")
	}
	e.onTask = nil
	e.pending = 0
	for waiter := range e.waiters {
		waiter.finishReused(status, reason)
	}
	if done := e.onTerminal; done != nil {
		e.onTerminal = nil
		done()
	}
}

func (t *commandKernelTask) close(status string) {
	t.done, t.state.Status = true, status
	delete(t.owner.active, t.state.ID)
	if t.producer != nil {
		delete(t.producer.waiters, t)
		t.producer = nil
	}
	if t.index >= 0 {
		t.owner.result.Tasks[t.index] = t.state
	}
	if observe := t.owner.onTask; observe != nil {
		observe(t.state)
	}
}

func (t *commandKernelTask) finish(err error) bool {
	if t.producer != nil {
		return false // Only the producer may resolve a reused-read dependency.
	}
	status := "ok"
	var reason *UICommandError
	if err != nil {
		status = "failed"
		if errors.Is(err, context.Canceled) {
			status = "canceled"
		}
		reason = &UICommandError{Code: "task_failed", Message: err.Error()}
	}
	return t.finishResult(status, reason)
}

func (t *commandKernelTask) finishResult(status string, reason *UICommandError) bool {
	e := t.owner
	if t.done || t.producer != nil || e.applying || !e.checkContext() {
		return false
	}
	t.close(status)
	if t.state.Required {
		e.pending--
		if status == "canceled" {
			message := context.Canceled.Error()
			if reason != nil {
				message = reason.Message
			}
			e.cancel("canceled", message)
			return true
		}
		if reason != nil && e.result.Error == nil {
			e.result.Error = cloneKernelError(reason)
		}
	}
	e.finishIfReady()
	return true
}

// markFailure preserves domain error codes without letting a late callback
// rewrite a terminal outcome. Finishing the body/tasks still owns the barrier.
func (e *commandKernelExecution) markFailure(reason *UICommandError) bool {
	if e.applying || reason == nil || !e.checkContext() {
		return false
	}
	e.result.Error = cloneKernelError(reason)
	return true
}

func (e *commandKernelExecution) commit(live commandKernelGuard, effects []commandKernelEffect, apply func() UIStateToken) error {
	if e.sealed {
		return errCommandKernelClosed
	}
	return e.commitGuard(e.guard, live, effects, apply)
}

func (t *commandKernelTask) commit(live commandKernelGuard, effects []commandKernelEffect, apply func() UIStateToken) error {
	if t.done || t.producer != nil || !t.state.Required {
		return errCommandKernelClosed
	}
	return t.owner.commitGuard(t.guard, live, effects, apply)
}

// apply is a prepared, non-failing model swap on the UI thread. All validation
// happens first. It must not reenter command execution or perform blocking I/O.
// apply returns the token captured after the swap, not a pre-write/query token.
func (e *commandKernelExecution) commitGuard(expected, live commandKernelGuard, effects []commandKernelEffect, apply func() UIStateToken) error {
	if e.applying || !e.checkContext() {
		return errCommandKernelClosed
	}
	if !expected.matches(live) {
		e.cancel("superseded", "command target or request generation changed")
		return errCommandKernelClosed
	}
	if apply == nil || len(effects) == 0 {
		return fmt.Errorf("a commit requires prepared state and actual effects")
	}
	receipt := commandKernelReceipt{ExecutionID: e.result.ExecutionID, Sequence: uint64(len(e.result.Receipts) + 1), Effects: slices.Clone(effects)}
	for i, effect := range receipt.Effects {
		if err := e.requireEffects(effect.Kind); err != nil {
			return err
		}
		if effect.Kind == "" || effect.Before.Owner != expected.Owner || effect.After.Owner != expected.Owner {
			return fmt.Errorf("effect kind or owner does not match guarded state")
		}
		receipt.Effects[i] = effect.clone()
	}
	e.applying = true
	defer func() { e.applying = false }()
	receipt.CommittedToken = apply()
	e.result.Receipts = append(e.result.Receipts, receipt)
	if observe := e.onReceipt; observe != nil {
		observe(receipt.clone())
	}
	// A successful publication can have application-level consequences (e.g.
	// dismissing its source panel). These use the same root execution but a
	// separate explicit owner guard, after the primary swap has finished.
	e.applying = false
	if coordinate := e.afterCommit; coordinate != nil {
		coordinate()
	}
	return nil
}

// Reuse only an original, already launched execution with the exact same
// target/guard/Binding. Reuse is one level, bounded, and cannot form a cycle.
// The producer retains task/Effect ownership, including its continuations.
func (e *commandKernelExecution) reuseRead(producer *commandKernelExecution) (*commandKernelTask, error) {
	if e.sealed || e.applying || e.reused || !e.checkContext() {
		return nil, errCommandKernelClosed
	}
	if producer == nil || producer == e || !producer.sealed || producer.reused ||
		e.result.CommandID != producer.result.CommandID || !e.result.Target.equal(producer.result.Target) || e.binding != producer.binding ||
		!e.guard.matches(producer.guard) || !producer.guard.matches(e.guard) {
		return nil, fmt.Errorf("read reuse requires the original matching execution")
	}
	if len(producer.waiters) >= commandKernelReuseLimit {
		return nil, fmt.Errorf("too many readers waiting for the same execution")
	}
	t, err := e.beginTask("reused-read", e.guard, true)
	if err != nil {
		return nil, err
	}
	e.reused = true
	t.producer, t.state.ReusedExecutionID = producer, producer.result.ExecutionID
	if t.index >= 0 {
		e.result.Tasks[t.index] = t.state
	}
	producer.waiters[t] = struct{}{}
	if !producer.running() {
		t.finishReused(producer.result.Status, producer.result.Error)
	}
	return t, nil
}

func (t *commandKernelTask) finishReused(status string, reason *UICommandError) {
	if t.producer == nil || t.done {
		return
	}
	delete(t.producer.waiters, t)
	t.producer = nil
	if status == "completed" {
		status = "ok"
	}
	t.finishResult(status, reason)
}

// Check declared effect capability before an external save as well as before a
// model swap. It is pure: it neither publishes nor settles the original root.
func (e *commandKernelExecution) requireEffects(kinds ...string) error {
	for _, kind := range kinds {
		if e.effectContract != nil && !e.effectContract.allowsEffect(kind) {
			return fmt.Errorf("effect %s is absent from command %s contract %s", kind, e.result.CommandID, e.effectContract.ID)
		}
	}
	return nil
}
