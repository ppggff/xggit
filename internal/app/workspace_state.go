package app

// Cross-feature coordination. Checkpoints and paired storage on the application thread.

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"os"
	"path/filepath"
	"time"
	"xggit/internal/durablefile"
	"xggit/internal/feature/versions"
	"xggit/internal/feature/workspace"
	"xggit/internal/sessionstate"
)

const workspaceVersion = 2

type workspaceRuntime struct {
	navigatorSession    workspace.Deferred[bool]
	versionFiles        workspace.Deferred[versions.Saved]
	legacySchema        []byte
	persisted           bool
	store               *sessionstate.Store
	checkpointTimer     *time.Timer
	snapshotBytes       int
	inputs              map[string]inputPosition
	restoreInputs       map[string]inputPosition
	focus, restoreFocus string
	panels              *savedPanels
	resumeToken         string
	blocked             bool
}

func workspacePath() string { return filepath.Join(filepath.Dir(prefPath()), "workspace") }
func (a *App) loadWorkspace() {
	st, data, err := sessionstate.Open(workspacePath())
	a.resume = &workspaceRuntime{store: st, inputs: map[string]inputPosition{}}
	if err != nil {
		a.resume.blocked = true
		a.reportError(a.tr("会话状态无法保存：") + err.Error())
		return
	}
	settings, readErr := os.ReadFile(prefPath())
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		a.resume.blocked = true
		a.reportError("配对快照设置无法读取：" + readErr.Error())
		return
	}
	if st.HasPairedSnapshot() {
		if err = durablefile.SyncDir(filepath.Dir(prefPath())); err != nil {
			a.resume.blocked = true
			a.reportError("配对快照设置无法确认落盘：" + err.Error())
			return
		}
	}
	recovered, pending, recoveryErr := st.RecoverPairedSnapshot(data, settings)
	if recoveryErr != nil {
		a.resume.blocked = true
		a.reportError("配对快照无法安装：" + recoveryErr.Error())
		return
	}
	data = recovered
	if len(data) == 0 {
		a.restoreTabLayouts(nil, a.prefs.ActiveRepo, a.prefs.OpenSessions, nil)
		return
	}
	var v workspaceState
	if err = v.UnmarshalJSON(data); err != nil || v.Version != workspaceVersion && v.Version != 1 {
		a.resume.blocked = true
		a.reportError(a.tr("会话状态版本不支持或文件损坏，原文件已保留"))
		return
	}
	if pending {
		if saveErr := st.Save(data); saveErr != nil {
			a.reportError("配对快照已恢复，保存仍失败：" + saveErr.Error())
		} else if clearErr := st.ClearPairedSnapshot(); clearErr != nil {
			a.reportError("配对快照清理失败：" + clearErr.Error())
		}
	}
	if v.Version == 1 {
		a.resume.legacySchema = append([]byte(nil), data...)
	} else {
		// A validated v2 checkpoint is also a size hint for the first
		// streamed save after restart. Do not retain the original buffer.
		a.resume.snapshotBytes = len(data)
	}
	checkpoints.root.Install(a, &workspaceRecord{workspaceState: &v})
}
func (a *App) workspaceSnapshot() ([]byte, error) {
	var v workspaceState
	checkpoints.root.Capture(a, &workspaceRecord{workspaceState: &v})
	data, err := v.marshalSnapshot(a.resume.snapshotBytes)
	if err == nil {
		a.resume.snapshotBytes = len(data)
	}
	return data, err
}
func (a *App) checkpoint(sync bool) error {
	w := a.resume
	if w == nil {
		return nil
	}
	if w.blocked || w.store == nil {
		return fmt.Errorf("会话状态存储不可用，当前窗口已保留")
	}
	data, err := a.workspaceSnapshot()
	if err != nil {
		return err
	}
	if sync {
		if err := a.backupWorkspaceSchema(); err != nil {
			return err
		}
		err = w.store.Save(data)
		if err == nil {
			w.persisted = true
			err = w.store.ClearPairedSnapshot()
		}
		if err == nil && a.notices.WorkspaceError() != "" {
			a.reportWorkspaceSaveResult(nil)
		}
		return err
	}
	if err := a.backupWorkspaceSchema(); err != nil {
		return err
	}
	notifyRecovery := a.notices.WorkspaceError() != ""
	return w.store.SubmitOwned(data, func(err error) {
		if err == nil && !notifyRecovery {
			return
		}
		// Close waits for the store worker. Dispatch without waiting for the main thread.
		go mygo.RunOnMain(func() {
			if a.closing || a.resume != w {
				return
			}
			latest := w.store.Error()
			if err == nil && latest == nil || err != nil && latest != nil && latest.Error() == err.Error() {
				a.reportWorkspaceSaveResult(latest)
			}
		})
	})
}

