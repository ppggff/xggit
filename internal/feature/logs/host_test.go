package logs

import (
	"context"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
)

// fakeHost keeps the work that was started until a test takes it with next.
type fakeHost struct {
	engine  Engine
	store   *diagnostic.Store
	env     Environment
	exports cmdexec.Slot
	closing bool
	raised  []bool // whether each opening came from the operation history
	work    []func() func()
	commits func()         // runs when a command is about to record a change
	result  cmdexec.Result // of the last command, as its work has left it
}

func (h *fakeHost) Closing() bool                    { return h.closing }
func (h *fakeHost) Run() string                      { return "run" }
func (h *fakeHost) Text(key string) string           { return key }
func (h *fakeHost) StateToken() cmdkernel.StateToken { return cmdkernel.StateToken{} }
func (h *fakeHost) Logs() *Engine                    { return &h.engine }
func (h *fakeHost) Store() *diagnostic.Store         { return h.store }
func (h *fakeHost) Environment() Environment         { return h.env }
func (h *fakeHost) Exports() *cmdexec.Slot           { return &h.exports }
func (h *fakeHost) Post(do func())                   { do() }

func (h *fakeHost) Raise(_ *cmdexec.Execution, linked bool) { h.raised = append(h.raised, linked) }

func (h *fakeHost) CommandWork() feature.CommandWork { return h }

func (h *fakeHost) Answer(e *cmdexec.Execution) feature.Answer {
	return answer{h, e, func() bool { return true }}
}

func (h *fakeHost) begin(slot *cmdexec.Slot) (context.Context, func() bool) {
	ctx, cancel := context.WithCancel(context.Background())
	slot.Seq++
	slot.Busy, slot.Cancel = true, cancel
	seq := slot.Seq
	return ctx, func() bool { return slot.Seq == seq }
}

// Worker publishes only while the target of the command is what it was.
func (h *fakeHost) Worker(e *cmdexec.Execution, slot *cmdexec.Slot) func(feature.Work) {
	return func(w feature.Work) {
		ctx, latest := h.begin(slot)
		target, _ := cmdexec.IntentAs[feature.Reader](e)
		seq := slot.Seq
		guard := target.TaskGuard(seq)
		live := func() bool { return latest() && reflect.DeepEqual(target.TaskGuard(seq), guard) }
		h.work = append(h.work, func() func() {
			publish, _ := w.Do(ctx)
			return func() {
				if !live() {
					return
				}
				slot.Busy = false
				publish(answer{h, e, live})
			}
		})
	}
}

func (h *fakeHost) Background(_ string, slot *cmdexec.Slot, do func(context.Context) (func(), error)) {
	ctx, latest := h.begin(slot)
	h.work = append(h.work, func() func() {
		publish, _ := do(ctx)
		return func() {
			if latest() {
				slot.Busy = false
				publish()
			}
		}
	})
}

// next does the oldest work and returns what installs its result.
func (h *fakeHost) next(t *testing.T) func() {
	t.Helper()
	if len(h.work) == 0 {
		t.Fatal("nothing was started")
	}
	do := h.work[0]
	h.work = h.work[1:]
	return do()
}

type answer struct {
	h    *fakeHost
	e    *cmdexec.Execution
	live func() bool
}

func (a answer) Request() string { return a.e.Result.RequestID }
func (a answer) Live() bool      { return a.live() }
func (a answer) Commit(effects []cmdkernel.Effect, apply func()) error {
	if a.h.commits != nil {
		a.h.commits()
	}
	if !a.live() {
		return context.Canceled
	}
	return a.e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
		apply()
		return cmdkernel.StateToken{}
	})
}
func (a answer) Report(data any) { a.e.Result.Data = data; a.h.result.Data = data }
func (a answer) Fail(code, message string) {
	a.h.result.Error = &cmdkernel.Error{Code: code, Message: message}
}
func (a answer) FailContent(code, message string) { a.Fail(code, message) }
func (a answer) FailWork(code, message string)    { a.Fail(code, message) }
func (a answer) Cancel(code, message string)      { a.Fail(code, message) }

// offer prepares a command of the feature as the application does.
func (h *fakeHost) offer(id, arguments string) (feature.Prepared[Host], bool, error) {
	for _, c := range Feature().Commands {
		if c.Definition().ID == id {
			v, err := c.Prepare(h, []byte(arguments))
			return v, true, err
		}
	}
	panic("no command " + id)
}

// prepare returns the start of a command, which has not changed anything yet.
func (h *fakeHost) prepare(id, arguments string) (feature.Intent[Host], *cmdexec.Execution, error) {
	v, _, err := h.offer(id, arguments)
	if err != nil {
		return nil, nil, err
	}
	e, err := h.start(id, v.Intent)
	return v.Intent, e, err
}

