package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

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
	if o.context == "" || o.nameSet || o.verbose {
		return nil, usageError("UI commands require a named client context")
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
	case "find":
		find, err := uiFindArgs(rest, o.query)
		if err != nil {
			return nil, err
		}
		r.Find = &find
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
	req := automation.Request{Method: "cli.ui." + action, Arguments: data}
	if o.wait {
		req.WaitMillis = 8000
	}
	if _, err := automation.DecodeUIRequest(req); err != nil {
		return nil, usageError("invalid UI arguments; see xggitctl ui --help")
	}
	c, err := resolveContext(o)
	if err != nil {
		return nil, err
	}
	response, err := c.call(ctx, req)
	if err != nil {
		return nil, err
	}
	if o.wait && !response.Ready {
		return response.Data, &automation.Error{Code: "wait_timeout", Message: "UI wait deadline reached"}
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

func uiFindArgs(words []string, query *string) (automation.UIFindRequest, error) {
	if len(words) == 1 {
		return automation.UIFindRequest{Action: words[0], Query: query}, nil
	}
	if len(words) == 2 && words[0] == "mode" {
		return automation.UIFindRequest{Action: "mode", Mode: words[1], Query: query}, nil
	}
	return automation.UIFindRequest{}, usageError("expected ui find set --query TEXT, next, previous or mode filter|locate")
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
