package connections

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// fakeHost keeps the work that was started until a test takes it with next.
type fakeHost struct {
	engine     Engine
	settings   fakeSettings
	catalog    fakeCatalog
	closing    bool
	windowless bool
	bindError  error
	browser    func(string) error
	work       []func() func()
	background string
	current    *cmdexec.Task  // whose result is being installed
	result     cmdexec.Result // of the last command, as its work has left it
	canceled   bool
	requests   int
}

func (h *fakeHost) Closing() bool                    { return h.closing }
func (h *fakeHost) Run() string                      { return "run" }
func (h *fakeHost) Text(key string) string           { return key }
func (h *fakeHost) StateToken() cmdkernel.StateToken { return cmdkernel.StateToken{} }
func (h *fakeHost) Post(do func())                   { do() }
func (h *fakeHost) Connections() *Engine             { return &h.engine }
func (h *fakeHost) Settings() Settings               { return &h.settings }
func (h *fakeHost) Catalog() Catalog                 { return &h.catalog }
func (h *fakeHost) Windowed() bool                   { return !h.windowless }
func (h *fakeHost) Browser() func(string) error      { return h.browser }

func (h *fakeHost) Bind(e gitread.Executor) (*gitread.Binding, error) {
	return gitread.NewBinding(e), h.bindError
}

func (h *fakeHost) Answer(e *cmdexec.Execution) feature.Answer {
	return answer{h, e, func() bool { return true }}
}

func (h *fakeHost) begin(slot *cmdexec.Slot) (context.Context, func() bool) {
	ctx, cancel := context.WithCancel(context.Background())
	slot.Seq++
	slot.Busy, slot.Cancel, slot.Err = true, cancel, ""
	seq := slot.Seq
	return ctx, func() bool { return slot.Busy && slot.Seq == seq }
}

// Worker publishes only while the target of the command is what it was.
func (h *fakeHost) Worker(e *cmdexec.Execution, slot *cmdexec.Slot) func(feature.Work) {
	return func(w feature.Work) {
		ctx, latest := h.begin(slot)
		begin := e.Kernel.BeginTask
		if h.current != nil {
			begin = h.current.Kernel.ContinueTask
		}
		task, err := begin(w.Name, cmdkernel.Guard{}, true)
		if err != nil {
			panic(err)
		}
		command := &cmdexec.Task{Execution: e, Kernel: task, Index: -1, Kind: w.Name, Slot: slot, Generation: slot.Seq}
		slot.Command = command
		target, _ := cmdexec.IntentAs[feature.Reader](e)
		seq := slot.Seq
		live := func() bool { return latest() && !reflect.DeepEqual(target.TaskGuard(seq), feature.Gone()) }
		if !live() {
			panic(w.Name + " starts without its target")
		}
		h.work = append(h.work, func() func() {
			publish, err := w.Do(ctx)
			return func() {
				if !live() {
					command.Finish("canceled")
					return
				}
				defer command.Finish("ok")
				slot.Busy = false
				if err != nil {
					slot.Err = err.Error()
					answer{h, e, nil}.Fail("task_failed", err.Error())
					return
				}
				h.current = command
				defer func() { h.current = nil }()
				publish(answer{h, e, func() bool { return h.result.Error == nil }})
			}
		})
	}
}

func (h *fakeHost) Background(name string, slot *cmdexec.Slot, do func(context.Context) (func(), error)) {
	h.background = name
	ctx, latest := h.begin(slot)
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

func (h *fakeHost) finish(t *testing.T) {
	t.Helper()
	for len(h.work) > 0 {
		h.next(t)()
	}
}

type answer struct {
	h    *fakeHost
	e    *cmdexec.Execution
	live func() bool
}

func (a answer) Request() string { return a.e.Result.RequestID }
func (a answer) Live() bool      { return a.live() }
func (a answer) Commit(effects []cmdkernel.Effect, apply func()) error {
	return a.e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
		apply()
		return cmdkernel.StateToken{}
	})
}
func (a answer) Report(data any) { a.h.result.Data = data }

