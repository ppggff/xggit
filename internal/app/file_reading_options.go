package app

// Cross-feature coordination. Bind the file option proposal to the selected commit and start
// either history or detail.

import (
	"fmt"

	"xggit/internal/feature/history"
)

func (p *page) fileControls() history.FileControls {
	return history.FileControls{Kind: p.Kind(), Restoring: p.restoreUnfinished(), Primary: p.primaryJob.Busy, Detail: p.detailJob.Busy, File: p.fileJob.Busy, Selected: p.CommitID() != "", OnlyFile: p.OnlyFile(), Follow: p.timeline.Follow()}
}

func (a *App) applyFileReadingOptions(v *readLifecycleIntent) error {
	p := v.origin
	change, err := v.historyPlan.FileChange(p.fileControls())
	if err != nil {
		return err
	}
	if !change.Different() {
		return nil
	}
	before, after := change.Targets()
	if !a.publishReadModel(a.commands.active, "reading.options.applied", before, after, func() {
		p.installPageState(p.WithOnlyFile(change.After.OnlyFile))
		p.installTimeline(p.timeline.WithFollow(change.After.Follow))
		p.installPendingDetail(p.detail.ReopenFile(p.CurrentPath()))
		p.installPendingDetail(p.detail.DropReading())
	}) {
		return fmt.Errorf("阅读操作已失效")
	}
	if q, reload := change.Refresh(p.timeline); reload {
		a.historyMode(v.owner, p, false, a.prefs.HistoryBatch == 0, q)
	} else {
		a.readCommandDetail(a.commands.active, p)
	}
	return nil
}
