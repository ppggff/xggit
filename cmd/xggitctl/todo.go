package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

func todoCommand(ctx context.Context, o options, input io.Reader) (json.RawMessage, error) {
	if o.context == "" || o.nameSet || o.verbose {
		return nil, usageError("Todo commands require a named client context")
	}
	action := o.words[1]
	write := action == "create" || action == "reply" || action == "update"
	r := o.todo
	switch action {
	case "list", "create":
		if len(o.words) != 2 {
			return nil, usageError("unexpected positional argument")
		}
	case "show", "reply", "update":
		if len(o.words) != 3 {
			return nil, usageError("specify a Todo or thread reference")
		}
		r.Target = o.words[2]
	}
	for i, item := range r.Items {
		if item.Action != "item" {
			continue
		}
		switch action {
		case "create":
			r.Items[i].Action = "add"
		case "show":
			if len(r.Items) != 1 || item.Note != nil || item.Excerpt || item.Position != 0 {
				return nil, usageError("specify one item number to show")
			}
			r.Item, r.Items = item.Ref, nil
		default:
			return nil, usageError("--item applies to todo create or todo show")
		}
	}
	c, err := resolveContext(o)
	if err != nil {
		return nil, err
	}
	if write {
		if !c.AuthorConfirmed {
			return nil, usageError("register the context's author first")
		}
		if action == "update" && o.bodySet {
			return nil, usageError("todo update only edits ordered references")
		}
		if o.bodyFile != "" {
			r.Body, err = todoBody(o.bodyFile, input)
			if err != nil {
				return nil, err
			}
		}
		if !utf8.ValidString(r.Body) || !utf8.ValidString(r.Title) {
			return nil, usageError("Todo title and body must be UTF-8")
		}
		if r.RequestKey == "" {
			r.RequestKey = collaboration.ID()
		}
	} else if o.bodySet {
		return nil, usageError("body options are only valid for create and reply")
	}
	arguments, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	req := automation.Request{Method: "cli.todo." + action, Arguments: arguments}
	if o.wait {
		req.WaitMillis = 5000
	}
	if _, err := automation.DecodeTodoRequest(req); err != nil {
		return nil, usageError("invalid Todo arguments; see xggitctl todo --help")
	}
	response, err := c.call(ctx, req)
	if err != nil {
		if write {
			var failure *automation.Error
			if errors.As(err, &failure) {
				return nil, &automation.Error{Code: failure.Code, Message: failure.Message + " (request key " + r.RequestKey + ")"}
			}
			return nil, fmt.Errorf("%w (request key %s)", err, r.RequestKey)
		}
		return nil, err
	}
	if o.wait && !response.Ready {
		return nil, &automation.Error{Code: "wait_timeout", Message: "no published changes; retry with the same revision"}
	}
	return response.Data, nil
}

func todoBody(file string, input io.Reader) (string, error) {
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return "", err
		}
		defer f.Close()
		input = f
	}
	data, err := io.ReadAll(io.LimitReader(input, 32769))
	if err != nil {
		return "", err
	}
	if len(data) > 32768 || !utf8.Valid(data) {
		return "", usageError("body must be UTF-8 and at most 32 KiB")
	}
	return string(data), nil
}

func printTodo(out io.Writer, data json.RawMessage) {
	type item struct {
		Number                              uint64
		Title, Body, Ref, SourceRef         string
		Author                              struct{ Name string }
		TargetNumber                        uint64
		Note, LocationStatus, Excerpt, Kind string
	}
	var v struct {
		Items        []item
		Item         *item
		Comments     []item
		Ref          string
		RequestKey   string
		Revision     uint64
		NextCursor   string
		SourceRead   *gitSourceText
		SelectedItem *item
	}
	if err := json.Unmarshal(data, &v); err != nil {
		fmt.Fprintln(out, terminalText(string(data)))
		return
	}
	if v.Item == nil {
		for _, i := range v.Items {
			fmt.Fprintf(out, "#%d %s\n  %s\n", i.Number, terminalText(i.Title), terminalText(i.Ref))
		}
	}
	if v.Item != nil {
		i := v.Item
		fmt.Fprintf(out, "#%d %s\n%s\n", i.Number, terminalText(i.Title), terminalText(i.Body))
		if i.SourceRef != "" {
			fmt.Fprintf(out, "Source %s\n", terminalText(i.SourceRef))
		}
		if v.SelectedItem != nil {
			v.Items = append(v.Items, *v.SelectedItem)
		}
		for _, link := range v.Items {
			fmt.Fprintf(out, "\n#%d %s", link.Number, terminalText(link.Title))
			if link.TargetNumber != 0 {
				fmt.Fprintf(out, " (#%d)", link.TargetNumber)
			}
			fmt.Fprintf(out, " [%s]\n  %s\n", terminalText(link.LocationStatus), terminalText(link.Ref))
			if link.Note != "" {
				fmt.Fprintln(out, terminalText(link.Note))
			}
			if link.Excerpt != "" {
				fmt.Fprintln(out, "Saved excerpt:")
				fmt.Fprintln(out, terminalText(link.Excerpt))
			}
		}
		for _, c := range v.Comments {
			fmt.Fprintf(out, "\n#%d %s\n%s\n", c.Number, terminalText(c.Author.Name), terminalText(c.Body))
		}
	}
	if v.SourceRead != nil {
		printGitSource(out, *v.SourceRead)
	}
	if v.Ref != "" {
		fmt.Fprintf(out, "Published %s (request key %s)\n", terminalText(v.Ref), terminalText(v.RequestKey))
	}
	fmt.Fprintf(out, "Revision %d\n", v.Revision)
	if v.NextCursor != "" {
		fmt.Fprintf(out, "Next cursor %s\n", terminalText(v.NextCursor))
	}
}