func (a answer) Fail(code, message string) {
	a.h.result.Error = &cmdkernel.Error{Code: code, Message: message}
	a.e.Fail(code, message)
}
func (a answer) FailContent(code, message string) { a.Fail(code, message) }
func (a answer) FailWork(code, message string)    { a.Fail(code, message) }
func (a answer) Cancel(code, message string) {
	a.h.canceled = true
	a.h.result.Error = &cmdkernel.Error{Code: code, Message: message}
	a.e.Kernel.Cancel(code, message)
}

// fakeSettings are the saved settings and the window that edits them.
type fakeSettings struct {
	git     string
	other   string // any other setting
	form    SettingsForm
	servers map[string]gitread.SSHConfig
	refuses error
	writes  int
}

func (s *fakeSettings) Git() string                           { return s.git }
func (s *fakeSettings) Key() string                           { return "applied:" + s.git + s.other }
func (s *fakeSettings) Form() SettingsForm                    { return s.form }
func (s *fakeSettings) Servers() map[string]gitread.SSHConfig { return s.servers }

func (s *fakeSettings) SaveGit(executable string) (Written, error) {
	if s.refuses != nil {
		return Written{}, s.refuses
	}
	s.writes++
	return Written{Key: "applied:" + executable + s.other, Install: func() { s.git = executable }}, nil
}

func (s *fakeSettings) SaveServers(servers map[string]gitread.SSHConfig) (func(), error) {
	if s.refuses != nil {
		return nil, s.refuses
	}
	s.writes++
	return func() { s.servers = servers }, nil
}

// fakeCatalog is a catalog on disk, and a window in which one draft is typed.
type fakeCatalog struct {
	store       *repocatalog.Store
	unavailable string
	slot        cmdexec.Slot
	open, shown bool
	draft       string
	fromWindow  bool
	refuses     error
	settled     []Settlement
	changes     bool // the window changes when a profile settles
	settling    func()
}

func (c *fakeCatalog) Store() *repocatalog.Store { return c.store }
func (c *fakeCatalog) Unavailable() string       { return c.unavailable }
func (c *fakeCatalog) Slot() *cmdexec.Slot       { return &c.slot }
func (c *fakeCatalog) Token() string             { return "panel:" + c.draft }
func (c *fakeCatalog) Verifying(fromWindow bool) { c.fromWindow = fromWindow }

func (c *fakeCatalog) Editing(kind, target string) Editing {
	return Editing{Open: c.open, Shown: c.open && c.shown, Key: kind + target + c.draft}
}

func (c *fakeCatalog) SyncGit(executable string) (before, after repocatalog.Catalog, err error) {
	before = c.store.Snapshot()
	if c.refuses != nil {
		return before, before, c.refuses
	}
	if before.Executions[repocatalog.LocalDefaultExecution].Git == executable {
		return before, before, nil
	}
	err = c.store.Update(before.Revision, nil, func(c *repocatalog.Catalog) error { return c.SetApplicationGit(executable) })
	return before, c.store.Snapshot(), err
}

func (c *fakeCatalog) Settle(v Settlement) ([]cmdkernel.Effect, func()) {
	c.settled = append(c.settled, v)
	if c.settling != nil {
		c.settling()
	}
	if !c.changes {
		return nil, func() {}
	}
	return []cmdkernel.Effect{{Kind: "catalog.panel.changed"}}, func() { c.draft = "" }
}

func newHost(t *testing.T) *fakeHost {
	t.Helper()
	store, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	h := &fakeHost{catalog: fakeCatalog{store: store}}
	t.Cleanup(func() { h.engine.Stop(); h.catalog.slot.Stop() })
	return h
}

