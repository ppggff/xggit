package updates

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"xggit/internal/updatesui"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecheck"
	"xggit/internal/updateexec"
	"xggit/internal/updatesview"
)

type candidate struct {
	summary updateexec.Summary
	install func(context.Context, func(int64, int64)) error
}

func (c candidate) Summary() updateexec.Summary { return c.summary }
func (c candidate) Install(ctx context.Context, _ string, report func(int64, int64), _ selfupdate.InstallTransaction) error {
	return c.install(ctx, report)
}

// executor stands for the system: it answers checks and shows files.
type executor struct {
	target string
	offer  updateexec.Candidate
	err    error
}

func (x *executor) Target() string { return x.target }
func (x *executor) Check(context.Context) (updateexec.Candidate, updateexec.CheckInfo, error) {
	return x.offer, updateexec.CheckInfo{}, x.err
}
func (x *executor) RevealRecovery(context.Context, string, string) (updateexec.RevealResult, error) {
	return updateexec.RevealResult{}, errors.New("not shown")
}

type fakeHost struct {
	translated string // put before every text
	engine     Engine
	env        Environment
	closing    bool
	x          *executor
	announced  []string
	checks     int
	refuse     bool // to begin a check that nobody asked for
	effects    []string
	failed     string
	onRequest  func()
	onSave     func()
	saveErr    error
	running    *running
}

// running is the work that a command has started.
type running struct {
	e    *cmdexec.Execution
	slot *cmdexec.Slot
	work feature.Work
	ctx  context.Context
}

func (h *fakeHost) Closing() bool                    { return h.closing }
func (h *fakeHost) Run() string                      { return "run" }
func (h *fakeHost) Text(key string) string           { return h.translated + key }
func (h *fakeHost) StateToken() cmdkernel.StateToken { return cmdkernel.StateToken{} }
func (h *fakeHost) Updates() *Engine                 { return &h.engine }
func (h *fakeHost) Environment() Environment         { return h.env }
func (h *fakeHost) Checkpoint() error {
	if h.onSave != nil {
		h.onSave()
	}
	return h.saveErr
}
func (h *fakeHost) Snapshot() ([]selfupdate.StateFile, error) { return nil, nil }
func (h *fakeHost) Announce(version string)                   { h.announced = append(h.announced, version) }
func (h *fakeHost) Post(do func())                            { do() }
func (h *fakeHost) Check() bool                               { h.checks++; return !h.refuse }
func (h *fakeHost) CommandWork() feature.CommandWork          { return h }

func (h *fakeHost) Answer(e *cmdexec.Execution) feature.Answer {
	return answer{h, e}
}

func (h *fakeHost) Worker(e *cmdexec.Execution, slot *cmdexec.Slot) func(feature.Work) {
	return func(w feature.Work) { h.work(e, slot, w) }
}

func (h *fakeHost) work(e *cmdexec.Execution, slot *cmdexec.Slot, w feature.Work) {
	ctx, cancel := context.WithCancel(context.Background())
	slot.Seq++
	slot.Busy, slot.Err, slot.Cancel = true, "", cancel
	task, err := e.Kernel.BeginTask(w.Name, cmdkernel.Guard{}, true)
	if err != nil {
		panic(err)
	}
	slot.Command = &cmdexec.Task{Execution: e, Kernel: task, Index: -1, Slot: slot}
	h.running = &running{e, slot, w, ctx}
}

type answer struct {
	h *fakeHost
	e *cmdexec.Execution
}

func (a answer) Request() string {
	if a.h.onRequest != nil {
		a.h.onRequest()
	}
	return a.e.Result.RequestID
}
func (a answer) Live() bool { return true }
func (a answer) Commit(effects []cmdkernel.Effect, apply func()) error {
	for _, effect := range effects {
		a.h.effects = append(a.h.effects, effect.Kind)
	}
	apply()
	return nil
}
func (a answer) Report(data any)                  { a.e.Result.Data = data }
func (a answer) Fail(_, message string)           { a.h.failed = message }
func (a answer) FailContent(code, message string) { a.Fail(code, message) }
func (a answer) FailWork(code, message string)    { a.Fail(code, message) }
func (a answer) Cancel(code, message string)      { a.Fail(code, message) }

