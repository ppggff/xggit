package app

// Cross-feature coordination. Join visible history rows, selection and object addresses.

import (
	"strings"
	"xggit/internal/feature/cli"
)

func objectHistory(p *page, table historyTable) cli.Data {
	var out cli.Data
	if table.mode == "" {
		out = cli.FilterDescription(p.timeline.Query())
		out["scope"], out["order"] = pageReferenceScopeState(p), p.timeline.Criteria().Order
	} else {
		mode, _, _ := strings.Cut(table.mode, ":")
		out = cli.Data{"view": mode}
		if !p.compare.Find().Enabled {
			out["filter"] = table.find.Query()
		}
	}
	out["window"] = table.window(p)
	out["selectionCount"], out["cursor"], out["rows"] = len(table.selected), table.cursor, table.layout.Len()
	return out
}

func objectHistoryList(out cli.Data, table historyTable, repo objectRepo, region string, limit int) {
	items := []cli.Data{}
	if limit == 0 {
		limit = 30
	}
	for i := range table.layout.Len() {
		c := table.layout.Metadata(i)
		selected, cursor := table.isSelected(c.OID), table.cursor == c.OID
		if region == "list/selection" && !selected || (region == "list/current" || region == "list/cursor") && !cursor {
			continue
		}
		if len(items) >= limit {
			out["complete"] = false
			break
		}
		items = append(items, cli.Data{"oid": c.OID, "subject": c.Subject(), "selected": selected, "cursor": cursor, "address": cli.GitAddress(repo.Repository, "commit/"+c.OID).String()})
	}
	out["items"] = items
}
