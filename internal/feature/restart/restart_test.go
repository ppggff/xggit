package restart

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"xggit/internal/appexec"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/selfupdate"
)

// service plans as the system would and starts nothing.
type service struct {
	*appexec.Native
	launches int
	result   appexec.LaunchResult
	err      error
}

func (s *service) Launch(context.Context, appexec.Plan) (appexec.LaunchResult, error) {
	s.launches++
	return s.result, s.err
}

type loop struct {
	quits, relaunches int
	onQuit            func()
}

func (l *loop) OnQuit(do func()) func() {
	l.onQuit = do
	return func() { l.onQuit = nil }
}
func (l *loop) RequestQuit()                         { l.quits++ }
func (l *loop) RequestUpdateRelaunch(string, string) { l.relaunches++ }

type fakeHost struct {
	control         Controller
	env             Environment
	closing         bool
	undos           int
	checkpoint, set error
	task            *task
	service         *service
	loop            *loop
}

func (h *fakeHost) Closing() bool                    { return h.closing }
func (h *fakeHost) Run() string                      { return "run" }
func (h *fakeHost) Text(key string) string           { return key }
func (h *fakeHost) StateToken() cmdkernel.StateToken { return cmdkernel.StateToken{} }
func (h *fakeHost) Restarts() *Controller            { return &h.control }
func (h *fakeHost) Environment() Environment         { return h.env }
func (h *fakeHost) EndUndos() int                    { return h.undos }
func (h *fakeHost) SaveSettings() error              { return h.set }
func (h *fakeHost) Post(do func())                   { do() }
func (h *fakeHost) Checkpoint(token string) error {
	if h.checkpoint == nil {
		h.env.ResumeToken = token
	}
	return h.checkpoint
}
func (h *fakeHost) Task(*cmdexec.Execution) Task { return h.task }

// task is the command of the restart. Finishing it releases the restart.
type task struct {
	release  func()
	effects  []string
	done     Summary
	code     string
	err      error
	finished bool
}

func (t *task) Request() string { return "request" }
func (t *task) Live() bool      { return !t.finished }
func (t *task) Commit(effects []cmdkernel.Effect, apply func()) error {
	for _, effect := range effects {
		t.effects = append(t.effects, effect.Kind)
	}
	apply()
	return nil
}
func (t *task) Report(data any)                    { t.done = data.(Summary) }
func (t *task) Fail(code, message string)          { t.code, t.err = code, errors.New(message) }
func (t *task) FailContent(code, message string)   { t.Fail(code, message) }
func (t *task) FailWork(code, message string)      { t.Fail(code, message) }
func (t *task) Cancel(code, message string)        { t.Fail(code, message) }
func (t *task) Begin(string, uint64, string) error { return nil }
func (t *task) Running() bool                      { return !t.finished }
func (t *task) Context() context.Context           { return context.Background() }
func (t *task) Close()                             {}
func (t *task) Finish(code string, err error) {
	if t.finished = true; err != nil {
		t.code, t.err = code, err
	}
	t.release()
}

func fixture(t *testing.T) *fakeHost {
	t.Helper()
	native, err := appexec.NewNative(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, l := &service{Native: native, result: appexec.LaunchResult{Started: true, ProcessID: 4321}}, &loop{}
	h := &fakeHost{service: s, loop: l, env: Environment{Window: true, StateDir: native.Metadata().StateDir, Workspace: "workspace"}}
	h.control.Allow(NewAuthority(s, l))
	return h
}

// restart admits and applies app.restart.
func (h *fakeHost) restart(token string) error {
	prepared, err := Feature().Commands[0].Prepare(h, []byte(fmt.Sprintf(`{"projectionToken":%q}`, token)))
	if err != nil {
		return err
	}
	v := prepared.Intent
	s, err := v.Start(h)
	if err != nil {
		return err
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: "request", CommandID: "app.restart", Target: s.Target, Guard: s.Guard})
	if err != nil {
		return err
	}
	c := Feature().Commands[0].Definition().Outcomes.Result("app.restart", cmdkernel.ResultContract{})
	k.EffectContract = &c
	h.task = &task{release: func() { k.CancelCtx(); s.Release() }}
	return v.Apply(h, cmdexec.New(cmdexec.Result{CommandID: "app.restart", RequestID: "request"}, k, v))
}

// quit closes the application as the event loop does.
func (h *fakeHost) quit() error {
	if err := h.control.Closable(h); err != nil {
		return err
	}
	h.closing = true
	if err := h.control.Saved(nil); err != nil {
		return err
	}
	h.control.Shutdown()
	h.control.HandedOver()
	if h.loop.onQuit != nil {
		h.loop.onQuit()
	}
	return nil
}

var saved = []string{"app.restart.checkpoint.saved", "app.restart.settings.saved", "app.restart.quit.requested"}

