package app

// Cross-feature coordination. Bind the file option proposal to the selected commit and start
// either history or detail.

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/pagekind"
)

func validateFileReadingOptions(id string, args history.Plan, p *page) error {
	if id != "file.history.configure" {
		return nil
	}
	_, _, err := fileOptions(p, args)
	return err
}
func fileOptions(p *page, args history.Plan) (feature.PresentationSummary, feature.PresentationSummary, error) {
	c := history.Conditions{Restoring: p.restoreUnfinished(), Busy: p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy, File: p.Kind() == pagekind.File}
	return (history.FileRequest{OnlyFile: args.OnlyFile, Follow: args.Follow}).FileOptions(c, p.CommitID() != "", p.OnlyFile(), p.timeline.Follow())
}
func (a *App) applyFileReadingOptions(v *readLifecycleIntent) error {
	p := v.origin
	before, after, err := fileOptions(p, v.historyPlan)
	if err != nil {
		return err
	}
	if before == after {
		return nil
	}
	if !a.publishReadModel(a.commands.active, "reading.options.applied", cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}, func() {
		p.installPageState(p.WithOnlyFile(after.OnlyFile))
		p.installTimeline(p.timeline.WithFollow(after.Follow))
		p.installPendingDetail(p.detail.ReopenFile(p.CurrentPath()))
		p.installPendingDetail(p.detail.DropReading())
	}) {
		return fmt.Errorf("阅读操作已失效")
	}
	if before.Follow != after.Follow {
		q := p.timeline.Query()
		q.Follow = after.Follow
		a.historyMode(v.owner, p, false, a.prefs.HistoryBatch == 0, q)
	} else {
		a.readCommandDetail(a.commands.active, p)
	}
	return nil
}
