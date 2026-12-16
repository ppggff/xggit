// xggitctl connects to a running xggit using its private loopback endpoint.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"xggit/internal/automation"
)

type options struct {
	instance, directory           string
	words                         []string
	json, verbose, help, allPages bool
	todo                          automation.TodoRequest
	git                           automation.GitRequest
	ui                            automation.UIRequest
	query, expr                   *string
	join                          string
	noWait                        bool
	uiOptions                     bool
	gitOptions, sourceOptions     bool
	todoOptions, bodySet, wait    bool
	bodyFile                      string
}

func parseArgs(args []string) (options, error) {
	var o options
	var repo, ref, cursor string
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch arg {
		case "-h", "--help":
			o.help = true
		case "--json":
			o.json = true
		case "--verbose":
			o.verbose = true
		case "--source":
			o.sourceOptions, o.todo.Source = true, true
		case "--patch":
			o.gitOptions, o.git.Patch = true, true
		case "--repo", "--at-ref", "--cursor", "--parent":
			if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "--") {
				return o, fmt.Errorf("missing argument for %s", arg)
			}
			switch arg {
			case "--repo":
				if repo != "" {
					return o, errors.New("duplicate --repo")
				}
				repo = args[0]
				if repo == "." {
					var err error
					repo, err = os.Getwd()
					if err != nil {
						return o, err
					}
				}
			case "--at-ref":
				ref = args[0]
			case "--cursor":
				cursor = args[0]
			case "--parent":
				o.todo.Parent = args[0]
			}
			args = args[1:]
		case "--around", "--commit", "--old", "--new", "--version", "--scope", "--worktree", "--path", "--side", "--lines":
			if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "--") {
				return o, fmt.Errorf("missing argument for %s", arg)
			}
			if err := o.sourceOption(arg, args[0]); err != nil {
				return o, err
			}
			args = args[1:]
		case "--wait":
			o.wait = true
		case "--no-wait":
			o.noWait = true
		case "--expr", "--join":
			if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "--") {
				return o, usageError("missing " + arg + " value")
			}
			if arg == "--expr" && o.expr == nil {
				v := args[0]
				o.expr = &v
			} else if arg == "--join" && o.join == "" {
				o.join = strings.ToLower(args[0])
			} else {
				return o, usageError("duplicate " + arg)
			}
			args = args[1:]
		case "--mentions-me":
			o.todoOptions, o.todo.MentionsMe = true, true
		case "--item":
			if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "--") {
				return o, usageError("missing value for --item")
			}
			if len(o.words) != 0 && o.words[0] == "ui" || o.uiOptions {
				if err := o.uiOption(arg, args[0]); err != nil {
					return o, err
				}
			} else if err := o.todoOption(arg, args[0]); err != nil {
				return o, err
			}
			args = args[1:]
		case "--excerpt":
			if err := o.todoOption(arg, ""); err != nil {
				return o, err
			}
		case "--include", "--page", "--if-view", "--at", "--label", "--group", "--revision":
			if len(args) == 0 || strings.HasPrefix(args[0], "--") {
				return o, fmt.Errorf("missing argument for %s", arg)
			}
			if err := o.uiOption(arg, args[0]); err != nil {
				return o, err
			}
			args = args[1:]
		case "--query":
			if len(args) == 0 {
				return o, usageError("missing value for --query")
			}
			query := args[0]
			o.query, args = &query, args[1:]
		case "--type", "--status", "--limit", "--since", "--if-revision", "--mention", "--title", "--body-file", "--body", "--request-key":
			if len(args) == 0 || strings.HasPrefix(args[0], "--") {
				return o, fmt.Errorf("missing argument for %s", arg)
			}
			if err := o.todoOption(arg, args[0]); err != nil {
				return o, err
			}
			args = args[1:]
		case "--add-item", "--remove-item", "--move-item", "--edit-item", "--note", "--position":
			if len(args) == 0 || strings.HasPrefix(args[0], "--") {
				return o, fmt.Errorf("missing argument for %s", arg)
			}
			if err := o.todoOption(arg, args[0]); err != nil {
				return o, err
			}
			args = args[1:]
		case "--instance", "--state-dir":
			if len(args) == 0 || strings.HasPrefix(args[0], "--") {
				return o, fmt.Errorf("missing argument for %s", arg)
			}
			value := args[0]
			args = args[1:]
			switch arg {
			case "--instance":
				o.instance = value
			case "--state-dir":
				o.directory = value

			}
		default:
			if strings.HasPrefix(arg, "-") {
				return o, fmt.Errorf("unknown option %s", arg)
			}
			o.words = append(o.words, arg)
		}
	}
	if len(o.words) == 1 && o.words[0] == "help" {
		o.help = true
	}
	if len(o.words) == 0 && !o.help {
		return o, errors.New("specify a command or --help")
	}
	if len(o.words) != 0 {
		if o.expr != nil || o.join != "" || o.noWait {
			if len(o.words) < 2 || o.words[0] != "ui" || (o.words[1] != "find" && o.words[1] != "filter") || o.noWait && o.wait {
				return o, usageError("invalid UI search options")
			}
		}
		if o.query != nil {
			switch {
			case o.words[0] == "todo":
				o.todoOptions, o.todo.Query = true, *o.query
			case len(o.words) >= 2 && o.words[0] == "ui" && o.words[1] == "find":
			default:
				return o, usageError("--query requires a Todo command or ui find set")
			}
		}
		if o.uiOptions && o.words[0] != "ui" {
			return o, usageError("UI options require a ui command")
		}
		switch o.words[0] {
		case "ui":
			if o.gitOptions || o.todoOptions || o.sourceOptions || repo != "" || cursor != "" || o.todo.Parent != "" {
				return o, usageError("unexpected option for ui")
			}
			o.ui.Target = ref
		case "todo":
			if o.gitOptions {
				return o, errors.New("Git options are only valid for git read")
			}
			o.todo.Repository, o.todo.AtRef, o.todo.Cursor = repo, ref, cursor
		case "git":
			if o.sourceOptions || o.todoOptions || o.wait {
				return o, errors.New("Todo options are only valid for Todo commands")
			}
			if o.todo.Parent != "" {
				n, err := strconv.Atoi(o.todo.Parent)
				if err != nil || n < 1 {
					return o, errors.New("--parent requires a positive parent index")
				}
				o.git.Parent = n
			}
			o.git.Repository, o.git.AtRef, o.git.Cursor = repo, ref, cursor
		default:
			if o.wait || o.gitOptions || o.todoOptions || o.sourceOptions || repo != "" || ref != "" || cursor != "" || o.todo.Parent != "" {
				return o, errors.New("source options require git or todo")
			}
		}
	}
	return o, nil
}

