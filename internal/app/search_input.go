package app

// Cross-feature coordination. Apply the prepared history input or the record-list filter on
// the same publication.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/feature/presentation"
)

func (a *App) searchInputPlan(p *page, args presentation.InputRequest) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	view := p.timeline.EditorContext(p.Kind(), p.searchPanel.Filter(), p.historyFocusSerial, english.Text(nil))
	edit := history.DraftEdit{Target: args.Target, Kind: args.Kind, Query: args.Query, Regexp: args.Regexp}
	change, e := p.timeline.EditDraft(edit, view)
	if e != nil {
		err = e
		return
	}
	before, after = change.Before, change.After
	swap = func() {
		if change.FilterRecords {
			p.installSearchPanel(p.searchPanel.Filtered(change.RecordFilter))
			return
		}
		p.timeline = change.Next
		if change.Focus {
			p.historyFocusSerial++
		}
	}
	return
}
