package updates

import (
	"time"

	"xggit/internal/updatecheck"
	"xggit/internal/updateexec"
)

// StartChecking lets the application look for updates by itself.
func (u *Engine) StartChecking(h Host) {
	u.checks.Start(time.Now())
	u.Reschedule(h)
}

// Reschedule follows the settings and the last check.
func (u *Engine) Reschedule(h Host) {
	if !u.automaticAllowed(h) {
		u.checks.Stop()
		return
	}
	u.checks.Arm(h.Environment().Hours, h.Post, func() bool { return u.automaticAllowed(h) }, func() {
		u.CheckDue(h, time.Now())
		u.Reschedule(h)
	})
}

func (u *Engine) automaticAllowed(h Host) bool {
	now := h.Environment()
	return u.checks.Started() && !h.Closing() && now.Automatic && now.Window && u.manager != nil && u.State.unavailable == "" && configured()
}

// automaticWaits reports that something else has to finish first.
func (u *Engine) automaticWaits(h Host) bool {
	return h.Environment().Occupied || u.Unavailable(h, CheckCommand) != ""
}

// CheckDue looks for an update if one is due at now.
func (u *Engine) CheckDue(h Host, now time.Time) {
	if !u.automaticAllowed(h) || u.checks.Delay(now, h.Environment().Hours) > 0 {
		return
	}
	if u.automaticWaits(h) {
		u.checks.Defer(now, updatecheck.BusyWait)
		return
	}
	u.checks.Defer(now, updatecheck.RetryWait)
	u.checkItself(h)
}

func (u *Engine) checkItself(h Host) bool {
	u.automatic = true
	defer func() { u.automatic = false }()
	return h.Check()
}

// WatchInbox checks again when another local update has been put in place.
func (u *Engine) WatchInbox(h Host) {
	if !u.automaticAllowed(h) || u.automaticWaits(h) {
		return
	}
	manifest, changed := u.checks.InboxChange(updateexec.LocalInboxManifest(u.manager.Metadata().StateDir))
	if changed && u.checkItself(h) {
		u.checks.AcceptInbox(manifest)
	}
}

// record keeps a finished check and announces a version that is new. What can
// be installed belongs to the offer of this run and is not kept.
func (u *Engine) record(h Host, now time.Time, version, build string, announce bool) {
	notice := u.checks.RecordSuccess(now, version, build, announce)
	if _, armed := u.checks.Armed(); armed {
		u.checks.Stop()
		u.Reschedule(h)
	}
	if notice != "" {
		h.Announce(notice)
	}
}