func fixture(t *testing.T) *fakeHost {
	t.Helper()
	root := t.TempDir()
	target := filepath.Join(root, "owned.app")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	version, feed, key := buildinfo.Version, buildinfo.Feed, buildinfo.PublicKey
	buildinfo.Version, buildinfo.Feed, buildinfo.PublicKey = "1.0.0", "http://127.0.0.1/feed", "key"
	m, err := selfupdate.Open(target, root, "test.xggit", "1.0.0", "darwin-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close(); buildinfo.Version, buildinfo.Feed, buildinfo.PublicKey = version, feed, key })
	h := &fakeHost{x: &executor{target: m.Metadata().Target}, env: Environment{Window: true, StateDir: m.Metadata().StateDir, Workspace: "workspace", Automatic: true, Hours: 24}}
	h.engine.Start(m, NewBackend(h.x, h.x))
	h.engine.Load()
	return h
}

// run prepares and applies one command. Its work, if any, waits for finish.
func (h *fakeHost) run(id string, arguments string) (*cmdexec.Execution, error) {
	for _, c := range Feature().Commands {
		if c.Definition().ID != id {
			continue
		}
		prepared, err := c.Prepare(h, []byte(arguments))
		if err != nil {
			return nil, err
		}
		v := prepared.Intent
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
		e := cmdexec.New(result, k, v)
		err = v.Apply(h, e)
		if err == nil {
			k.FinishBody(nil)
		} else {
			k.Cancel("refused", err.Error())
		}
		return e, err
	}
	panic("no command " + id)
}

// finish does the work that is running and installs its result.
func (h *fakeHost) finish() {
	r := h.running
	h.running = nil
	publish, err := r.work.Do(r.ctx)
	r.slot.Busy = false
	if err != nil {
		r.slot.Err = err.Error()
	}
	if publish != nil {
		publish(answer{h, r.e})
	}
	r.slot.Command.Finish("ok")
	r.slot.Cancel = nil
}

func (h *fakeHost) offer(t *testing.T, version string, install func(context.Context, func(int64, int64)) error) {
	t.Helper()
	h.x.offer = candidate{updateexec.Summary{Version: version, Notes: "notes"}, install}
	if _, err := h.run(CheckCommand, `{}`); err != nil {
		t.Fatal(err)
	}
	h.finish()
}

func TestACheckOffersAndRecordsAVersion(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	before := u.Token("run")
	h.offer(t, "1.1.0", nil)
	s := u.Summary(h)
	if !u.Offers() || u.AvailableVersion() != "1.1.0" || s.Candidate != "1.1.0" || s.LatestCheckOutcome == "" || s.Checking || u.Token("run") == before || !slices.Equal(h.announced, []string{"1.1.0"}) || !slices.Equal(h.effects, []string{"update.checked"}) {
		t.Fatal(s, h.announced, h.effects)
	}
	if check, install := u.control.Running(); check != nil || install != nil {
		t.Fatal("a finished check is still running")
	}
	h.x.offer = nil
	if _, err := h.run(CheckCommand, `{"projectionToken":"`+before+`"}`); err == nil {
		t.Fatal("a check offered for an earlier state ran")
	}
	if _, err := h.run(CheckCommand, `{"projectionToken":"`+u.Token("run")+`"}`); err != nil {
		t.Fatal(err)
	}
	h.finish()
	if u.Offers() || u.Unavailable(h, InstallCommand) == "" {
		t.Fatal("the version is offered after it was withdrawn")
	}
	saved := Engine{}
	saved.Start(u.manager, nil)
	saved.Load()
	if saved.LatestCheck().Outcome != updatecheck.UpToDate || saved.LatestCheck().At.IsZero() {
		t.Fatal("the last check was not saved", saved.LatestCheck())
	}
}

func TestUnavailableNamesWhatIsMissing(t *testing.T) {
	installed := selfupdate.Transaction{ID: "t", Version: "1.1.0", From: "1.0.0", Phase: "installed"}
	for name, tc := range map[string]struct {
		change func(*fakeHost)
		want   map[string]string
	}{
		"idle":     {func(*fakeHost) {}, map[string]string{CheckCommand: "", InstallCommand: "请先检查可用更新", RevealCommand: "当前没有保留的恢复工具", CancelCommand: "当前没有可取消的更新任务"}},
		"offered":  {func(h *fakeHost) { h.offer(t, "1.1.0", nil) }, map[string]string{CheckCommand: "", InstallCommand: ""}},
		"unsaved":  {func(h *fakeHost) { h.offer(t, "1.1.0", nil); h.env.Workspace = nil }, map[string]string{CheckCommand: "", InstallCommand: "会话状态存储不可用，当前窗口已保留"}},
		"no feed":  {func(*fakeHost) { buildinfo.Feed = "" }, map[string]string{CheckCommand: "此构建尚未配置更新源"}},
		"refused":  {func(h *fakeHost) { h.engine.State = h.engine.State.WithUnavailable("why") }, map[string]string{CheckCommand: "why", InstallCommand: "why", RevealCommand: "why"}},
		"no store": {func(h *fakeHost) { h.engine.manager = nil }, map[string]string{CheckCommand: "更新存储暂不可用"}},
		"installed": {func(h *fakeHost) { h.engine.State = h.engine.State.WithTransaction(installed) },
			map[string]string{CheckCommand: "请先重启并确认已安装的版本", RevealCommand: ""}},
		"unfinished": {func(h *fakeHost) {
			t := installed
			t.Phase = "installing"
			h.engine.State = h.engine.State.WithTransaction(t)
		}, map[string]string{CheckCommand: "上次更新尚未完成，请先退出应用并运行恢复工具", RevealCommand: ""}},
		"armed": {func(h *fakeHost) {
			t := installed
			t.Phase = "staged"
			h.engine.State = h.engine.State.WithTransaction(t).WithStaged(t.ID)
		}, map[string]string{CheckCommand: "更新已准备，退出后安装"}},
		"checking": {func(h *fakeHost) {
			h.engine.State = h.engine.State.WithTransaction(selfupdate.Transaction{ID: "t", Phase: "healthy"})
			if _, err := h.run(CheckCommand, `{}`); err != nil {
				t.Fatal(err)
			}
		}, map[string]string{CheckCommand: "请等待更新任务结束", RevealCommand: "", CancelCommand: ""}},
	} {
		t.Run(name, func(t *testing.T) {
			h := fixture(t)
			tc.change(h)
			for command, want := range tc.want {
				if got := h.engine.Unavailable(h, command); got != want {
					t.Error(command, got)
				}
			}
		})
	}
	h := fixture(t)
	h.env.Window = false
	if _, err := h.run(CheckCommand, `{}`); err == nil {
		t.Fatal("a check ran without a window")
	}
}

func TestCancelEndsOnlyTheTaskItNames(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	if _, err := h.run(CheckCommand, `{}`); err != nil {
		t.Fatal(err)
	}
	canceled := h.running.ctx
	if _, err := h.run(CancelCommand, `{"projectionToken":"previous"}`); err == nil || !strings.Contains(err.Error(), "更新状态已变化") || canceled.Err() != nil {
		t.Fatal("an outdated view canceled the current check", err)
	}
	if h.running.work.Settles {
		t.Fatal("a canceled check would still install its result")
	}
	if _, err := h.run(CancelCommand, `{"taskToken":"other"}`); err == nil || canceled.Err() != nil {
		t.Fatal("a command for another task canceled this one", err)
	}
	seq := u.task.Seq
	if _, err := h.run(CancelCommand, `{"taskToken":"`+u.TaskToken("run")+`"}`); err != nil || canceled.Err() == nil || u.task.Seq == seq || u.task.Busy {
		t.Fatal("the check goes on", err)
	}
	if u.Unavailable(h, CancelCommand) == "" {
		t.Fatal("a canceled check can be canceled again")
	}
}

func TestADownloadCannotFinishWhileItIsBeingCanceled(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	// The buffer lets a report that comes too early fail instead of hanging.
	reports, results := make(chan [2]int64), make(chan struct{}, 1)
	h.offer(t, "1.1.0", func(ctx context.Context, report func(int64, int64)) error {
		for v := range reports {
			report(v[0], v[1])
			results <- struct{}{}
		}
		return ctx.Err()
	})
	h.effects = nil
	if _, err := h.run(InstallCommand, `{}`); err != nil {
		t.Fatal(err)
	}
	ctx, done := h.running.ctx, make(chan struct{})
	go func() { defer close(done); h.finish() }()
	reports <- [2]int64{1, 10}
	<-results
	if s := u.Summary(h); !s.Installing || s.Downloaded != 1 || s.Total != 10 || !slices.Equal(h.effects, []string{"update.checkpoint.saved", "update.snapshot.captured"}) {
		t.Fatal(s, h.effects)
	}
	h.onRequest = func() {
		h.onRequest = nil
		reports <- [2]int64{10, 10}
		select {
		case <-results:
			t.Error("the download finished while it was being canceled")
			results <- struct{}{}
		case <-time.After(50 * time.Millisecond):
		}
	}
	if _, err := h.run(CancelCommand, `{}`); err != nil || ctx.Err() == nil {
		t.Fatal("the installation goes on", err)
	}
	<-results
	close(reports)
	<-done
	if u.State.Installing() || u.task.Result != "canceled" || u.task.Err != "下载已取消" || u.State.Transaction().ID != "" || !u.Offers() {
		t.Fatal(u.task.Result, u.task.Err, u.State.Transaction())
	}
}

func TestADownloadedUpdateCannotBeCanceled(t *testing.T) {
	h := fixture(t)
	h.offer(t, "1.1.0", func(_ context.Context, report func(int64, int64)) error {
		report(10, 10)
		if h.engine.Unavailable(h, CancelCommand) != "正在校验并安装，请稍候…" {
			t.Error("a downloaded update can be canceled")
		}
		return errors.New("invalid signature")
	})
	if _, err := h.run(InstallCommand, `{}`); err != nil {
		t.Fatal(err)
	}
	h.finish()
	if h.engine.State.Installing() || !strings.Contains(h.engine.task.Err, "invalid signature") {
		t.Fatal(h.engine.task.Err)
	}
}

func TestAutomaticChecksWaitForTheApplication(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	now := time.Now()
	if u.CheckDue(h, now.Add(1000*time.Hour)); h.checks != 0 {
		t.Fatal("checked before it was started")
	}
	u.checks.Start(now)
	later := now.Add(1000 * time.Hour)
	for name, change := range map[string]func(*Environment){
		"refused by the settings": func(e *Environment) { e.Automatic = false },
		"without a window":        func(e *Environment) { e.Window = false },
		"while it is starting":    func(e *Environment) { e.Occupied = true },
	} {
		env := h.env
		change(&h.env)
		if u.CheckDue(h, later); h.checks != 0 {
			t.Fatal("checked", name)
		}
		h.env = env
		later = later.Add(updatecheck.BusyWait)
	}
	if u.CheckDue(h, later); h.checks != 1 {
		t.Fatal("a due check did not run")
	}
	if u.automatic {
		t.Fatal("the next check counts as one that nobody asked for")
	}
	if u.CheckDue(h, later); h.checks != 1 {
		t.Fatal("a check was not delayed after one that ran")
	}
	// A check nobody asked for keeps quiet when the setting is turned off
	// while it runs, and leaves no error behind when it fails.
	h.x.offer = candidate{summary: updateexec.Summary{Version: "1.1.0"}}
	u.automatic = true
	if _, err := h.run(CheckCommand, `{}`); err != nil {
		t.Fatal(err)
	}
	h.env.Automatic = false
	if h.finish(); len(h.announced) != 0 || u.AvailableVersion() != "1.1.0" {
		t.Fatal("announced", h.announced)
	}
	h.x.err = errors.New("offline")
	if _, err := h.run(CheckCommand, `{}`); err != nil {
		t.Fatal(err)
	}
	if h.finish(); u.task.Err != "" || u.LatestCheck().Outcome != updatecheck.Failed {
		t.Fatal(u.task.Err, u.LatestCheck())
	}
	u.automatic = false
	if _, err := h.run(CheckCommand, `{}`); err != nil {
		t.Fatal(err)
	}
	if h.finish(); u.task.Err == "" {
		t.Fatal("a check that was asked for hides its error")
	}
}

func TestConfirmationBelongsToItsWorkspace(t *testing.T) {
	installed := selfupdate.Transaction{ID: "t", Version: "1.0.0", From: "0.9.0", Phase: "installed"}
	for _, mode := range []string{"confirmed", "failed", "another result", "another workspace", "another transaction", "closed manager", "stopped"} {
		h := fixture(t)
		u := &h.engine
		u.State = u.State.WithTransaction(installed)
		ctx, v := u.Confirm(h)
		if v == nil || !u.Confirming() {
			t.Fatal("no confirmation began", mode)
		}
		if _, again := u.Confirm(h); again != nil {
			t.Fatal("a second confirmation began", mode)
		}
		healthy, err := installed, error(nil)
		healthy.Phase = "healthy"
		want, problem := installed, false
		switch mode {
		case "confirmed":
			want = healthy
		case "failed":
			err, problem = errors.New("disk full"), true
		case "another result":
			healthy.ID, problem = "other", true
		case "another workspace":
			h.env.Workspace = "other"
		case "another transaction":
			want.ID = "newer"
			u.State = u.State.WithTransaction(want)
		case "closed manager":
			u.manager.Close()
		case "stopped":
			u.StopConfirming()
		}
		u.Confirmed(h, v, healthy, err)
		if ctx.Err() == nil || u.Confirming() || u.State.Transaction() != want || (u.State.HealthError() != "") != problem {
			t.Fatal(mode, u.State.Transaction(), u.State.HealthError())
		}
	}
}

func TestAWindowOnlyRunsWhatItShows(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	h.offer(t, "1.1.0", nil)
	u.State = u.State.WithOpen(true, 7).WithActionError(6, "from the last window")
	frame := Frame{Text: h.Text, Disabled: func(string) string { return "" }}
	p := u.Panel(h, frame)
	v := p.Model.Values()
	if v.Primary.Kind != updatesview.Install || v.Cancel.Kind == updatesview.Cancel || v.Notes != "notes" {
		t.Fatal(v)
	}
	for _, line := range p.Model.Lines() {
		if line.Text == "from the last window" {
			t.Fatal("shows the error of another window")
		}
	}
	action, err := p.Resolve(h, updatesview.Install, v.Scene, v.Token, v.Primary.Key)
	if err != nil || action.Command != InstallCommand {
		t.Fatal(action, err)
	}
	if _, err := p.Resolve(h, updatesview.Check, v.Scene, v.Token, v.Primary.Key); err == nil {
		t.Fatal("ran a control with the key of another")
	}
	if _, err := h.run(CheckCommand, `{}`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Resolve(h, updatesview.Install, v.Scene, v.Token, v.Primary.Key); err == nil {
		t.Fatal("ran a control of an earlier state")
	}
	if running := u.Panel(h, frame).Model.Values(); running.Cancel.Kind != updatesview.Cancel || !running.Busy {
		t.Fatal("a running check cannot be canceled", running)
	}
	h.finish()
	u.State = u.State.WithTransaction(selfupdate.Transaction{ID: "t", Version: "1.0.0", From: "0.9.0", Phase: "installed"})
	if v := u.Panel(h, frame).Model.Values(); v.Primary.Kind == updatesview.Restart {
		t.Fatal("offers to restart into the version that runs")
	}
	u.State = u.State.WithOpen(true, 8)
	if _, err := p.Resolve(h, updatesview.Close, v.Scene, v.Token, ""); err == nil {
		t.Fatal("closed another window")
	}
}

// Another local update is looked at once, but not before a check could begin.
func TestAnotherLocalUpdateIsCheckedOnce(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	u.checks.Start(time.Now())
	manifest := updateexec.LocalInboxManifest(u.manager.Metadata().StateDir)
	if err := os.MkdirAll(filepath.Dir(manifest), 0o700); err != nil {
		t.Fatal(err)
	}
	if u.WatchInbox(h); h.checks != 0 {
		t.Fatal("checked an empty inbox")
	}
	if err := os.WriteFile(manifest, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.refuse = true
	u.WatchInbox(h)
	h.refuse = false
	u.WatchInbox(h)
	u.WatchInbox(h)
	if h.checks != 2 {
		t.Fatal(h.checks)
	}
}

func TestAFinishedCheckRestartsTheWait(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	h.offer(t, "1.1.0", nil)
	if _, armed := u.checks.Armed(); armed {
		t.Fatal("a check started waiting for the next one by itself")
	}
	u.StartChecking(h)
	h.env.Hours = 6
	h.offer(t, "1.2.0", nil)
	if hours, armed := u.checks.Armed(); !armed || hours != 6 {
		t.Fatal(hours, armed)
	}
	u.State = u.State.WithTransaction(selfupdate.Transaction{ID: "t", Version: "1.0.0", From: "0.9.0", Phase: "installed"})
	if _, v := u.Confirm(h); v == nil {
		t.Fatal("no confirmation began")
	}
	u.Stop()
	if _, armed := u.checks.Armed(); armed || u.Confirming() {
		t.Fatal("something goes on after the engine has stopped")
	}
}

func TestAnInstalledVersionIsOfferedUntilItRuns(t *testing.T) {
	h := fixture(t)
	for version, want := range map[string]bool{"1.1.0": true, "1.0.0": false} {
		h.engine.State = h.engine.State.WithTransaction(selfupdate.Transaction{ID: "t", Version: version, From: "0.9.0", Phase: "installed"})
		if h.engine.Offers() != want {
			t.Error(version, !want)
		}
	}
}

func TestLineSaysWhatTheUpdatesAreDoing(t *testing.T) {
	text := func(key string) string { return key }
	version := "当前版本 · " + buildinfo.Version
	for _, tc := range []struct {
		name    string
		state   Summary
		offered bool
		want    Line
	}{
		{"nothing", Summary{}, false, Line{Text: version}},
		{"failed", Summary{Error: "offline"}, false, Line{Text: version, Error: "offline"}},
		{"offered", Summary{AvailableVersion: "1.1.0"}, true, Line{Text: "1.1.0 · 可用版本"}},
		{"checking", Summary{Checking: true, AvailableVersion: "1.1.0"}, true, Line{Text: "正在检查更新…"}},
		{"preparing", Summary{Installing: true}, true, Line{Text: "正在备份与下载更新…"}},
		{"downloading", Summary{Installing: true, Downloaded: 1 << 20, Total: 4 << 20}, true, Line{Text: "已下载 1.0 / 4.0 MiB", Progress: .25, Sized: true}},
		{"downloaded", Summary{Installing: true, Downloaded: 4 << 20, Total: 4 << 20}, true, Line{Text: "正在校验并安装，请稍候…", Progress: 1, Sized: true}},
		{"larger than announced", Summary{Installing: true, Downloaded: 5 << 20, Total: 4 << 20}, true, Line{Text: "正在校验并安装，请稍候…", Progress: 1, Sized: true}},
		{"canceling", Summary{Installing: true, Downloaded: 1 << 20, Total: 4 << 20, CancelRequested: true}, true, Line{Text: "已请求取消，请等待更新事务结算", Progress: .25, Sized: true}},
		{"for the exit", Summary{SwapOnExit: true, Version: "1.1.0"}, true, Line{Text: "更新已准备，退出后安装 · 1.1.0", Restart: true}},
		{"installed", Summary{Phase: "installed", Version: "1.1.0"}, true, Line{Text: "更新已安装，重启后使用 · 1.1.0", Restart: true}},
		{"running it", Summary{Phase: "installed", Version: buildinfo.Version}, false, Line{Text: version}},
		{"another phase", Summary{Phase: "healthy", Version: "1.1.0"}, false, Line{Text: version}},
	} {
		if got := tc.state.line(tc.offered, text); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
	h := fixture(t)
	h.offer(t, "1.1.0", nil)
	h.engine.task.Err = "offline"
	if got := h.engine.Line(h, text); got != (Line{Text: "1.1.0 · 可用版本", Error: "offline"}) {
		t.Error(got)
	}
}

func TestOnlyTheTaskOfACheckInstallsItsResult(t *testing.T) {
	h := fixture(t)
	e, err := h.run(CheckCommand, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	v, seq := cmdexec.ValueOf[check](e), h.engine.task.Seq
	if live := v.TaskGuard(seq); !live.Matches(v.TaskGuard(seq)) || live.Matches(v.TaskGuard(seq+1)) || live.Matches(feature.Gone()) {
		t.Fatal(v.TaskGuard(seq), v.TaskGuard(seq+1))
	}
}

func TestAnInstallationStopsWhenTheApplicationClosesWhileSaving(t *testing.T) {
	h := fixture(t)
	h.offer(t, "1.1.0", nil)
	h.effects, h.onSave = nil, func() { h.closing = true }
	if _, err := h.run(InstallCommand, `{}`); err == nil || h.running != nil || len(h.effects) != 0 {
		t.Fatal(err, h.effects)
	}
}

func TestARefusedInstallationSaysWhy(t *testing.T) {
	h := fixture(t)
	h.offer(t, "1.1.0", nil)
	dir := h.env.StateDir
	h.env.StateDir = t.TempDir()
	if _, err := h.run(InstallCommand, `{}`); err == nil || !strings.Contains(err.Error(), "不属于原应用状态目录") || h.running != nil || h.engine.State.Installing() {
		t.Fatal("another state directory was accepted", err)
	}
	h.env.StateDir = dir
	h.saveErr = errors.New("disk full")
	_, _ = h.run(InstallCommand, `{}`)
	if u := &h.engine; h.running != nil || u.State.Installing() || !strings.Contains(u.task.Err, "disk full") || !strings.Contains(h.failed, "disk full") {
		t.Fatal(u.task.Err, h.failed)
	}
}

func TestOnlyTheTaskOfAnInstallationSettlesIt(t *testing.T) {
	h := fixture(t)
	h.offer(t, "1.1.0", func(context.Context, func(int64, int64)) error { return errors.New("stopped") })
	e, err := h.run(InstallCommand, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	v, seq := cmdexec.ValueOf[install](e), h.engine.task.Seq
	if live, gone := v.TaskGuard(seq), feature.Gone(); !live.Matches(v.TaskGuard(seq)) || reflect.DeepEqual(live, gone) || !reflect.DeepEqual(v.TaskGuard(seq+1), gone) {
		t.Fatal(v.TaskGuard(seq), v.TaskGuard(seq+1))
	}
	h.finish()
}

func TestPanelOpeningRespectsTheLiveTransaction(t *testing.T) {
	var u Engine
	if read := u.Opening(); read.manager != nil {
		t.Fatal("no manager")
	}
	u.manager = &selfupdate.Manager{}
	u.State = u.State.WithTransaction(selfupdate.Transaction{ID: "active"})
	key := u.OpeningKey()
	if read := u.Opening(); read.manager != u.manager || read.current.ID != "active" {
		t.Fatal(read)
	}
	u.task.Busy = true
	if read := u.Opening(); read.manager != nil || key == u.OpeningKey() {
		t.Fatal("download")
	}
	u.task.Busy = false
	u.State = u.State.WithInstalling(true)
	if read := u.Opening(); read.manager != nil || key == u.OpeningKey() {
		t.Fatal("installation")
	}
}

func TestOnlyAButtonOrNativeCloseCanUseAnUpdateFrame(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	u.State = u.State.WithOpen(true, 8)
	frame := u.Panel(h, Frame{Text: h.Text, Disabled: func(string) string { return "" }})
	v := frame.Model.Values()
	a := updatesui.Action{Scene: v.Scene, Source: "internal", Kind: updatesview.Check, Token: v.Token, Key: v.Check.Key}
	if _, err := frame.ResolveAction(h, a); err == nil {
		t.Fatal("internal check")
	}
	a.Kind = updatesview.Close
	if cmd, err := frame.ResolveAction(h, a); err != nil || cmd.Command != "panel.close" {
		t.Fatal(cmd, err)
	}
	a.Source = "button"
	a.Scene = "stale"
	if _, err := frame.ResolveAction(h, a); err == nil {
		t.Fatal("stale scene")
	}
	failed := u.State.AfterAction(7, cmdexec.Result{Error: &cmdkernel.Error{Message: "old"}})
	if err := failed.ActionError(); err == nil || err.Error() != "old" || failed.actionSession != 7 || failed.actionError != "old" {
		t.Fatal(failed, err)
	}
	if ok := failed.AfterAction(8, cmdexec.Result{}); ok.ActionError() != nil || ok.actionSession != 8 || ok.actionError != "" {
		t.Fatal(ok)
	}
}

func TestPanelOpeningReadsOnlyTheCapturedIdleJournal(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	u.State = u.State.WithTransaction(selfupdate.Transaction{ID: "active"})
	read := u.Opening()
	u.task.Busy = true
	frozen := u.Opening()
	if tr, key, err := frozen.ReadTransaction("old"); err != nil || tr.ID != "active" || key != "old" {
		t.Fatal(tr, key, err)
	}
	if tr, key, err := read.ReadTransaction("old"); err != nil || tr.ID != "" || key != cmdkernel.Key(tr) {
		t.Fatal(tr, key, err)
	}
	if err := os.WriteFile(filepath.Join(h.env.StateDir, "updates", "transaction.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, key, err := read.ReadTransaction("old"); err == nil || !strings.Contains(err.Error(), "更新恢复记录无法读取") || key != "old" {
		t.Fatal(key, err)
	}
	if tr, key, err := frozen.ReadTransaction("old"); err != nil || tr.ID != "active" || key != "old" {
		t.Fatal("read busy journal")
	}
}

func TestAnotherInstallationOnlyBlocksWhileItsUpdateIsUnfinished(t *testing.T) {
	h := fixture(t)
	u := &h.engine
	id := "738dfc65ebd6c372da9d15a788f9e4b9"
	load := func(phase string) string {
		t.Helper()
		record, _ := json.Marshal(selfupdate.Transaction{Schema: 1, ID: id, Target: "/other/xggit.app", Identity: "test.xggit", From: "0.9.0", Version: "1.0.0", Phase: phase})
		if err := os.WriteFile(filepath.Join(h.env.StateDir, "updates", "transaction.json"), record, 0o600); err != nil {
			t.Fatal(err)
		}
		u.State = State{}
		u.Load()
		// Opening the window is how the user learns what is in the way.
		if tr, _, err := u.Opening().ReadTransaction("key"); err != nil || tr.ID != "" {
			t.Fatal(tr, err)
		}
		shown := ""
		for _, line := range u.Panel(h, Frame{Text: h.Text, Disabled: func(string) string { return "" }}).Model.Lines() {
			shown += line.Text + "\n"
		}
		return shown
	}
	if shown := load("healthy"); strings.Contains(shown, "/other/xggit.app") || u.Unavailable(h, CheckCommand) != "" || u.Summary(h).Unavailable != "" || u.Summary(h).RecoveryAvailable {
		t.Fatal("a finished update of another installation is in the way", shown, u.Summary(h))
	}
	h.translated = "EN "
	shown := load("installed")
	reason := u.Unavailable(h, CheckCommand)
	if !strings.HasPrefix(reason, "EN ") || !strings.HasSuffix(reason, " · /other/xggit.app") || u.Unavailable(h, InstallCommand) != reason || u.Summary(h).Unavailable != reason || u.Summary(h).Pending {
		t.Fatal(reason, u.Summary(h))
	}
	if !strings.Contains(shown, reason+"\n") || !strings.Contains(shown, "EN 恢复工具会把工作区和设置还原") || !strings.Contains(shown, filepath.Join(h.env.StateDir, "updates", "transactions", id, "Recover.command")) {
		t.Fatal(shown)
	}
	if u.State = u.State.WithUnavailable("why"); u.Unavailable(h, CheckCommand) != "EN why" {
		t.Fatal("a later reason names the installation")
	}
}
