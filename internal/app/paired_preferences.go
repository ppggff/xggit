package app

// Cross-feature coordination. Prepare and write the preference checkpoint paired with a
// recoverable workspace update.

import (
	"errors"
	"fmt"
	"os"

	"xggit/internal/cmdexec"
	"xggit/internal/durablefile"
	"xggit/internal/sessionstate"
)

// Detached recovery data, never an execution or a callback. Its candidate is
// installed only when the settings file proves that the paired value was saved.
type pairedPreferenceSnapshot struct {
	store                         *sessionstate.Store
	before                        []byte
	after                         workspaceState
	settingsBefore, settingsAfter []byte
}

func (a *App) preparePairedPreferenceSnapshot(stored prefs) (*pairedPreferenceSnapshot, error) {
	w := a.resume
	if w == nil || w.blocked || w.store == nil {
		return nil, fmt.Errorf("会话状态存储不可用，原设置和逆向栈已保留")
	}
	if w.store.HasPairedSnapshot() {
		if err := a.checkpoint(true); err != nil {
			return nil, err
		}
	}
	before, err := a.workspaceSnapshot()
	if err != nil {
		return nil, err
	}
	if err = a.backupWorkspaceSchema(); err != nil {
		return nil, err
	}
	// Drain older asynchronous saves before deriving the corresponding settings.
	if err = w.store.Save(before); err != nil {
		return nil, err
	}
	w.confirmWorkspaceSave()
	v := &pairedPreferenceSnapshot{store: w.store, before: before}
	if err = v.after.UnmarshalJSON(before); err != nil {
		return nil, err
	}
	if v.settingsAfter, err = a.preferenceData(stored); err != nil {
		return nil, err
	}
	v.settingsBefore, err = os.ReadFile(prefPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return v, nil
}

func (a *App) writePairedPreferenceSnapshot(v *pairedPreferenceSnapshot) error {
	if v == nil || a.resume == nil || a.resume.blocked || a.resume.store != v.store {
		return fmt.Errorf("原配对快照存储已变化")
	}
	after, err := v.after.marshalSnapshot(len(v.before))
	if err != nil {
		return err
	}
	if err = v.store.PreparePairedSnapshot(v.before, after, v.settingsBefore, v.settingsAfter); err != nil {
		return err
	}
	if err = a.writePreferenceData(v.settingsAfter); err != nil {
		var syncErr *durablefile.RenameSyncError
		if errors.As(err, &syncErr) {
			// The new settings may survive. Keep the recovery evidence and
			// prevent a live checkpoint from superseding it with old state.
			a.resume.blockWorkspaceSave()
			return fmt.Errorf("设置已替换但无法确认落盘，请重启恢复配对快照：%w", err)
		}
		return errors.Join(err, v.store.ClearPairedSnapshot())
	}
	return nil
}

// Only the recovered summary records this externally proven effect. It remains
// interrupted, with its real completed prefix, and has no invented receipt or
// committed token. The live summary is still updated solely by actual receipts.
func markPairedSequenceEffect(snapshot *workspaceState, request cmdexec.Result) {
	if request.RootRequestID == "" {
		return
	}
	for i := range snapshot.Panels.CommandSequences {
		markSequenceStepEffect(&snapshot.Panels.CommandSequences[i], request)
	}
}
