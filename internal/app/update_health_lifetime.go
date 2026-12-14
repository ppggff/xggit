package app

import (
	"context"
	"errors"
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/diagnostic"
	"xggit/internal/selfupdate"
	"xggit/internal/sessionstate"
)

// Startup confirmation is an application lifecycle, never a user operation or
// an instruction decoded from a restoration snapshot.
type updateHealthLifetime struct {
	manager     *selfupdate.Manager
	scope       selfupdate.Scope
	transaction selfupdate.Transaction
	workspace   *workspaceRuntime
	store       *sessionstate.Store
	generation  uint64
	cancel      context.CancelFunc
}

func (a *App) finishWorkspaceStartup() {
	if a.closing || a.openJob.busy || len(a.openQueue) > 0 {
		return
	}
	a.restorePanels()
	a.startUpdateHealth()
}

func (a *App) startUpdateHealth() {
	u := &a.updates
	if a.closing || u.healthChecked || u.job.busy || u.manager == nil || a.resume == nil || a.resume.blocked || a.resume.store == nil || a.resume.panels != nil || a.openJob.busy || len(a.openQueue) > 0 || a.win == nil && a.uiPost == nil {
		return
	}
	u.healthChecked = true
	if !u.transaction.CanConfirm(buildinfo.Version) || !u.transaction.MatchesRunning(buildinfo.Version, buildinfo.Build) {
		return
	}
	scope, err := u.manager.Capture()
	if err != nil {
		u.healthError = err.Error()
		return
	}
	if scope.Metadata().Version != buildinfo.Version {
		u.healthError = a.tr("运行版本与更新管理器不匹配")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	u.healthGeneration++
	v := &updateHealthLifetime{manager: u.manager, scope: scope, transaction: u.transaction, workspace: a.resume, store: a.resume.store, generation: u.healthGeneration, cancel: cancel}
	u.health = v
	u.healthError = ""
	post := a.uiPost
	if post == nil {
		post = a.win.Update
	}
	manager, expected := v.manager, v.transaction
	finish := func(string, int) {}
	if store := diagnostic.Default; store != nil {
		ctx, finish = store.Begin(ctx, "", "app", "update-health")
	}
	go func() {
		actual, err := func() (selfupdate.Transaction, error) {
			bound, release, err := scope.Bind(ctx)
			if err != nil {
				return selfupdate.Transaction{}, err
			}
			defer release()
			return manager.Healthy(bound, expected, buildinfo.Build)
		}()
		result, code := "ok", 0
		if err != nil {
			result, code = "error", 1
			if errors.Is(err, context.Canceled) {
				result, code = "canceled", -1
			}
		}
		finish(result, code)
		post(func() { a.installUpdateHealth(v, actual, err) })
	}()
}

func (a *App) updateHealthLifetimeCurrent(v *updateHealthLifetime) bool {
	return v != nil && !a.closing && a.updates.health == v && a.updates.healthGeneration == v.generation && a.updates.manager == v.manager && v.scope.Current() && a.updates.transaction == v.transaction && a.resume == v.workspace && a.resume != nil && !a.resume.blocked && a.resume.store == v.store
}
func (a *App) releaseUpdateHealth(v *updateHealthLifetime) {
	if v == nil {
		return
	}
	if a.updates.health == v {
		a.updates.health = nil
	}
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	v.manager = nil
	v.scope = selfupdate.Scope{}
	v.workspace = nil
	v.store = nil
}
func (a *App) stopUpdateHealth() {
	a.updates.healthGeneration++
	a.releaseUpdateHealth(a.updates.health)
}
func (a *App) installUpdateHealth(v *updateHealthLifetime, actual selfupdate.Transaction, err error) {
	if !a.updateHealthLifetimeCurrent(v) {
		a.releaseUpdateHealth(v)
		return
	}
	defer a.releaseUpdateHealth(v)
	if err != nil {
		a.updates.healthError = err.Error()
		return
	}
	expected := v.transaction
	expected.Phase = "healthy"
	expected.Error = ""
	if actual != expected {
		a.updates.healthError = a.tr("更新健康确认未返回原事务的实际保存结果")
		return
	}
	a.updates.transaction = actual
}
