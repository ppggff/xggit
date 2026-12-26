package app

import "strings"

func objectHistory(p *page, table historyTable) objectData {
	var out objectData
	if table.mode == "" {
		out = cliFilterDescription(p.timeline.Query())
		out["scope"], out["order"] = pageReferenceScopeState(p), p.timeline.Criteria().Order
	} else {
		mode, _, _ := strings.Cut(table.mode, ":")
		out = objectData{"view": mode}
		if !p.compare.Find().Enabled {
			out["filter"] = table.find.Query()
		}
	}
	out["window"] = table.window(p)
	out["selectionCount"], out["cursor"], out["rows"] = len(table.selected), table.cursor, table.layout.Len()
	return out
}

func objectHistoryList(out objectData, table historyTable, repo objectRepo, region string, limit int) {
	items := []objectData{}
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
		items = append(items, objectData{"oid": c.OID, "subject": c.Subject(), "selected": selected, "cursor": cursor, "address": gitAddress(repo, "commit/"+c.OID).String()})
	}
	out["items"] = items
}