func (o *options) todoOption(name, value string) error {
	o.todoOptions = true
	switch name {
	case "--item", "--add-item", "--remove-item", "--move-item", "--edit-item":
		action := map[string]string{"--item": "item", "--add-item": "add", "--remove-item": "remove", "--move-item": "move", "--edit-item": "note"}[name]
		o.todo.Items = append(o.todo.Items, automation.TodoItemRequest{Action: action, Ref: value})
	case "--note", "--excerpt", "--position":
		if len(o.todo.Items) == 0 {
			return usageError(name + " requires a preceding item")
		}
		item := &o.todo.Items[len(o.todo.Items)-1]
		switch name {
		case "--note":
			item.Note = &value
		case "--excerpt":
			item.Excerpt = true
		case "--position":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > 24 {
				return usageError("invalid item position")
			}
			item.Position = n
		}
	case "--type":
		o.todo.Kind = value
	case "--status":
		o.todo.Status = value
	case "--title":
		o.todo.Title = value
	case "--body-file", "--body":
		if o.bodySet {
			return errors.New("specify one body source")
		}
		o.bodySet = true
		if name == "--body-file" {
			if value == "" {
				return errors.New("body file must be a path or '-'")
			}
			o.bodyFile = value
		} else {
			o.todo.Body = value
		}
	case "--request-key":
		o.todo.RequestKey = value
	case "--limit", "--since", "--if-revision", "--mention":
		n, err := strconv.ParseUint(strings.TrimPrefix(value, "#"), 10, 64)
		if err != nil || n == 0 && name != "--since" || name == "--limit" && n > 20 {
			return fmt.Errorf("invalid value for %s", name)
		}
		switch name {
		case "--limit":
			o.todo.Limit = int(n)
		case "--since":
			o.todo.Since = &n
		case "--if-revision":
			o.todo.Revision = n
		case "--mention":
			o.todo.Mentions = append(o.todo.Mentions, n)
		}
	}
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(runCLI(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func runTyped(ctx context.Context, args []string, input io.Reader, output, diagnostic io.Writer) int {
	o, err := parseArgs(args)
	if err != nil {
		return reportError(diagnostic, o.json, usageError(err.Error()), nil)
	}
	if o.help {
		fmt.Fprint(output, objectHelp(cliLanguage()))
		return 0
	}
	result, err := execute(ctx, o, input, diagnostic)
	if err != nil {
		return reportError(diagnostic, o.json, err, result)
	}
	if o.json {
		if err := json.NewEncoder(output).Encode(withCallID(result, diagnostic)); err != nil {
			return reportError(diagnostic, o.json, err, nil)
		}
	} else if len(o.words) > 0 && o.words[0] == "todo" {
		printTodo(output, result)
	} else if o.words[0] == "git" {
		printGit(output, result)
	} else if o.words[0] == "ui" {
		printUI(output, result)
	} else {
		printUI(output, result)
	}
	return 0
}

func execute(ctx context.Context, o options, input io.Reader, diagnostic io.Writer) (json.RawMessage, error) {
	switch strings.Join(o.words[:min(2, len(o.words))], " ") {
	case "ui state", "ui show", "ui result", "ui mark", "ui find", "ui filter", "ui background":
		return uiCommand(ctx, o)
	case "git read":
		return gitCommand(ctx, o)
	case "todo list", "todo show", "todo create", "todo reply", "todo update":
		return todoCommand(ctx, o, input)
	}
	return nil, usageError("unknown command; run xggitctl --help")
}

func usageError(message string) error {
	return &automation.Error{Code: "invalid_arguments", Message: message}
}

func reportError(out io.Writer, asJSON bool, err error, result json.RawMessage) int {
	var e *automation.Error
	if !errors.As(err, &e) {
		e = &automation.Error{Code: "execution_failed", Message: err.Error()}
	}
	if e.Code == "binary_or_non_utf8" || e.Code == "source_too_large" {
		hint := "For file bytes use file read PATH --offset 0 --length 32 (hex)."
		if cliLanguage() == "zh" {
			hint = "读取文件字节可用 file read PATH --offset 0 --length 32（十六进制）。"
		}
		e = &automation.Error{Code: e.Code, Message: e.Message + " " + hint}
	}
	if usage, ok := out.(*usageDiagnostic); ok {
		usage.failure(e)
	}
	var operation struct{ OperationID, Status, Reason string }
	if len(result) > 0 {
		_ = json.Unmarshal(result, &operation)
	}
	var callID, hint string
	if u, ok := out.(*usageDiagnostic); ok {
		callID = u.event.CallID
		if u.endpoint.FeedbackEpoch != "" && (u.event.Issue == "unknown_command" || u.event.Issue == "unsupported_option" || u.event.Issue == "all_conflict" || e.Code == "capability_unavailable" || e.Code == "page_limit" || e.Code == "line_too_large" || e.Code == "source_too_large") {
			hint = "Local feedback enabled (memory only, no repository, UI or discussion changes). If blocked or using a workaround, report the limitation once after the task. See feedback --help. Omit repository details."
			if cliLanguage() == "zh" {
				hint = "本机反馈已开启，仅保存在内存，不改变仓库、界面或讨论。若因此受阻或绕行，任务后按 feedback --help 反馈一次，勿含仓库信息。"
			}
		}
	}
	if asJSON {
		diagnostic := map[string]any{"schemaVersion": 1, "status": "failed", "error": e}
		if callID != "" {
			diagnostic["callId"] = callID
		}
		if hint != "" {
			diagnostic["feedback"] = map[string]any{"enabled": true, "localOnly": true, "hint": hint}
		}
		if operation.OperationID != "" {
			diagnostic["operationId"] = operation.OperationID
			diagnostic["operationStatus"] = operation.Status
			if operation.Reason != "" {
				diagnostic["reason"] = operation.Reason
			}
		}
		_ = json.NewEncoder(out).Encode(diagnostic)
	} else {
		fmt.Fprintln(out, "xggitctl:", e)
		if callID != "" {
			fmt.Fprintln(out, "callId", callID)
		}
		if hint != "" {
			fmt.Fprintln(out, hint)
		}
		if operation.OperationID != "" {
			fmt.Fprintln(out, "Operation", operation.OperationID)
		}
	}
	switch e.Code {
	case "invalid_arguments", "context_removed":
		return 2
	case "connection_interrupted", "app_unavailable", "instance_mismatch", "version_mismatch", "discovery_invalid", "stale_run", "connection_changed", "instance_unavailable":
		return 3
	case "permission_denied", "content_read_disabled":
		return 4
	case "offset_out_of_range", "not_found", "invalid_target", "revision_conflict", "request_key_conflict", "parent_mismatch", "cursor_expired", "source_unavailable", "source_changed", "source_ref_expired", "parent_required", "path_unavailable", "lines_unavailable", "view_changed", "target_changed", "revision_conflict_ui", "worktree_unavailable", "object_unavailable", "unknown_mention":
		return 5
	case "wait_timeout":
		return 7
	default:
		return 6
	}
}