func (h *fakeHost) start(id string, v feature.Intent[Host]) (*cmdexec.Execution, error) {
	s, err := v.Start(h)
	if err != nil {
		return nil, err
	}
	result := cmdexec.Result{RequestID: "request-" + id, CommandID: id}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: id, Target: s.Target, Guard: s.Guard})
	if err != nil {
		return nil, err
	}
	k.OnTerminal = s.Release
	return cmdexec.New(result, k, v), nil
}

func (h *fakeHost) execution(t *testing.T, id string, v feature.Intent[Host]) *cmdexec.Execution {
	t.Helper()
	e, err := h.start(id, v)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func (h *fakeHost) run(t *testing.T, id, arguments string) *cmdexec.Execution {
	t.Helper()
	h.result = cmdexec.Result{}
	v, e, err := h.prepare(id, arguments)
	if err == nil {
		err = v.Apply(h, e)
	}
	if err != nil {
		t.Fatal(id, err)
	}
	return e
}

func (h *fakeHost) kinds(e *cmdexec.Execution) []string {
	kinds := []string{}
	for _, r := range e.Kernel.Snapshot().Receipts {
		for _, effect := range r.Effects {
			kinds = append(kinds, effect.Kind)
		}
	}
	return kinds
}

func (h *fakeHost) entries() []diagnostic.Entry {
	run, now := h.store.Run(), time.Now()
	return []diagnostic.Entry{
		{Run: "older", ID: 1, Repository: "repo-1", Kind: "app", Operation: "load-file", Started: now.Add(-time.Hour), Result: "interrupted"},
		{Run: run, ID: 1, Repository: "repo-1", Kind: "app", Operation: "load-history", Started: now, Result: "ok", ActionID: "action-A"},
		{Run: run, ID: 2, Parent: 1, Repository: "repo-1", Kind: "git", Operation: "log", Started: now, Result: "ok", ActionID: "action-A", Detail: &diagnostic.Detail{Executable: "git", Args: []string{"log", "sensitive-argument"}, Stdout: []byte("Alpha alpha\nAlpha other\n"), Stderr: []byte{'e', 0, 255}}},
		{Run: run, ID: 3, Repository: "repo-2", Kind: "git", Operation: "show", Started: now, Result: "timeout"},
	}
}

// fixture is an open console that shows four records of two runs.
func fixture(t *testing.T) *fakeHost {
	t.Helper()
	h := &fakeHost{store: diagnostic.New(), env: Environment{Window: true, Clipboard: true, Repository: func() string { return "no repository" }}}
	store := h.store
	t.Cleanup(func() { store.Close(context.Background()) })
	l := &h.engine
	l.State.console.Open, l.State.console.Source, l.State.initialized = true, "all", true
	l.Adopt(NewSnapshot(h.store.Run(), nil, h.entries()))
	return h
}

// replace puts another session of the console in the place of the one shown.
func (h *fakeHost) replace() { h.engine.State.console.Epoch++ }

func (h *fakeHost) key(id string) string { return h.store.Run() + "/" + id }

func TestCommandsWaitForWhatTheyNeed(t *testing.T) {
	for id, set := range map[string]func(h *fakeHost){
		openCommand:                func(h *fakeHost) { h.env.Window = false },
		refreshCommand:             func(h *fakeHost) { h.engine.task.Busy = true },
		cleanCommand:               func(h *fakeHost) { h.env.Window = false },
		copyCommand:                func(h *fakeHost) { h.env.Clipboard = false },
		exportCommand:              func(h *fakeHost) { h.env.Saving = true },
		"diagnostics.filter":       func(h *fakeHost) { h.engine.State = h.engine.State.Closed() },
		"diagnostics.wrap":         func(h *fakeHost) { h.engine.record.loaded = false },
		"diagnostics.find":         func(h *fakeHost) { h.engine.record.loaded = false },
		"diagnostics.section":      func(h *fakeHost) { h.engine.State.console.Detail.Open = false },
		"diagnostics.detail.close": func(h *fakeHost) { h.engine.State.console.Detail.Open = false },
		"diagnostics.operations":   func(h *fakeHost) { h.engine.State.console.FromOperations = false },
	} {
		h := opened(t)
		h.engine.State.console.FromOperations = true
		if reason := h.engine.Unavailable(h, id); reason != "" {
			t.Fatal(id, reason)
		}
		if set(h); h.engine.Unavailable(h, id) == "" {
			t.Fatal("offered", id)
		}
	}
	h := opened(t)
	h.engine.task.Busy = true
	if h.engine.Unavailable(h, cleanCommand) == "" {
		t.Fatal("offered to clean while the store is read")
	}
}
