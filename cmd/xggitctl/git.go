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

func (o *options) sourceOption(name, value string) error {
	if name == "--around" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > automation.CLISourceLines/2 {
			return usageError("--around requires 0-100 surrounding lines")
		}
		o.sourceOptions, o.todo.Around = true, &n
		return nil
	}
	o.gitOptions = true
	switch name {
	case "--commit":
		o.git.Commit = value
	case "--old":
		o.git.Old = value
	case "--new":
		o.git.New = value
	case "--version":
		o.git.Version = value
	case "--scope":
		o.git.Scope = value
	case "--worktree":
		o.git.Worktree = value
	case "--path":
		o.git.Path = value
	case "--side":
		o.git.Side = value
	case "--lines":
		first, last, rangeSet := strings.Cut(value, "-")
		if !rangeSet {
			last = first
		}
		start, e1 := strconv.Atoi(first)
		end, e2 := strconv.Atoi(last)
		if e1 != nil || e2 != nil || start < 1 || end < start || end-start >= automation.CLISourceLines || end > 1000000000 {
			return usageError("--lines requires a positive range of up to 200 lines")
		}
		o.git.Start, o.git.End = start, end
	}
	return nil
}

func gitCommand(ctx context.Context, o options) (json.RawMessage, error) {
	if o.context == "" || o.nameSet || o.verbose || len(o.words) != 2 {
		return nil, usageError("git read requires a named client context")
	}
	data, err := json.Marshal(o.git)
	if err != nil {
		return nil, err
	}
	req := automation.Request{Method: "cli.git.read", Arguments: data}
	if _, err := automation.DecodeGitRequest(req); err != nil {
		return nil, usageError("invalid Git arguments; see xggitctl git --help")
	}
	c, err := resolveContext(o)
	if err != nil {
		return nil, err
	}
	response, err := c.call(ctx, req)
	return response.Data, err
}

type gitSourceText struct {
	Status, Reason, Commit, Subject, Old, New, Scope, Worktree, Path, Side, Version string
	Ref, SourceRef, NextCursor, Patch                                               string
	Truncated                                                                       bool
	Files                                                                           []struct{ Path, OldPath, Status, Ref, Problem string }
	Lines                                                                           []struct {
		Number int
		Text   string
	}
}

func printGit(out io.Writer, data json.RawMessage) {
	var result struct{ Source gitSourceText }
	if err := json.Unmarshal(data, &result); err != nil {
		fmt.Fprintln(out, string(data))
		return
	}
	printGitSource(out, result.Source)
}

func printGitSource(out io.Writer, s gitSourceText) {
	if s.Status != "current" {
		fmt.Fprintln(out, "Source", s.Status, s.Reason)
		return
	}
	if s.Commit != "" {
		fmt.Fprintln(out, s.Commit, terminalText(s.Subject))
	}
	if s.Old != "" || s.New != "" {
		fmt.Fprintf(out, "%s -> %s\n", s.Old, s.New)
	}
	if s.Worktree != "" {
		fmt.Fprintf(out, "%q %s\n", s.Worktree, s.Scope)
	}
	if s.Path != "" {
		fmt.Fprintf(out, "%q %s %s\n", s.Path, s.Version, s.Side)
	}
	for _, f := range s.Files {
		fmt.Fprintf(out, "%s %q", f.Status, f.Path)
		if f.OldPath != "" && f.OldPath != f.Path {
			fmt.Fprintf(out, " (old %q)", f.OldPath)
		}
		fmt.Fprintln(out, f.Ref, f.Problem)
	}
	for _, line := range s.Lines {
		fmt.Fprintf(out, "%5d %s\n", line.Number, terminalText(line.Text))
	}
	if s.Patch != "" {
		fmt.Fprint(out, terminalText(s.Patch))
	}
	if s.Ref != "" {
		fmt.Fprintln(out, "File", s.Ref)
	}
	if s.SourceRef != "" {
		fmt.Fprintln(out, "Discussion source", s.SourceRef)
	}
	if s.NextCursor != "" {
		fmt.Fprintln(out, "Next cursor", s.NextCursor)
	}
	if s.Truncated {
		fmt.Fprintln(out, "Source truncated")
	}
}

func terminalText(text string) string {
	var safe strings.Builder
	for _, ch := range text {
		if ch == '\n' || ch == '\t' || ch >= ' ' && (ch < 0x7f || ch >= 0xa0) {
			safe.WriteRune(ch)
		} else {
			fmt.Fprintf(&safe, "\\x%02x", ch)
		}
	}
	return safe.String()
}
