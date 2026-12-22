package app

import (
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/updatecheck"
	"xggit/internal/updateexec"
)

func (a *App) updateAvailableVersion() string {
	if offer, ok := a.updates.checkControl.Available(); ok {
		return offer.Version
	}
	return a.updates.checks.AvailableVersion()
}

// Download authority belongs to the process-local offer returned by the checker.
func (a *App) recordUpdateCheck(now time.Time, version, build string, allowNotice bool) {
	notice := a.updates.checks.RecordSuccess(now, version, build, allowNotice)
	if _, armed := a.updates.checks.Armed(); armed {
		a.updates.checks.Stop()
		a.reconcileAutomaticUpdateChecks()
	}
	if notice != "" {
		a.notices.feedback = a.notices.record(updateNoticeKind, notice, now)
	}
}

func (a *App) startAutomaticUpdateChecks() {
	a.updates.checks.Start(time.Now())
	a.reconcileAutomaticUpdateChecks()
}

func (a *App) automaticUpdateChecksEnabled() bool {
	return a.updates.checks.Started() && !a.closing && !a.prefs.AutoUpdateChecksDisabled &&
		(a.win != nil || a.uiPost != nil) &&
		a.updates.manager != nil && a.updates.unavailable == "" &&
		buildinfo.Feed != "" && buildinfo.PublicKey != ""
}

// An automatic check waits for any restart, session restore or update task.
func (a *App) automaticUpdateBlocked() bool {
	return a.restartPending() || a.resume != nil && a.resume.panels != nil || a.updateCommandDisabled("updates.check") != ""
}

func (a *App) reconcileAutomaticUpdateChecks() {
	if !a.automaticUpdateChecksEnabled() {
		a.updates.checks.Stop()
		return
	}
	post := a.uiPost
	if post == nil {
		post = a.win.Update
	}
	a.updates.checks.Arm(a.prefs.AutoUpdateCheckIntervalHours, post, a.automaticUpdateChecksEnabled, func() {
		a.runAutomaticUpdateCheck(time.Now())
		a.reconcileAutomaticUpdateChecks()
	})
}

func (a *App) runAutomaticUpdateCheck(now time.Time) {
	checks := &a.updates.checks
	if !a.automaticUpdateChecksEnabled() || checks.Delay(now, a.prefs.AutoUpdateCheckIntervalHours) > 0 {
		return
	}
	if a.automaticUpdateBlocked() {
		checks.Defer(now, updatecheck.BusyWait)
		return
	}
	checks.Defer(now, updatecheck.RetryWait)
	a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "updates.check", Source: "internal", automaticUpdate: true})
}

func (a *App) maintainLocalUpdateInbox() {
	if !a.automaticUpdateChecksEnabled() || a.automaticUpdateBlocked() {
		return
	}
	manifest, changed := a.updates.checks.InboxChange(updateexec.LocalInboxManifest(a.updates.manager.Metadata().StateDir))
	if !changed {
		return
	}
	if result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "updates.check", Source: "internal", automaticUpdate: true}); result.Status == "accepted" {
		a.updates.checks.AcceptInbox(manifest)
	}
}
