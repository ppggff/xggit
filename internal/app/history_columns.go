package app

// Cross-feature coordination. Read and save the shared layout of history and comparison
// pages.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/tablecolumns"
)

func (a *App) historyColumnsState(p *page) *feature.ColumnsState {
	if p == nil {
		return nil
	}
	return history.ColumnState(p.Kind(), tablecolumns.Columns(a.tabLayouts[p.Kind()].Primary))
}

// saveColumns writes the workspace file and reports whether there is one.
func (a *App) saveColumns(e *cmdexec.Execution) (bool, error) {
	if a.resume != nil {
		if err := e.Kernel.RequireEffects(e.Result.CommandID + ".saved"); err != nil {
			return false, err
		}
	}
	if err := a.checkpoint(true); err != nil {
		e.Fail("columns_save_failed", err.Error())
		return false, err
	}
	return a.resume != nil, nil
}

func (a *App) saveReadingColumns(e *cmdexec.Execution, after feature.PresentationSummary) error {
	kept, err := a.saveColumns(e)
	return feature.ConfirmColumns(kept, err, func() bool {
		return a.publishReadModel(e, e.Result.CommandID+".saved", cmdkernel.Target{}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}, func() {})
	})
}
