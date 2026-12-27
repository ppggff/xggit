package app

// Cross-feature coordination. Supply update commands with the workspace checkpoint, backup
// snapshot and window notifications.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"

	"xggit/internal/buildinfo"
	"xggit/internal/collaboration"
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
	workspace, err := a.workspaceSnapshot()
	if err != nil {
		return nil, err
	}
	pref := a.prefs
	pref.OpenSessions = nil
	pref.ActiveRepo = ""
	settings, err := json.MarshalIndent(pref, "", "  ")
	if err != nil {
		return nil, err
	}
	files := []selfupdate.StateFile{{Path: "settings.json", Data: settings, Exists: true}, {Path: "workspace/session.json", Data: workspace, Exists: true}}
	path := filepath.Join(workspacePath(), "window.json")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	exists := err == nil
	if a.win != nil {
		bounds := a.win.Bounds()
		current := mygo.WindowState{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height, Maximized: a.win.IsMaximized(), FullScreen: a.win.IsFullScreen()}
		if (current.Maximized || current.FullScreen) && exists {
			var saved map[string]mygo.WindowState
			if json.Unmarshal(data, &saved) == nil {
				if v, ok := saved["main"]; ok {
					v.Maximized = current.Maximized
					v.FullScreen = current.FullScreen
					current = v
				}
			}
		}
		data, err = json.Marshal(map[string]mygo.WindowState{"main": current})
		if err != nil {
			return nil, err
		}
		exists = true
	}
	files = append(files, selfupdate.StateFile{Path: "workspace/window.json", Data: data, Exists: exists})
	// Preserve the exact catalog bytes, including a version this build cannot
	// interpret. Installing an update must not replace them with an empty model.
	data, err = os.ReadFile(filepath.Join(filepath.Dir(prefPath()), "catalog.json"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	files = append(files, selfupdate.StateFile{Path: "catalog.json", Data: data, Exists: err == nil})
	collaborationBackup := selfupdate.StateFile{Path: collaboration.StorageFile}
	if store := a.collaboration.store; store != nil {
		collaborationBackup.WriteBackup = store.CaptureBackup()
		collaborationBackup.Exists = collaborationBackup.WriteBackup != nil
	} else if _, err := os.Stat(filepath.Join(filepath.Dir(prefPath()), collaboration.StorageFile)); !os.IsNotExist(err) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("协作存储不可用，无法备份更新前的 Todo、评论和草稿")
	}
	files = append(files, collaborationBackup)
	return files, nil
}

func (a *App) setUpdateWindow(open bool, session uint64) {
	a.updates.State = a.updates.State.WithOpen(open, session)
}

func (a *App) showUpdateWindow(transaction selfupdate.Transaction, session uint64) {
	a.updates.State = a.updates.State.WithTransaction(transaction).WithOpen(true, session)
}
