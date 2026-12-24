package updates

import (
	"context"
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/selfupdate"
)

const confirmTimeout = 15 * time.Second

// Confirmation records that a new version has started and restored its
// workspace, which ends the installation. It belongs to starting up and is
// neither a command nor saved work.
type Confirmation struct {
	manager     *selfupdate.Manager
	scope       selfupdate.Scope
	transaction selfupdate.Transaction
	workspace   any
	cancel      context.CancelFunc
}

// Confirm begins the confirmation this run owes, at most once. The caller runs
// it with the context and hands the result to Confirmed.
func (u *Engine) Confirm(h Host) (context.Context, *Confirmation) {
	now := h.Environment()
	if h.Closing() || u.State.confirmed || u.task.Busy || u.manager == nil || now.Workspace == nil || !now.Window {
		return nil, nil
	}
	u.State = u.State.WithConfirmation("")
	t := u.State.transaction
	if !t.CanConfirm(buildinfo.Version) || !t.MatchesRunning(buildinfo.Version, buildinfo.Build) {
		return nil, nil
	}
	scope, err := u.manager.Capture()
	if err != nil {
		u.State = u.State.WithConfirmation(err.Error())
		return nil, nil
	}
	if scope.Metadata().Version != buildinfo.Version {
		u.State = u.State.WithConfirmation(h.Text("运行版本与更新管理器不匹配"))
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), confirmTimeout)
	u.confirming = &Confirmation{u.manager, scope, t, now.Workspace, cancel}
	return ctx, u.confirming
}

// Run writes the journal. It runs outside the goroutine of the application.
func (v *Confirmation) Run(ctx context.Context) (selfupdate.Transaction, error) {
	bound, release, err := v.scope.Bind(ctx)
	if err != nil {
		return selfupdate.Transaction{}, err
	}
	defer release()
	return v.manager.Healthy(bound, v.transaction, buildinfo.Build)
}

// Confirmed installs what Run returned, while nothing it relies on has changed.
func (u *Engine) Confirmed(h Host, v *Confirmation, actual selfupdate.Transaction, err error) {
	defer v.cancel()
	if u.confirming != v {
		return
	}
	u.confirming = nil
	if h.Closing() || u.manager != v.manager || !v.scope.Current() || u.State.transaction != v.transaction || h.Environment().Workspace != v.workspace {
		return
	}
	if err != nil {
		u.State = u.State.WithConfirmation(err.Error())
		return
	}
	expected := v.transaction
	expected.Phase, expected.Error = "healthy", ""
	if actual != expected {
		u.State = u.State.WithConfirmation(h.Text("更新健康确认未返回原事务的实际保存结果"))
		return
	}
	u.State = u.State.WithTransaction(actual)
}

// Confirming reports a confirmation that has not returned.
func (u *Engine) Confirming() bool { return u.confirming != nil }

func (u *Engine) StopConfirming() {
	if v := u.confirming; v != nil {
		u.confirming = nil
		v.cancel()
	}
}
