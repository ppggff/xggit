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

	"golang.org/x/term"
	"xggit/internal/automation"
)

const usage = `Usage: xggitctl [--context NAME | --instance UUID [--state-dir DIR]] COMMAND [--json]

  status [--verbose]               Identify the running app and effective access
  context add NAME                Save a private client context (credential on stdin)
  ai register [--name NAME]       Register or resume the author of this context
  ai rename --name NAME           Set the current author's display name
  todo list [--repo ID] [--type TYPE] [--status STATUS] [--mentions-me]
  todo show REF [--item NUMBER] [--source | --around N] [--since REVISION] [--wait]
  todo create --repo ID --title TITLE [--body-file FILE]
  todo create --at-ref SOURCE --body-file FILE
  todo create --repo ID --title TITLE --type composite [--item REF [--note TEXT] [--excerpt]]...
  todo update REF --if-revision N --add-item REF [--note TEXT] [--excerpt]
  todo update REF --if-revision N --remove-item NUMBER
  todo update REF --if-revision N --move-item NUMBER --position N
  todo update REF --if-revision N --edit-item NUMBER --note TEXT
  todo reply REF [--parent REF] --body-file FILE
  git read --at-ref REF [--side old|new] [--lines N-M | --patch]
  git read --at-ref LIST_REF --cursor CURSOR
  git read --repo ID --commit OID [--parent N] [--path PATH]
  git read --repo ID --old OID --new OID [--path PATH]
  git read --repo ID --version head|index|worktree --path PATH [--worktree PATH]
  git read --repo ID --scope all|staged|unstaged|untracked|conflicts [--worktree PATH]
           [--path PATH] [--side old|new] [--lines N-M | --patch]
  ui state [--page ID] [--include targets,panels,focus,actions,jobs,find] [--wait]
  ui show REF --if-view TOKEN [--wait]
  ui result OPERATION [--wait]
  ui find set --query TEXT --if-view FIND_TOKEN
  ui find next|previous --if-view FIND_TOKEN
  ui find mode filter|locate --if-view FIND_TOKEN
  ui mark set --if-view TOKEN --at REF [--label TEXT] [--group ID --revision N]
  ui mark get ID
  ui mark clear ID --revision N

Get the instance and executable from Settings → Connections → Copy for AI.
Create an AI client and grant repository access in xggit before adding a context.
Use a different context for each author. An empty name uses the default AI #number.
Use '-' as the body file for stdin. Todo writes support --request-key for retries,
and --mention NUMBER to address a registered author. Read pagination uses --cursor.
Use ui state --include find for find.viewToken and the current match. Use an
empty --query to clear the locate text. Each find returns the next find token.
`

