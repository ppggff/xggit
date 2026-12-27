// Package featuretest carries out the commands of a feature in its tests,
// without the application.
package featuretest

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Host does what the application does for any command. The host of a test embeds
// it. Work that a command starts waits until the test takes it with Next.
type Host struct {
	Closes   bool
	Result   cmdexec.Result // of the last command, as its work has left it
	Canceled bool
	Unasked  string // the name of the last work that belongs to no command

	work     []func() func()
	current  *cmdexec.Task // whose result is being installed
	requests int
}

func (h *Host) Closing() bool                    { return h.Closes }
func (h *Host) Run() string                      { return "run" }
func (h *Host) Text(key string) string           { return key }
func (h *Host) StateToken() cmdkernel.StateToken { return cmdkernel.StateToken{} }
func (h *Host) Post(do func())                   { do() }

func (h *Host) CommandWork() feature.CommandWork { return h }

func (h *Host) Answer(e *cmdexec.Execution) feature.Answer {
	return answer{h: h, e: e, live: e.Kernel.CheckContext}
}

func begin(slot *cmdexec.Slot) (context.Context, func() bool) {
	ctx, cancel := context.WithCancel(context.Background())
	slot.Seq++
	slot.Busy, slot.Cancel, slot.Err = true, cancel, ""
	seq := slot.Seq
	return ctx, func() bool { return slot.Busy && slot.Seq == seq }
}

// Worker publishes only while the target of the command is what it was.
func (h *Host) Worker(e *cmdexec.Execution, slot *cmdexec.Slot) func(feature.Work) {
	return func(w feature.Work) {
		ctx, latest := begin(slot)
		start := e.Kernel.BeginTask
		if h.current != nil {
			start = h.current.Kernel.ContinueTask
		}
		seq := slot.Seq
		guard := func() cmdkernel.Guard {
			if target, ok := cmdexec.IntentAs[feature.Reader](e); ok {
				return target.TaskGuard(seq)
			}
			return cmdkernel.Guard{}
		}
		live := func() bool { return latest() && !reflect.DeepEqual(guard(), feature.Gone()) }
		if !live() {
			panic(w.Name + " starts without its target")
		}
		task, err := start(w.Name, guard(), true)
		if err != nil {
			panic(err)
		}
		command := &cmdexec.Task{Execution: e, Kernel: task, Index: -1, Kind: w.Name, Slot: slot, Generation: slot.Seq}
		slot.Command = command
		h.work = append(h.work, func() func() {
			publish, err := w.Do(ctx)
			return func() {
				if !live() {
					command.Finish("canceled")
					return
				}
				slot.Busy = false
				if done := slot.OnResult; done != nil {
					slot.OnResult = nil
					done(err)
				}
				result := "ok"
				defer func() { command.Finish(result) }()
				if err != nil {
					result, slot.Err = "failed", err.Error()
					defer answer{h: h, e: e}.Fail("task_failed", err.Error())
				}
				if publish == nil {
					return
				}
				h.current = command
				defer func() { h.current = nil }()
				publish(answer{h, e, func() bool { return h.Result.Error == nil }, func(effects []cmdkernel.Effect, apply func() cmdkernel.StateToken) error {
					return task.Commit(guard(), effects, apply)
				}})
			}
		})
	}
}

// Background keeps work that belongs to no command among the other.
func (h *Host) Background(name string, slot *cmdexec.Slot, do func(context.Context) (func(), error)) {
	h.Unasked = name
	ctx, latest := begin(slot)
	h.work = append(h.work, func() func() {
		publish, err := do(ctx)
		return func() {
			if !latest() {
				return
			}
			slot.Busy = false
			if err != nil {
				slot.Err = err.Error()
				return
			}
			publish()
		}
	})
}

// Next does the oldest work and returns what installs its result.
func (h *Host) Next(t *testing.T) func() {
	t.Helper()
	if len(h.work) == 0 {
		t.Fatal("nothing was started")
	}
	do := h.work[0]
	h.work = h.work[1:]
	return do()
}

// Waiting is how much work has been started and not taken.
func (h *Host) Waiting() int { return len(h.work) }

// Finish does all work, and what follows from it.
func (h *Host) Finish(t *testing.T) {
	t.Helper()
	for len(h.work) > 0 {
		h.Next(t)()
	}
}