func (a *App) restorePanels() {
	w := a.resume
	if w == nil {
		return
	}
	defer checkpoints.readyPanels.Install(a, nil)
	if w.panels == nil {
		return
	}
	v := *w.panels
	checkpoints.panels.Install(a, &v)
}

// Coalesce real frames. The timer returns to the main thread to read the
// latest native pose and model without scheduling a frame of its own.
func (a *App) scheduleWorkspaceCheckpoint() {
	w := a.resume
	if a.win == nil || a.closing || w == nil || w.blocked || w.store == nil || w.checkpointTimer != nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if a.closing || a.resume != w || w.checkpointTimer != timer {
				return
			}
			w.checkpointTimer = nil
			if err := a.checkpoint(false); err != nil {
				a.reportWorkspaceSaveResult(err)
			}
		})
	})
	w.checkpointTimer = timer
}

func (a *App) reportWorkspaceSaveResult(err error) {
	message := ""
	if err != nil {
		message = a.tr("保存会话失败：") + err.Error()
	}
	if message != a.notices.WorkspaceError() {
		a.setWorkspaceError(message)
		if a.win != nil {
			a.win.Invalidate()
		}
	}
}

func (w *workspaceRuntime) stopCheckpoint() {
	if w != nil && w.checkpointTimer != nil {
		w.checkpointTimer.Stop()
		w.checkpointTimer = nil
	}
}

// Path, Since, Until and Filters repeat the applied query so that older
// versions can open the workspace. They are not inputs here.
func captureInputs(p *page) *pageInputs {
	var out pageInputs
	checkpoints.inputs.Capture(p, &out)
	return &out
}
func applyInputs(p *page, v *pageInputs) {
	if v != nil {
		checkpoints.inputs.Install(p, v)
	}
}
func captureReading(p *page) *pageReading {
	var out pageReading
	checkpoints.reading.Capture(p, &out)
	return &out
}
func restorePageReading(p *page, v *pageReading) {
	if v != nil {
		checkpoints.reading.Install(p, v)
	}
}

func (a *App) writePreferenceData(b []byte) error {
	path := prefPath()
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	if path == "" {
		return fmt.Errorf("设置文件路径不可用")
	}
	if err := durablefile.MkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	return durablefile.Write(path, path+".tmp", b)
}

func (a *App) backupWorkspaceSchema() error {
	w := a.resume
	if w == nil || len(w.legacySchema) == 0 {
		return nil
	}
	dir := filepath.Join(workspacePath(), "schema-backups")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	name := filepath.Join(dir, fmt.Sprintf("session-v1-%x.json", sha256.Sum256(w.legacySchema)))
	if data, err := os.ReadFile(name); err == nil {
		if !bytes.Equal(data, w.legacySchema) {
			return fmt.Errorf("会话版本备份不匹配")
		}
		w.legacySchema = nil
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(dir, ".session-migration-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(w.legacySchema)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), name)
	}
	if err == nil {
		w.legacySchema = nil
	}
	return err
}
