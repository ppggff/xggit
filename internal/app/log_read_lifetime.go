package app

import (
	"context"
	"time"

	"xggit/internal/diagnostic"
)

// A console owns one derived reading lifetime, independent of any user root.
// Timer callbacks only post to the model owner; workers use captured values.
type diagnosticReadLifetime struct {
	store  *diagnostic.Store
	epoch  uint64
	ctx    context.Context
	cancel context.CancelFunc
	timer  *time.Timer
}

func (a *App) diagnosticLifetimeCurrent(l *diagnosticReadLifetime) bool {
	return l != nil && a.diagnostic.lifetime == l && !a.closing && a.diagnostic.open && a.diagnostic.consoleEpoch == l.epoch && l.store != nil && diagnostic.Default == l.store && l.ctx.Err() == nil
}

func (a *App) releaseDiagnosticLifetime() {
	l := a.diagnostic.lifetime
	a.diagnostic.lifetime = nil
	if l == nil {
		return
	}
	l.cancel()
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	l.store = nil
}

func (a *App) ownDiagnosticLifetime(store *diagnostic.Store, epoch uint64) *diagnosticReadLifetime {
	if l := a.diagnostic.lifetime; a.diagnosticLifetimeCurrent(l) && l.store == store && l.epoch == epoch {
		return l
	}
	a.releaseDiagnosticLifetime()
	ctx, cancel := context.WithCancel(context.Background())
	l := &diagnosticReadLifetime{store: store, epoch: epoch, ctx: ctx, cancel: cancel}
	a.diagnostic.lifetime = l
	a.scheduleDiagnosticPulse(l)
	return l
}

func (a *App) scheduleDiagnosticPulse(l *diagnosticReadLifetime) {
	// Native hosts own wall-clock scheduling. Component/model tests drive the
	// identical pulse directly through their explicit owner queue.
	if a.win == nil || !a.diagnosticLifetimeCurrent(l) {
		return
	}
	post, ctx := a.win.Update, l.ctx
	if a.uiPost != nil {
		post = a.uiPost
	}
	l.timer = time.AfterFunc(time.Second, func() {
		if ctx.Err() != nil {
			return
		}
		post(func() {
			if !a.diagnosticLifetimeCurrent(l) {
				if a.diagnostic.lifetime == l {
					a.releaseDiagnosticLifetime()
				}
				return
			}
			a.pulseDiagnosticLifetime(l, time.Now())
			a.scheduleDiagnosticPulse(l)
		})
	})
}

func (a *App) pulseDiagnosticLifetime(l *diagnosticReadLifetime, now time.Time) {
	if !a.diagnosticLifetimeCurrent(l) || a.commands.active != nil {
		return
	}
	d := &a.diagnostic
	if d.job.busy || d.liveJob.busy || !d.lastPoll.IsZero() && now.Sub(d.lastPoll) < time.Second {
		return
	}
	d.lastPoll = now
	store, lifeCtx := l.store, l.ctx
	prior, archive, published := d.liveCache, d.archived, d.entries
	lastArchive, dirty, policy, configuration := d.lastArchivePoll, d.archiveDirty, d.archivePolicy, store.Config()
	a.fileTask(&d.liveJob, "", func(ctx context.Context) (func(), error) {
		ctx, cancel := context.WithCancel(ctx)
		stopLife := context.AfterFunc(lifeCtx, cancel)
		defer stopLife()
		defer cancel()
		poll := pollDiagnosticSnapshot(ctx, store, prior, archive, published, lastArchive, dirty, policy, now)
		return func() {
			if !a.diagnosticLifetimeCurrent(l) || store.Config() != configuration {
				return
			}
			a.installDiagnosticPulse(l, poll, now)
		}, nil
	})
}

func (a *App) installDiagnosticPulse(l *diagnosticReadLifetime, poll diagnosticPoll, now time.Time) {
	d := &a.diagnostic
	changed := diagnosticSliceIdentity(d.entries) != diagnosticSliceIdentity(poll.cache.entries) || len(d.entries) != len(poll.cache.entries) || d.snapshotRun != l.store.Run()
	d.archiveDirty = poll.dirty
	if poll.rebased {
		d.lastArchivePoll = now
		if poll.err == nil {
			d.archived, d.archivePolicy = poll.archive, poll.policy
			d.archiveFilter = diagnosticArchiveFilter{}
			if d.failure == "archive-read-failed" {
				d.failure = ""
			}
			changed = changed || !d.snapshotComplete
			d.snapshotComplete = true
		} else {
			d.failure = "archive-read-failed"
			changed = changed || d.snapshotComplete
			d.snapshotComplete = false
		}
	}
	d.liveCache, d.entries, d.captured = poll.cache, poll.cache.entries, now
	d.snapshotRun = l.store.Run()
	if changed {
		d.snapshotEpoch++
	}
	a.resolveDiagnosticDetail()
}

// Restoration installs its saved descriptors first, then starts this explicit
// system reading. It never resolves/executes a user command or submits a draft.
func (a *App) startDiagnosticSceneRead() {
	if a.closing || !a.diagnostic.open || a.commands.active != nil || a.win == nil && a.uiPost == nil || diagnostic.Default == nil {
		return
	}
	store := diagnostic.Default
	l := a.ownDiagnosticLifetime(store, a.diagnostic.consoleEpoch)
	configuration, lifeCtx := store.Config(), l.ctx
	a.diagnostic.liveJob.stop()
	a.fileTask(&a.diagnostic.job, "", func(ctx context.Context) (func(), error) {
		ctx, cancel := context.WithCancel(ctx)
		stopLife := context.AfterFunc(lifeCtx, cancel)
		defer stopLife()
		defer cancel()
		snapshot, err := readDiagnosticSnapshot(ctx, store)
		return func() {
			if !a.diagnosticLifetimeCurrent(l) || store.Config() != configuration {
				return
			}
			a.installDiagnosticReadSnapshot(snapshot, store.Run(), err == nil)
		}, err
	})
}
