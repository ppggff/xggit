package app

// Cross-feature coordination. Join visible history rows, selection and object addresses.

import (
	"xggit/internal/feature/cli"
	"xggit/internal/gitread"
)

func objectHistory(p *page, table historyTable) cli.Data {
	return cli.ObjectHistory(table.Mode, p.compare.Find().Enabled, table.Window(p.Kind(), p.timeline, p.historyIndex), len(table.Selected), table.Cursor, table.Layout.Len(),
		func() (gitread.Query, *UIReferenceScopeState, string) {
			return p.timeline.Query(), pageReferenceScopeState(p), p.timeline.Criteria().Order
		},
		func() string { return table.Find.Query() })
}

func objectHistoryList(out cli.Data, table historyTable, repo objectRepo, region string, limit int) {
	cli.HistoryList(out, repo.Repository, region, limit, table.Layout.Len(), table.Cursor, table.Layout.Metadata, table.IsSelected)
}