type options struct {
	context, instance, directory, name string
	words                              []string
	json, verbose, help, nameSet       bool
	todo                               automation.TodoRequest
	git                                automation.GitRequest
	ui                                 automation.UIRequest
	query                              *string
	uiOptions                          bool
	gitOptions, sourceOptions          bool
	todoOptions, bodySet, wait         bool
	bodyFile                           string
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
				repo = args[0]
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
		case "--context", "--instance", "--state-dir", "--name":
			if len(args) == 0 || strings.HasPrefix(args[0], "--") {
				return o, fmt.Errorf("missing argument for %s", arg)
			}
			value := args[0]
			args = args[1:]
			switch arg {
			case "--context":
				o.context = value
			case "--instance":
				o.instance = value
			case "--state-dir":
				o.directory = value
			case "--name":
				o.name, o.nameSet = value, true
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
	os.Exit(run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, input io.Reader, output, diagnostic io.Writer) int {
	o, err := parseArgs(args)
	if err != nil {
		return reportError(diagnostic, o.json, usageError(err.Error()), nil)
	}
	if o.help {
		fmt.Fprint(output, usage)
		return 0
	}
	result, err := execute(ctx, o, input, diagnostic)
	if err != nil {
		return reportError(diagnostic, o.json, err, result)
	}
	if o.json {
		if err := json.NewEncoder(output).Encode(result); err != nil {
			return reportError(diagnostic, o.json, err, nil)
		}
	} else if len(o.words) > 0 && o.words[0] == "todo" {
		printTodo(output, result)
	} else if o.words[0] == "git" {
		printGit(output, result)
	} else if o.words[0] == "ui" {
		printUI(output, result)
	} else {
		printText(output, result, o.verbose)
	}
	return 0
}

func execute(ctx context.Context, o options, input io.Reader, diagnostic io.Writer) (json.RawMessage, error) {
	switch strings.Join(o.words[:min(2, len(o.words))], " ") {
	case "status":
		if o.nameSet {
			return nil, usageError("status does not take an author name")
		}
		connection, err := resolveContext(o)
		if err != nil {
			return nil, err
		}
		response, err := connection.call(ctx, automation.Request{Method: "cli.status"})
		return response.Data, err
	case "context add":
		if len(o.words) != 3 || o.context != "" || o.nameSet || o.verbose {
			return nil, usageError("context add requires a new context name, an instance UUID and no --context")
		}
		return addContext(ctx, o, input, diagnostic)
	case "ai register", "ai rename":
		if len(o.words) != 2 || o.context == "" || o.verbose || o.words[1] == "rename" && !o.nameSet {
			return nil, usageError("ai register and ai rename require a named context; rename also requires --name")
		}
		return authorCommand(ctx, o)
	case "ui state", "ui show", "ui result", "ui mark", "ui find":
		return uiCommand(ctx, o)
	case "git read":
		return gitCommand(ctx, o)
	case "todo list", "todo show", "todo create", "todo reply", "todo update":
		return todoCommand(ctx, o, input)
	}
	return nil, usageError("unknown command; run xggitctl --help")
}

func readClientKey(input io.Reader, diagnostic io.Writer) (string, error) {
	var raw []byte
	var err error
	if file, ok := input.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		fmt.Fprint(diagnostic, "Client credential: ")
		raw, err = term.ReadPassword(int(file.Fd()))
		fmt.Fprintln(diagnostic)
	} else {
		raw, err = io.ReadAll(io.LimitReader(input, 129))
	}
	if err != nil || len(raw) > 128 {
		return "", usageError("could not read client credential from stdin")
	}
	key := strings.TrimSpace(string(raw))
	if !validKey(key) {
		return "", usageError("client credential must be a 64-character lowercase hex value")
	}
	return key, nil
}

func usageError(message string) error {
	return &automation.Error{Code: "invalid_arguments", Message: message}
}

func reportError(out io.Writer, asJSON bool, err error, result json.RawMessage) int {
	var e *automation.Error
	if !errors.As(err, &e) {
		e = &automation.Error{Code: "execution_failed", Message: err.Error()}
	}
	var operation struct{ OperationID, Status, Reason string }
	if len(result) > 0 {
		_ = json.Unmarshal(result, &operation)
	}
	if asJSON {
		diagnostic := map[string]any{"schemaVersion": 1, "status": "failed", "error": e}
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
		if operation.OperationID != "" {
			fmt.Fprintln(out, "Operation", operation.OperationID)
		}
	}
	switch e.Code {
	case "invalid_arguments":
		return 2
	case "app_unavailable", "instance_mismatch", "version_mismatch", "discovery_invalid", "stale_run", "connection_changed", "instance_unavailable":
		return 3
	case "permission_denied", "content_read_disabled":
		return 4
	case "not_found", "invalid_target", "revision_conflict", "request_key_conflict", "parent_mismatch", "cursor_expired", "source_unavailable", "source_changed", "source_ref_expired", "parent_required", "path_unavailable", "lines_unavailable", "view_changed", "target_changed", "revision_conflict_ui", "worktree_unavailable", "object_unavailable", "unknown_mention":
		return 5
	case "wait_timeout":
		return 7
	default:
		return 6
	}
}

func printText(out io.Writer, result json.RawMessage, verbose bool) {
	var v struct {
		AppVersion, Build, Channel, InstanceID, RunID, Context string
		Authenticated                                          bool
		Protocol                                               int
		Client                                                 *struct{ DisplayName, Access string }
		Author                                                 *struct{ DisplayName, ID string }
		Repositories                                           []struct {
			ID, Name string
			Opened   bool
		}
	}
	if err := json.Unmarshal(result, &v); err != nil {
		fmt.Fprintln(out, string(result))
		return
	}
	if v.AppVersion != "" {
		fmt.Fprintf(out, "xggit %s build %s (%s)\nInstance %s\n", v.AppVersion, v.Build, v.Channel, v.InstanceID)
		if verbose {
			fmt.Fprintf(out, "Run %s · protocol %d\n", v.RunID, v.Protocol)
		}
		if !v.Authenticated {
			fmt.Fprintln(out, "No client connected. Add a named context to see repository access.")
		}
	}
	if v.Context != "" {
		fmt.Fprintf(out, "Saved context %s for %s\n", v.Context, v.InstanceID)
	}
	if v.Client != nil {
		fmt.Fprintf(out, "Client %s (%s) · %d authorized repositories\n", v.Client.DisplayName, v.Client.Access, len(v.Repositories))
		for _, r := range v.Repositories {
			if verbose {
				fmt.Fprintf(out, "  %s · %s · open=%t\n", r.Name, r.ID, r.Opened)
			} else {
				fmt.Fprintln(out, " ", r.Name)
			}
		}
	}
	if v.Author != nil {
		fmt.Fprintf(out, "Author %s · %s\n", v.Author.DisplayName, v.Author.ID)
	}
}
