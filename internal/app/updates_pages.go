package app

// Cross-feature coordination. Supply update commands with the workspace checkpoint, backup
// snapshot and window notifications.

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo"

	"xggit/internal/buildinfo"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/updates"
	"xggit/internal/selfupdate"
	"xggit/internal/sessionstate"
	"xggit/internal/updateexec"
)

// updatesHost serves the updates of this application.
type updatesHost struct{ featureHost }

func (a *App) updatesHost() updatesHost { return updatesHost{featureHost{a}} }

func (h updatesHost) Updates() *updates.Engine { return &h.a.updates }

func (h updatesHost) Environment() updates.Environment {
	a := h.a
	return updates.Environment{
		Window: a.win != nil || a.uiPost != nil, StateDir: filepath.Clean(filepath.Dir(prefPath())), Workspace: a.openWorkspace(),
		Automatic: !a.prefs.AutoUpdateChecksDisabled, Hours: a.prefs.AutoUpdateCheckIntervalHours,
		Occupied: a.restarts.Pending() || a.resume != nil && a.resume.panels != nil,
	}
}

// savedWorkspace is the identity of a workspace that can be saved.
type savedWorkspace struct {
	runtime *workspaceRuntime
	store   *sessionstate.Store
}

func (a *App) openWorkspace() any {
	w := a.resume
	if w == nil || w.blocked || w.store == nil {
		return nil
	}
	return savedWorkspace{w, w.store}
}

func (h updatesHost) Checkpoint() error                         { return h.a.checkpoint(true) }
func (h updatesHost) Snapshot() ([]selfupdate.StateFile, error) { return h.a.captureUpdateStateFiles() }

func (h updatesHost) Announce(version string) {
	h.a.feedback(updateNoticeKind, version)
}

func (h updatesHost) Check() bool {
	return h.a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: updates.CheckCommand, Source: "internal"}).Status == "accepted"
}

func (a *App) initUpdates() {
	refuse := func(reason string) { a.updates.State = a.updates.State.WithUnavailable(reason) }
	if runtime.GOOS != "darwin" {
		refuse("当前平台尚未验收原地更新")
		return
	}
	target, err := selfupdate.Target()
	if err != nil {
		refuse("原地更新需要 macOS 应用包")
		return
	}
	m, err := selfupdate.Open(target, filepath.Dir(prefPath()), buildinfo.Identifier, buildinfo.Version, "darwin-"+runtime.GOARCH)
	if err != nil {
		refuse("更新存储暂不可用")
		return
	}
	native := updateexec.NewNative(m.Metadata().Target, m.Metadata().StateDir)
	a.updates.Start(m, updates.NewBackend(native, native))
	a.updates.Load()
}

// finishWorkspaceStartup runs once the last repository of the workspace has
// been opened. A new version is confirmed only after that.
func (a *App) finishWorkspaceStartup() {
	if a.closing || a.openJob.Busy || len(a.openQueue) > 0 {
		return
	}
	a.restorePanels()
	a.confirmUpdate()
}

func (a *App) confirmUpdate() {
	if a.resume != nil && a.resume.panels != nil || a.openJob.Busy || len(a.openQueue) > 0 {
		return
	}
	h := a.updatesHost()
	ctx, v := a.updates.Confirm(h)
	if v == nil {
		return
	}
	finish := func(string, int) {}
	if store := diagnostic.Default; store != nil {
		ctx, finish = store.Begin(ctx, "", "app", "update-health")
	}
	go func() {
		actual, err := v.Run(ctx)
		switch {
		case err == nil:
			finish("ok", 0)
		case errors.Is(err, context.Canceled):
			finish("canceled", -1)
		default:
			finish("error", 1)
		}
		h.Post(func() { a.updates.Confirmed(h, v, actual, err) })
	}()
}

func (a *App) captureUpdateStateFiles() ([]selfupdate.StateFile, error) {
	snapshot, err := a.workspaceSnapshot()
	if err != nil {
		return nil, err
	}
	settings, err := a.prefs.Encode(true)
	if err != nil {
		return nil, err
	}
	backup := updates.Backup{Directory: filepath.Dir(prefPath()), Workspace: workspace.Directory(prefPath()),
		Window: func() (mygo.WindowState, bool) {
			if a.win == nil {
				return mygo.WindowState{}, false
			}
			bounds := a.win.Bounds()
			return mygo.WindowState{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height, Maximized: a.win.IsMaximized(), FullScreen: a.win.IsFullScreen()}, true
		},
	}
	if store := a.collaboration.store; store != nil {
		backup.CollaborationBackup = func() func(io.Writer) error { return store.CaptureBackup() }
	}
	return backup.StateFiles(settings, snapshot)
}

func (a *App) setUpdateWindow(open bool, session uint64) {
	a.updates.State = a.updates.State.WithOpen(open, session)
}

func (a *App) showUpdateWindow(transaction selfupdate.Transaction, session uint64) {
	a.updates.State = a.updates.State.WithTransaction(transaction).WithOpen(true, session)
}
