package app

// Cross-feature coordination. Checkpoints and paired storage on the application thread.

import (
	"time"
	"xggit/internal/feature/versions"
	"xggit/internal/feature/workspace"
	"xggit/internal/preferencefile"
	"xggit/internal/sessionstate"

	"github.com/egoist/mygo"
)

const workspaceVersion = workspace.Version

type workspaceRuntime struct {
	navigatorSession workspace.Deferred[bool]
	versionFiles     workspace.Deferred[versions.Saved]
	legacySchema     []byte
	persisted        bool
	store            *sessionstate.Store
	checkpointTimer  *time.Timer
	snapshotBytes    int
	input            workspace.InputState
	panels           *savedPanels
	resumeToken      string
	blocked          bool
}

func (a *App) loadWorkspace() {
	st, data, err := sessionstate.Open(workspace.Directory(prefPath()))
	a.resume = &workspaceRuntime{store: st, input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	if err != nil {
		a.resume.blocked = true
		a.reportError(a.tr("会话状态无法保存：") + err.Error())
		return
	}
	var v workspaceState
	result, err := workspace.Recover(st, prefPath(), data, func(raw []byte) (int, error) {
		err := v.UnmarshalJSON(raw)
		return v.Version, err
	}, a.tr)
	if err != nil {
		a.resume.blocked = true
		a.reportError(err.Error())
		return
	}
	if !result.Present {
		a.restoreTabLayouts(nil, a.prefs.ActiveRepo, a.prefs.OpenSessions, nil)
		return
	}
	if result.Warning != "" {
		a.reportError(result.Warning)
	}
	a.resume.legacySchema, a.resume.snapshotBytes = result.Legacy, result.ValidatedSize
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
	if err := workspace.MaySave(w.blocked, w.store != nil); err != nil {
		return err
	}
	data, err := a.workspaceSnapshot()
	if err != nil {
		return err
	}
	if err := a.backupWorkspaceSchema(); err != nil {
		return err
	}
	if sync {
		saved, err := workspace.SaveNow(w.store, data)
		if saved {
			w.persisted = true
		}
		if err == nil && a.notices.WorkspaceError() != "" {
			a.reportWorkspaceSaveResult(nil)
		}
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
			if workspace.LatestResult(err, latest) {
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
	delay := workspace.CheckpointDelay(a.win != nil, a.closing, w != nil && !w.blocked && w.store != nil, w != nil && w.checkpointTimer != nil)
	if delay == 0 {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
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
	if message, changed := workspace.SaveMessage(err, a.notices.WorkspaceError(), a.tr); changed {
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
	return preferencefile.Write(path, b)
}

func (a *App) backupWorkspaceSchema() error {
	w := a.resume
	if w == nil || len(w.legacySchema) == 0 {
		return nil
	}
	if err := sessionstate.BackupLegacy(workspace.Directory(prefPath()), w.legacySchema); err != nil {
		return err
	}
	w.legacySchema = nil
	return nil
}
