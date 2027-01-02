package updates

import (
	"errors"
	"fmt"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecheck"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"
)

// Engine is what one run of the application updates itself with. It belongs to
// the goroutine that owns the application.
type Engine struct {
	State State

	manager *selfupdate.Manager
	backend *Backend
	control updatecontrol.Controller
	reveals updatecontrol.RevealController
	// Checking and installing share a slot. Revealing the tool has its own.
	task, reveal cmdexec.Slot

	checks    updatecheck.Schedule
	automatic bool // the check being admitted was started by checks

	confirming *Confirmation
}

// Backend carries out checks and shows the recovery tool.
type Backend struct {
	checker  updateexec.Checker
	revealer updateexec.Revealer
}

func NewBackend(checker updateexec.Checker, revealer updateexec.Revealer) *Backend {
	return &Backend{checker, revealer}
}

func (b *Backend) UpdateChecker() updateexec.Checker     { return b.checker }
func (b *Backend) RecoveryRevealer() updateexec.Revealer { return b.revealer }

// Start gives the engine what it updates the application with.
func (u *Engine) Start(manager *selfupdate.Manager, backend *Backend) {
	u.manager, u.backend = manager, backend
}

// Load reads the journal of the last installation and the last checks.
func (u *Engine) Load() {
	t, err := u.manager.Load()
	var other *selfupdate.OtherInstallationError
	if errors.As(err, &other) {
		u.State = u.State.WithUnavailable("另一份 xggit 的更新尚未完成。请先退出本应用，再打开那一份完成更新。如果仍未完成，退出后运行它的恢复工具。").withOther(*other)
		return
	}
	if err != nil {
		u.State = u.State.WithUnavailable("更新恢复记录无法读取")
		return
	}
	u.State = u.State.WithTransaction(t)
	u.checks.Load(u.manager.Metadata().StateDir)
}

func (u *Engine) Manager() *selfupdate.Manager { return u.manager }

// Task is the slot that checks and installations run in, and RevealTask the
// one that shows the recovery tool. The application lists and stops them.
func (u *Engine) Task() *cmdexec.Slot       { return &u.task }
func (u *Engine) RevealTask() *cmdexec.Slot { return &u.reveal }

// InstallRunning reports an installation that has not returned.
func (u *Engine) InstallRunning() bool { return u.State.installing && u.task.Busy }

// Stop ends everything when the application closes.
func (u *Engine) Stop() {
	u.task.Stop()
	u.reveal.Stop()
	u.StopConfirming()
	u.checks.Stop()
}

// Token names the state that the commands offered now were offered for.
func (u *Engine) Token(run string) string {
	return "updates:" + run + ":" + cmdkernel.Key(struct {
		Manager, Backend                           string
		Offer, Job, Reveal                         uint64
		Busy, RevealBusy, Checked, CancelRequested bool
		Transaction                                selfupdate.Transaction
	}{fmt.Sprintf("%p", u.manager), fmt.Sprintf("%p", u.backend), u.control.OfferVersion(), u.task.Seq, u.reveal.Seq, u.task.Busy, u.reveal.Busy, u.control.Checked(), u.control.CancelRequested(), u.State.transaction})
}

// TaskToken names the running check or installation, or is empty.
func (u *Engine) TaskToken(run string) string {
	root, ok := u.task.Root()
	if !u.task.Busy || !ok {
		return ""
	}
	return "update-task:" + run + ":" + cmdkernel.Key(struct {
		Execution, Projection             string
		Generation                        uint64
		Installing, Completing, Requested bool
	}{root.RequestID, u.Token(run), u.task.Seq, u.State.installing, u.completing(), u.control.CancelRequested()})
}

// completing reports an installation that has its download, after which it can
// no longer be canceled.
func (u *Engine) completing() bool {
	done, total := u.control.Progress()
	return u.State.installing && total > 0 && done >= total
}

// AvailableVersion is the version that can be installed, or that the last
// check found.
func (u *Engine) AvailableVersion() string {
	if offer, ok := u.control.Available(); ok {
		return offer.Version
	}
	return u.checks.AvailableVersion()
}

// Offers reports an update that is not running yet.
func (u *Engine) Offers() bool {
	if t := u.State.transaction; t.Phase == "installed" || u.State.SwapArmed() {
		return !t.MatchesRunning(buildinfo.Version, buildinfo.Build)
	}
	if offer, ok := u.control.Available(); ok && offer.Build != "" {
		return true
	}
	version := u.AvailableVersion()
	return version != "" && version != buildinfo.Version
}

// LatestCheck is when updates were last looked for, and what came of it.
func (u *Engine) LatestCheck() updatecheck.Summary { return u.checks.Latest() }

func configured() bool { return buildinfo.Feed != "" && buildinfo.PublicKey != "" }

// WindowRead freezes the exact journal selected during preparation. A
// busy manager belongs to its running transaction and cannot be reloaded.
type WindowRead struct {
	current selfupdate.Transaction
	manager *selfupdate.Manager
}

func (u *Engine) Opening() WindowRead {
	plan := WindowRead{current: u.State.Transaction()}
	if !u.task.Busy && !u.State.Installing() {
		plan.manager = u.manager
	}
	return plan
}

// ReadTransaction runs between the two live opening-key checks on the owner thread.
// Loading a journal is observational. It never resumes an installation.
func (v WindowRead) ReadTransaction(key string) (selfupdate.Transaction, string, error) {
	if v.manager == nil {
		return v.current, key, nil
	}
	t, err := v.manager.Load()
	// The window opens to say which installation is in the way.
	var other *selfupdate.OtherInstallationError
	if errors.As(err, &other) {
		return v.current, key, nil
	}
	if err != nil {
		return selfupdate.Transaction{}, key, fmt.Errorf("更新恢复记录无法读取：%w", err)
	}
	return t, cmdkernel.Key(t), nil
}
func (u *Engine) OpeningKey() string {
	return cmdkernel.Key(struct {
		Manager          string
		Transaction      selfupdate.Transaction
		Seq              uint64
		Busy, Installing bool
	}{fmt.Sprintf("%p", u.manager), u.State.Transaction(), u.task.Seq, u.task.Busy, u.State.Installing()})
}
