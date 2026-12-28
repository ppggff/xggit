package cli

import (
	"strings"
	"xggit/internal/gitread"
)

func ObjectHistory[W, S any](kind string, finding bool, window *W, selected int, cursor string, rows int,
	current func() (gitread.Query, S, string), filter func() string) Data {
	var out Data
	if kind == "" {
		q, scope, order := current()
		out = FilterDescription(q)
		out["scope"], out["order"] = scope, order
	} else {
		mode, _, _ := strings.Cut(kind, ":")
		out = Data{"view": mode}
		if !finding {
			out["filter"] = filter()
		}
	}
	out["window"] = window
	out["selectionCount"], out["cursor"], out["rows"] = selected, cursor, rows
	return out
}

func HistoryList(out Data, repo Repository, region string, limit, count int, cursorOID string,
	metadata func(int) gitread.Commit, isSelected func(string) bool) {
	items := []Data{}
	if limit == 0 {
		limit = 30
	}
	for i := range count {
		c := metadata(i)
		selected, cursor := isSelected(c.OID), cursorOID == c.OID
		if region == "list/selection" && !selected || (region == "list/current" || region == "list/cursor") && !cursor {
			continue
		}
		if len(items) >= limit {
			out["complete"] = false
			break
		}
		items = append(items, Data{"oid": c.OID, "subject": c.Subject(), "selected": selected, "cursor": cursor, "address": GitAddress(repo, "commit/"+c.OID).String()})
	}
	out["items"] = items
}
