package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"xggit/internal/automation"
)

func (o *options) uiOption(name, value string) error {
	o.uiOptions = true
	r := &o.ui
	switch name {
	case "--page":
		r.Page = value
	case "--include":
		r.Include = strings.Split(value, ",")
	case "--if-view":
		r.View = value
	case "--at":
		r.Items = append(r.Items, automation.UIMarkItem{At: value})
	case "--label":
		if len(r.Items) == 0 {
			return usageError("--label requires a preceding --at")
		}
		r.Items[len(r.Items)-1].Label = value
	case "--group", "--revision", "--item":
		n, err := strconv.ParseUint(strings.TrimPrefix(value, "#"), 10, 64)
		if err != nil || n == 0 {
			return usageError("expected a positive UI mark number")
		}
		switch name {
		case "--group":
			r.Group = n
		case "--revision":
			r.Revision = n
		case "--item":
			if len(r.Items) == 0 {
				return usageError("--item requires a preceding --at")
			}
			r.Items[len(r.Items)-1].Number = n
		}
	}
	return nil
}

func uiCommand(ctx context.Context, o options) (json.RawMessage, error) {
	if o.verbose {
		return nil, usageError("unsupported UI options")
	}
	r := o.ui
	action := o.words[1]
	rest := o.words[2:]
	switch action {
	case "state":
		if len(rest) != 0 {
			return nil, usageError("ui state takes no positional arguments")
		}
	case "show":
		if len(rest) == 1 && r.Target == "" {
			r.Target = rest[0]
		} else if len(rest) != 0 || r.Target == "" {
			return nil, usageError("ui show requires a destination reference")
		}
	case "result":
		if len(rest) != 1 {
			return nil, usageError("ui result requires an operation ID")
		}
		r.Operation = rest[0]
	case "find", "filter", "background":
		find, err := uiFindArgs(action, rest, o)
		action = "find"
		if err != nil {
			return nil, err
		}
		r.Find = &find
		r.Operation = automation.NewCallID()
	case "mark":
		if len(rest) == 1 && rest[0] == "set" {
			action = "mark.set"
		} else if len(rest) == 2 && (rest[0] == "get" || rest[0] == "clear") && r.Group == 0 {
			action = "mark." + rest[0]
			n, err := strconv.ParseUint(strings.TrimPrefix(rest[1], "#"), 10, 64)
			if err != nil || n == 0 {
				return nil, usageError("expected a positive group number")
			}
			r.Group = n
		} else {
			return nil, usageError("specify ui mark set, get or clear")
		}
	}
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	req := automation.Request{Local: true, Method: "cli.ui." + action, Arguments: data}
	if o.wait {
		req.WaitMillis = 8000
	}
	if _, err := automation.DecodeUIRequest(req); err != nil {
		return nil, usageError("invalid UI arguments; see xggitctl ui --help")
	}
	c, err := directConnection(o)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	response, err := c.call(ctx, req)
	var lost *automation.Error
	if action == "find" && errors.As(err, &lost) && lost.Code == "connection_interrupted" {
		// A dropped response may follow a successful mutation. Recover only by
		// reading the original receipt, with the remaining wait budget.
		data, _ := json.Marshal(automation.UIRequest{Operation: r.Operation})
		remaining := max(0, req.WaitMillis-int(time.Since(started).Milliseconds()))
		if observed, e := c.call(ctx, automation.Request{Method: "cli.ui.find.result", Arguments: data, WaitMillis: remaining}); e == nil {
			response, err = observed, nil
		}
	}
	if err != nil {
		return nil, err
	}
	if o.wait && !response.Ready {
		return response.Data, &automation.Error{Code: "wait_timeout", Message: "UI wait deadline reached"}
	}
	if action == "find" {
		var state struct{ Status, Error string }
		if err := json.Unmarshal(response.Data, &state); err != nil {
			return nil, err
		}
		if state.Status == "failed" || state.Status == "invalid" || state.Status == "canceled" && r.Find.Action != "cancel" {
			return response.Data, &automation.Error{Code: "search_" + state.Status, Message: strings.TrimSpace(state.Status + " " + state.Error)}
		}
	}
	if action == "show" || action == "result" {
		var outcome struct{ Status, Reason string }
		if err := json.Unmarshal(response.Data, &outcome); err != nil {
			return nil, err
		}
		switch outcome.Status {
		case "failed", "rejected", "canceled":
			return response.Data, &automation.Error{Code: "execution_failed", Message: strings.TrimSpace(outcome.Status + " " + outcome.Reason)}
		}
	}
	return response.Data, nil
}

func uiFindArgs(scope string, words []string, o options) (automation.UIFindRequest, error) {
	r := automation.UIFindRequest{Query: o.query, Expr: o.expr, Join: o.join}
	if scope != "find" {
		r.Scope = scope
	}
	if len(words) < 1 || len(words) > 2 {
		return r, usageError("expected a UI search action and optional target")
	}
	r.Action = words[0]
	if len(words) == 2 {
		if words[1] == "" {
			return r, usageError("missing target")
		}
		if r.Action == "mode" {
			r.Mode = words[1]
		} else {
			r.Target = words[1]
		}
	}
	return r, nil
}

func printUI(out io.Writer, data json.RawMessage) {
	var v any
	if err := json.Unmarshal(data, &v); err == nil {
		w := json.NewEncoder(out)
		w.SetIndent("", "  ")
		_ = w.Encode(v)
		return
	}
	fmt.Fprintln(out, string(data))
}