type answer struct {
	h    *Host
	e    *cmdexec.Execution
	live func() bool

	commit func([]cmdkernel.Effect, func() cmdkernel.StateToken) error // for work
}

func (a answer) Request() string { return a.e.Result.RequestID }
func (a answer) Live() bool      { return a.live() }
func (a answer) Commit(effects []cmdkernel.Effect, apply func()) error {
	install := func() cmdkernel.StateToken {
		apply()
		return cmdkernel.StateToken{}
	}
	if a.commit != nil {
		return a.commit(effects, install)
	}
	return a.e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, install)
}
func (a answer) Report(data any) { a.h.Result.Data = data }

func (a answer) Fail(code, message string) {
	a.h.Result.Error = &cmdkernel.Error{Code: code, Message: message}
	a.e.Fail(code, message)
}
func (a answer) FailContent(code, message string) { a.Fail(code, message) }
func (a answer) FailWork(code, message string)    { a.Fail(code, message) }
func (a answer) Cancel(code, message string) {
	a.h.Canceled = true
	a.h.Result.Error = &cmdkernel.Error{Code: code, Message: message}
	a.e.Kernel.Cancel(code, message)
}

// Commands runs the commands of one feature.
type Commands[H feature.Host] struct {
	Feature feature.Feature[H]
	Host    H
	Base    *Host // that Host embeds
}

func (c Commands[H]) Prepare(id, arguments string) (feature.Intent[H], error) {
	for _, command := range c.Feature.Commands {
		if command.Definition().ID == id {
			v, err := command.Prepare(c.Host, []byte(arguments))
			return v.Intent, err
		}
	}
	panic("no command " + id)
}

// Start begins a command that has been prepared.
func (c Commands[H]) Start(t *testing.T, id string, v feature.Intent[H]) *cmdexec.Execution {
	t.Helper()
	s, err := v.Start(c.Host)
	if err != nil {
		t.Fatal(id, err)
	}
	return c.Base.Begin(t, id, s, v)
}

// Begin gives the execution of a command.
func (h *Host) Begin(t *testing.T, id string, s feature.Start, intent any) *cmdexec.Execution {
	t.Helper()
	h.requests++
	h.Result, h.Canceled = cmdexec.Result{}, false
	result := cmdexec.Result{RequestID: id + strings.Repeat("+", h.requests), CommandID: id, Target: &s.Target}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: id, Target: s.Target, Guard: s.Guard})
	if err != nil {
		t.Fatal(id, err)
	}
	k.OnTerminal = s.Release
	return cmdexec.New(result, k, intent)
}

// Run carries out a command. Its work waits for Next.
func (c Commands[H]) Run(t *testing.T, id, arguments string) *cmdexec.Execution {
	t.Helper()
	v, err := c.Prepare(id, arguments)
	if err != nil {
		t.Fatal(id, arguments, err)
	}
	e := c.Start(t, id, v)
	if err := v.Apply(c.Host, e); err != nil {
		t.Fatal(id, arguments, err)
	}
	e.Kernel.FinishBody(nil)
	return e
}

func (c Commands[H]) Refuses(t *testing.T, id, arguments, reason string) {
	t.Helper()
	if v, err := c.Prepare(id, arguments); err == nil || !strings.Contains(err.Error(), reason) {
		t.Errorf("%s %s: got %v %v, want %q", id, arguments, v, err, reason)
	}
}

// Failed checks how the last command has ended; "" is without an error.
func (h *Host) Failed(t *testing.T, code string, canceled bool) {
	t.Helper()
	got := ""
	if h.Result.Error != nil {
		got = h.Result.Error.Code
	}
	if got != code || h.Canceled != canceled {
		t.Errorf("ended with %q %+v, canceled %t", got, h.Result.Error, h.Canceled)
	}
}

// Effects are what a command has done so far.
func Effects(e *cmdexec.Execution) []cmdkernel.Effect {
	var all []cmdkernel.Effect
	for _, r := range e.Kernel.Snapshot().Receipts {
		all = append(all, r.Effects...)
	}
	return all
}

func ExpectKinds(t *testing.T, e *cmdexec.Execution, want ...string) {
	t.Helper()
	var kinds []string
	for _, effect := range Effects(e) {
		kinds = append(kinds, effect.Kind)
	}
	if !slices.Equal(kinds, want) {
		t.Errorf("effects %v, want %v", kinds, want)
	}
}
