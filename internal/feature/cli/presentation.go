package cli

import (
	"encoding/json"
	"fmt"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
)

// Public indices refer to the effective terms, including a valid live locate
// query. The wire format for stored queries is deliberately private.
func Terms(ts []gitread.HistoryTerm) Data {
	terms, groups := []Data{}, []Data{}
	for i, t := range ts {
		v := Data{"index": i, "field": searchterm.Alias(t.Kind), "text": t.Text, "regexp": t.Regexp, "exclude": t.Exclude}
		if i != 0 {
			v["join"] = "and"
			if t.Or {
				v["join"] = "or"
			}
		}
		terms = append(terms, v)
	}
	for _, g := range searchterm.Groups(ts) {
		groups = append(groups, Data{"target": g.Target(), "first": g.First, "last": g.Last, "depth": g.Depth, "exclude": g.Negative})
	}
	return Data{"expression": searchterm.Format(ts), "terms": terms, "groups": groups}
}

func FilterDescription(q gitread.Query) Data {
	out := Terms(q.Terms())
	out["text"] = q.Text
	if q.Kind == gitread.ExpressionKind {
		out["text"] = out["expression"]
	}
	out["filters"], out["path"], out["since"], out["until"] = q.Filters, q.Path, q.Since, q.Until
	return out
}

func Progress(out Data, status string, progress *gitread.HistoryProgress) {
	out["status"], out["complete"] = status, status == "complete"
	if status == "running" {
		if done, total := progress.Counts(); total > 0 {
			out["termsDone"], out["termsTotal"] = done, total
		}
	}
}

type ShowProjection struct {
	SchemaVersion int    `json:"schemaVersion"`
	Status        string `json:"status"`
	Operation     string `json:"operationId"`
	Reason        string `json:"reason,omitempty"`
	Page          string `json:"page,omitempty"`
}

func OperationID(data json.RawMessage) string {
	var v ShowProjection
	_ = json.Unmarshal(data, &v)
	return v.Operation
}

func ThreadIDFromEntry(key string) string {
	const prefix = "thread:"
	if len(key) > len(prefix) && key[:len(prefix)] == prefix {
		return key[len(prefix):]
	}
	return ""
}

func RegionRef(instance, repo, view, region string) string {
	return fmt.Sprintf("xggit:%s:%s:view:%s:%s", instance, repo, view, region)
}