// edit changes the catalog as another command does.
func (h *fakeHost) edit(t *testing.T, change func(*repocatalog.Catalog) error) {
	t.Helper()
	if err := h.catalog.store.Update(h.catalog.store.Revision(), nil, change); err != nil {
		t.Fatal(err)
	}
}

func (h *fakeHost) prepare(id, arguments string) (feature.Intent[Host], error) {
	for _, c := range Feature().Commands {
		if c.Definition().ID == id {
			v, err := c.Prepare(h, []byte(arguments))
			return v.Intent, err
		}
	}
	panic("no command " + id)
}

func (h *fakeHost) start(t *testing.T, id string, v feature.Intent[Host]) *cmdexec.Execution {
	t.Helper()
	s, err := v.Start(h)
	if err != nil {
		t.Fatal(id, err)
	}
	h.requests++
	h.result, h.canceled = cmdexec.Result{}, false
	result := cmdexec.Result{RequestID: id + strings.Repeat("+", h.requests), CommandID: id, Target: &s.Target}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: id, Target: s.Target, Guard: s.Guard})
	if err != nil {
		t.Fatal(id, err)
	}
	k.OnTerminal = s.Release
	return cmdexec.New(result, k, v)
}

// run starts a command. Its work waits for next.
func (h *fakeHost) run(t *testing.T, id, arguments string) *cmdexec.Execution {
	t.Helper()
	v, err := h.prepare(id, arguments)
	if err != nil {
		t.Fatal(id, err)
	}
	e := h.start(t, id, v)
	if err := v.Apply(h, e); err != nil {
		t.Fatal(id, err)
	}
	e.Kernel.FinishBody(nil)
	return e
}

func (h *fakeHost) refuses(t *testing.T, id, arguments, reason string) {
	t.Helper()
	if v, err := h.prepare(id, arguments); err == nil || !strings.Contains(err.Error(), reason) {
		t.Errorf("%s %s: got %v %v, want %q", id, arguments, v, err, reason)
	}
}

func (h *fakeHost) failed(t *testing.T, code string, canceled bool) {
	t.Helper()
	got := ""
	if h.result.Error != nil {
		got = h.result.Error.Code
	}
	if got != code || h.canceled != canceled {
		t.Errorf("ended with %q %+v, canceled %t", got, h.result.Error, h.canceled)
	}
}

func effects(e *cmdexec.Execution) []cmdkernel.Effect {
	var all []cmdkernel.Effect
	for _, r := range e.Kernel.Snapshot().Receipts {
		all = append(all, r.Effects...)
	}
	return all
}

func expectKinds(t *testing.T, e *cmdexec.Execution, want ...string) {
	t.Helper()
	var kinds []string
	for _, effect := range effects(e) {
		kinds = append(kinds, effect.Kind)
	}
	if !slices.Equal(kinds, want) {
		t.Errorf("effects %v, want %v", kinds, want)
	}
}

// gitProgram is a program that says it is Git, in a version of its own.
func gitProgram(t *testing.T, version string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "git "+version)
	if err := os.WriteFile(file, []byte("#!/bin/sh\necho git version "+version+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return file
}

// useFakeSSH puts an ssh on PATH that runs its command on this computer, except
// for hosts that are down.
func useFakeSSH(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in *down*) echo unreachable >&2; exit 255;; esac\nfor last do :; done\nexec /bin/sh -c \"$last\"\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func (h *fakeHost) window(open bool, address connectionform.Address) {
	h.engine.State = h.engine.State.WithWindow(Form{Open: open, Address: address}, h.engine.State.Session()+1)
}

var errDisk = errors.New("disk is full")

func sameServers(a, b map[string]gitread.SSHConfig) bool { return maps.Equal(a, b) }

func decode[T any](t *testing.T, arguments string) (v T) {
	t.Helper()
	if err := json.Unmarshal([]byte(arguments), &v); err != nil {
		t.Fatal(err)
	}
	return v
}