func TestRestartStartsANewProcessAfterClosing(t *testing.T) {
	h := fixture(t)
	h.undos = 2
	before := h.control.Token(h)
	if err := h.restart("other"); err == nil {
		t.Fatal("a restart offered for another state began")
	}
	if err := h.restart(before); err != nil {
		t.Fatal(err)
	}
	if s := h.control.Status(h); !s.Pending || s.Phase != "requested" || s.RequestID != "request" || s.Token == before || h.loop.quits != 1 || h.service.launches != 0 {
		t.Fatal(s, h.loop, h.service.launches)
	}
	if h.control.Survives("request") || h.restart("") == nil {
		t.Fatal("a restart that has not closed anything goes on, or a second one began")
	}
	if err := h.quit(); err != nil {
		t.Fatal(err)
	}
	want := slices.Concat([]string{"app.restart.undo.cancel.requested"}, saved, []string{"app.restart.close.saved", "app.restart.workspace.released", "app.restart.process.created"})
	if d := h.task.done; !slices.Equal(h.task.effects, want) || d.ProcessID != 4321 || !d.ProcessStarted || !d.WorkspaceReleased || d.UndoCancelRequests != 2 || h.task.err != nil || h.service.launches != 1 {
		t.Fatal(h.task.effects, d, h.task.err)
	}
	if h.control.Pending() || h.loop.onQuit != nil || h.control.Survives("request") {
		t.Fatal("a finished restart is still held")
	}
}

func TestRestartGoesOnOnlyAsLongAsItsCommand(t *testing.T) {
	h := fixture(t)
	if err := h.restart(""); err != nil {
		t.Fatal(err)
	}
	h.closing = true
	if h.control.current.expire(); !h.control.Pending() {
		t.Fatal("closing took too long")
	}
	if err := h.control.Saved(nil); err != nil {
		t.Fatal(err)
	}
	h.control.Shutdown()
	if !h.control.Survives("request") || h.control.Survives("another") {
		t.Fatal("the wrong command goes on while the application closes")
	}
}

func TestRestartEndsWhereItCannotGoOn(t *testing.T) {
	failure := errors.New("disk full")
	for name, tc := range map[string]struct {
		before  func(*fakeHost)
		after   func(*fakeHost) error
		code    string
		effects int
	}{
		"checkpoint":        {before: func(h *fakeHost) { h.checkpoint = failure }, code: "restart_prepare_failed"},
		"settings":          {before: func(h *fakeHost) { h.set = failure }, code: "restart_prepare_failed", effects: 1},
		"other checkpoint":  {after: func(h *fakeHost) error { h.env.ResumeToken = "later"; return h.quit() }, code: "restart_target_changed", effects: 3},
		"another workspace": {after: func(h *fakeHost) error { h.env.Workspace = "other"; return h.quit() }, code: "restart_target_changed", effects: 3},
		"last save":         {after: func(h *fakeHost) error { h.closing = true; return h.control.Saved(failure) }, code: "restart_close_save_failed", effects: 3},
		"not saved":         {after: func(h *fakeHost) error { h.closing = true; h.control.Shutdown(); return failure }, code: "restart_close_contract_missing", effects: 3},
		"not released": {after: func(h *fakeHost) error {
			h.closing = true
			err := h.control.Saved(nil)
			h.control.Shutdown()
			h.loop.onQuit()
			return errors.Join(err, failure)
		}, code: "restart_close_contract_missing", effects: 4},
		"not started": {before: func(h *fakeHost) { h.service.err, h.service.result = failure, appexec.LaunchResult{} },
			after: func(h *fakeHost) error { return errors.Join(h.quit(), failure) }, code: "restart_launch_failed", effects: 5},
		"refused": {after: func(h *fakeHost) error { h.control.current.expire(); return failure }, code: "restart_quit_not_completed", effects: 3},
		"unclear": {before: func(h *fakeHost) { h.service.result.Started = false },
			after: func(h *fakeHost) error { return errors.Join(h.quit(), failure) }, code: "restart_launch_failed", effects: 5},
		"no process": {before: func(h *fakeHost) { h.service.result = appexec.LaunchResult{} },
			after: func(h *fakeHost) error { return errors.Join(h.quit(), failure) }, code: "restart_launch_failed", effects: 5},
	} {
		t.Run(name, func(t *testing.T) {
			h := fixture(t)
			if tc.before != nil {
				tc.before(h)
			}
			err := h.restart("")
			if tc.after != nil {
				if err != nil {
					t.Fatal(err)
				}
				err = tc.after(h)
			}
			if err == nil || h.task.code != tc.code || len(h.task.effects) != tc.effects || h.control.Pending() || h.loop.onQuit != nil {
				t.Fatal(err, h.task.code, h.task.effects)
			}
			if name != "not started" && name != "unclear" && name != "no process" && h.service.launches != 0 {
				t.Fatal("a new process was started")
			}
		})
	}
}

