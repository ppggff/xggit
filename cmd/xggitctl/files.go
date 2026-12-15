package main

import (
	"context"
	"encoding/json"
	"errors"

	"xggit/internal/automation"
)

// The first pages are fetched together. Only incomplete files need a second
// request. Continue from their returned address, never resolve HEAD again.
func readAllFiles(ctx context.Context, c connection, r automation.ObjectRequest) (json.RawMessage, error) {
	raw, err := callObject(ctx, c, r, false)
	if err != nil {
		return nil, err
	}
	var envelope map[string]json.RawMessage
	var items []json.RawMessage
	invalid := &automation.Error{Code: "invalid_response", Message: "invalid file batch"}
	if json.Unmarshal(raw, &envelope) != nil || json.Unmarshal(envelope["items"], &items) != nil || len(items) != len(r.Paths) {
		return nil, invalid
	}
	complete := true
	budget := (8 << 20) - len(raw)
	for i, item := range items {
		var first struct{ Status, Address, Path string }
		if json.Unmarshal(item, &first) != nil || first.Path != r.Paths[i] || first.Address == "" {
			return nil, invalid
		}
		if first.Status != "current" {
			complete = false
			continue
		}
		merged, e := readAllPages(func(cursor string) (json.RawMessage, error) {
			if cursor == "" {
				return item, nil
			}
			page, e := callObject(ctx, c, automation.ObjectRequest{Action: "read", URI: first.Address, Cursor: cursor, Limit: r.Limit, View: r.View, Selection: r.Selection}, false)
			budget -= len(page)
			if budget < 0 {
				return nil, &automation.Error{Code: "page_limit", Message: "batch exceeds 8 MiB; read fewer paths at once"}
			}
			return page, e
		})
		if e != nil {
			var problem *automation.Error
			if !errors.As(e, &problem) || problem.Code == "page_limit" || problem.Code == "invalid_response" || ctx.Err() != nil {
				return nil, e
			}
			complete = false
			merged, _ = json.Marshal(map[string]any{"path": first.Path, "address": first.Address, "complete": false, "status": problem.Code})
		}
		items[i] = merged
	}
	envelope["items"], err = json.Marshal(items)
	if err != nil {
		return nil, err
	}
	envelope["complete"], _ = json.Marshal(complete)
	if complete {
		envelope["status"] = json.RawMessage(`"completed"`)
	}
	return json.Marshal(envelope)
}
