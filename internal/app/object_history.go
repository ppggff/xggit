package app

// Cross-feature coordination. Join visible history rows, selection and object addresses.

import (
	"xggit/internal/feature/cli"
	"xggit/internal/gitread"
)

func objectHistory(p *page, table historyTable) cli.Data {
	return cli.ObjectHistory(table.mode, p.compare.Find().Enabled, table.window(p), len(table.selected), table.cursor, table.layout.Len(),
		func() (gitread.Query, *UIReferenceScopeState, string) {
			return p.timeline.Query(), pageReferenceScopeState(p), p.timeline.Criteria().Order
		},
		func() string { return table.find.Query() })
}

func objectHistoryList(out cli.Data, table historyTable, repo objectRepo, region string, limit int) {
	cli.HistoryList(out, repo.Repository, region, limit, table.layout.Len(), table.cursor, table.layout.Metadata, table.isSelected)
}