func TestRestartLeavesAnArmedUpdateToTheEventLoop(t *testing.T) {
	h := fixture(t)
	target := filepath.Join(t.TempDir(), "owned.app")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	m, err := selfupdate.Open(target, h.env.StateDir, "test.xggit", "1.0.0", "darwin-test")
	if err != nil {
		t.Fatal(err)
	}
	h.env.Update = Update{Manager: m, Transaction: selfupdate.Transaction{ID: "t", Version: "1.1.0", Phase: "staged"}, Armed: true}
	if err := h.restart(""); err != nil {
		t.Fatal(err)
	}
	if h.loop.relaunches != 1 || h.loop.quits != 0 || h.task.done.TargetVersion != "1.1.0" || h.task.done.UpdateTransactionID != "t" {
		t.Fatal(h.loop, h.task.done)
	}
	h.closing = true
	if err := h.control.Saved(nil); err != nil {
		t.Fatal(err)
	}
	h.control.Shutdown()
	m.Close() // quitting closes it, which is not another update
	h.control.HandedOver()
	h.loop.onQuit()
	if h.task.err != nil || !h.task.finished || h.service.launches != 0 || h.task.done.ProcessStarted || !h.task.done.WorkspaceReleased {
		t.Fatal(h.task.err, h.task.done)
	}
}

// Only quitting may close the manager that the restart was admitted with.
func TestRestartEndsWhenItsUpdateManagerIsClosedEarly(t *testing.T) {
	h := fixture(t)
	target := filepath.Join(t.TempDir(), "owned.app")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	m, err := selfupdate.Open(target, h.env.StateDir, "test.xggit", "1.0.0", "darwin-test")
	if err != nil {
		t.Fatal(err)
	}
	h.env.Update = Update{Manager: m}
	if err := h.restart(""); err != nil {
		t.Fatal(err)
	}
	m.Close()
	if err := h.quit(); err == nil || h.task.code != "restart_target_changed" || h.service.launches != 0 {
		t.Fatal(err, h.task.code)
	}
}

func TestUnavailableNamesWhatIsMissing(t *testing.T) {
	staged := selfupdate.Transaction{ID: "t", Version: "9.9.9", Phase: "staged"}
	for want, change := range map[string]func(*fakeHost){
		"":       func(*fakeHost) {},
		"应用正在关闭": func(h *fakeHost) { h.closing = true },
		"上次更新尚未完成，请先退出应用并运行恢复工具": func(h *fakeHost) { h.env.Update.Transaction = staged },
		"请等待更新健康确认结束":            func(h *fakeHost) { h.env.Update.Confirming = true },
		"请等待安装结束，或先取消下载":         func(h *fakeHost) { h.env.Update.Installing = true },
		"会话状态存储不可用，当前窗口已保留":      func(h *fakeHost) { h.env.Workspace = nil },
		"缺少原应用重启执行器":             func(h *fakeHost) { h.control.Allow(nil) },
		"why":                    func(h *fakeHost) { h.control.Allow(nil); h.control.Refuse("why") },
		"此命令需要应用窗口":              func(h *fakeHost) { h.env.Window = false },
	} {
		h := fixture(t)
		if change(h); h.control.Unavailable(h) != want {
			t.Error(want, h.control.Unavailable(h))
		}
		if want != "" && h.restart("") == nil {
			t.Error("restarted although", want)
		}
	}
}

func TestClosingWithoutARestart(t *testing.T) {
	h := fixture(t)
	failure := errors.New("disk full")
	if h.control.Closable(h) != nil || h.control.Saved(nil) != nil || h.control.Saved(failure) != failure {
		t.Fatal("an ordinary quit was refused or lost its error")
	}
	h.control.Shutdown()
	h.control.HandedOver()
	if h.control.Pending() || h.service.launches != 0 {
		t.Fatal("an ordinary quit restarted")
	}
}

type unavailablePlanner struct{ *service }

func (unavailablePlanner) Prepare(string) (appexec.Plan, error) {
	return appexec.Plan{}, appexec.ErrRestartOwnerChanged
}

func TestRestartPreflightKeepsWindowAndCheckpoint(t *testing.T) {
	h := fixture(t)
	h.control.Allow(NewAuthority(unavailablePlanner{h.service}, h.loop))
	if err := h.restart(""); !errors.Is(err, appexec.ErrRestartOwnerChanged) {
		t.Fatal(err)
	}
	h.control.Allow(NewAuthority(h.service, h.loop))
	target := filepath.Join(t.TempDir(), "owned.app")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	m, err := selfupdate.Open(target, h.env.StateDir, "test.xggit", "1.0.0", "darwin-test")
	if err != nil {
		t.Fatal(err)
	}
	h.env.Update = Update{Manager: m}
	m.Close()
	if err := h.restart(""); err == nil || err.Error() != "原更新目标已变化，拒绝重启" {
		t.Fatal("closed manager admitted", err)
	}
	if h.task != nil || h.control.Pending() || h.env.ResumeToken != "" || h.loop.quits != 0 || h.service.launches != 0 {
		t.Fatal("unsuccessful preparation started restart work")
	}
}
