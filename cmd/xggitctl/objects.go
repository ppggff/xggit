package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"xggit/internal/address"
	"xggit/internal/automation"
)

func runCLI(ctx context.Context, args []string, in io.Reader, out, diag io.Writer) (exit int) {
	asJSON := slices.Contains(args, "--json")
	fail := func(e error) int { return reportError(diag, asJSON, e, nil) }
	if len(args) == 0 || args[0] == "help" {
		return runGuide(args, true, out, diag)
	}
	if slices.Contains(args, "--context") {
		return fail(&automation.Error{Code: "context_removed", Message: "remove --context and specify the intended --state-dir or --instance"})
	}
	var command []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--state-dir", "--instance", "--repo", "--if-view", "--if-selection", "--lang":
			i++
		case "--json", "--verbose", "--wait":
		default:
			command = args[i:]
		}
		if command != nil {
			break
		}
	}
	if len(command) > 0 && command[0] == "feedback" {
		return runFeedback(ctx, args, out, diag)
	}
	if slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		return runGuide(args, true, out, diag)
	}
	if len(command) == 0 {
		return fail(usageError("missing command"))
	}
	if command[0] == "guide" || command[0] == "help" {
		return runGuide(args, command[0] == "help", out, diag)
	}
	if usage := beginUsage(args, command, diag); usage != nil {
		diag = usage
		defer func() { usage.finish(ctx, exit) }()
	}
	key := strings.Join(command[:min(2, len(command))], " ")
	if command[0] == "context" || command[0] == "ai" {
		return fail(usageError("client registration has been removed"))
	}
	if key == "git read" || key == "ui show" || key == "ui find" || key == "ui filter" || key == "ui background" || key == "ui mark" && len(command) > 2 && command[2] != "list" || command[0] == "todo" && key != "todo open" && len(command) > 1 {
		return runTyped(ctx, args, in, out, diag)
	}
	opts, req, wait, err := parseObject(args)
	if err != nil {
		return fail(usageError(err.Error()))
	}
	if usage, ok := diag.(*usageDiagnostic); ok {
		if t, e := address.Parse(req.URI); e == nil {
			kind, _, _ := strings.Cut(t.Path, "/")
			usage.event.Resource = t.Space + "/" + kind
		}
	}
	conn, err := directConnection(opts)
	if err != nil {
		return fail(err)
	}
	var data json.RawMessage
	if opts.allPages && len(req.Paths) > 0 {
		data, err = readAllFiles(ctx, conn, req)
	} else if opts.allPages {
		data, err = readAllPages(func(cursor string) (json.RawMessage, error) {
			req.Cursor = cursor
			return callObject(ctx, conn, req, wait)
		})
	} else {
		data, err = callObject(ctx, conn, req, wait)
	}
	if err != nil {
		return reportError(diag, asJSON, err, data)
	}
	data = withCallID(data, diag)
	if asJSON {
		fmt.Fprintln(out, string(data))
	} else {
		var v any
		d := json.NewDecoder(strings.NewReader(string(data)))
		d.UseNumber()
		if d.Decode(&v) != nil {
			return fail(fmt.Errorf("invalid response"))
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
	}
	return 0
}

func callObject(ctx context.Context, c connection, r automation.ObjectRequest, wait bool) (json.RawMessage, error) {
	deadline := time.Now().Add(15 * time.Second)
	for {
		raw, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		response, err := c.call(ctx, automation.Request{Method: "cli.object", Arguments: raw})
		if err != nil {
			return nil, err
		}
		var op struct{ Status, OperationID, Reason string }
		if err := json.Unmarshal(response.Data, &op); err != nil {
			return nil, err
		}
		if op.Status == "failed" || op.Status == "canceled" || op.Status == "rejected" {
			return response.Data, &automation.Error{Code: "execution_failed", Message: op.Reason}
		}
		if !wait || op.OperationID == "" || op.Status != "accepted" && op.Status != "running" && op.Status != "queued" {
			return response.Data, nil
		}
		if time.Now().After(deadline) {
			return response.Data, &automation.Error{Code: "wait_timeout", Message: "continue with ui result " + op.OperationID}
		}
		select {
		case <-ctx.Done():
			return response.Data, ctx.Err()
		case <-time.After(40 * time.Millisecond):
		}
		r = automation.ObjectRequest{Action: "result", URI: address.Address{Space: "ui", Path: "result"}.With("id", op.OperationID).String()}
	}
}

func parseObject(args []string) (options, automation.ObjectRequest, bool, error) {
	var o options
	var words []string
	fields := map[string]string{}
	r := automation.ObjectRequest{Action: "read"}
	wait := true
	bad := func(msg string) (options, automation.ObjectRequest, bool, error) { return o, r, false, errors.New(msg) }
	for i := 0; i < len(args); i++ {
		k := args[i]
		if k == "--" {
			words = append(words, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(k, "--") {
			words = append(words, k)
			continue
		}
		if _, ok := fields[k]; ok {
			return bad("duplicate " + k)
		}
		switch k {
		case "--json", "--wait", "--no-wait", "--selection", "--visible", "--brief", "--verbose", "--opened", "--stat", "--unfiltered", "--follow", "--all":
			fields[k] = "true"
		default:
			i++
			if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "--") {
				return bad("missing value for " + k)
			}
			fields[k] = args[i]
		}
	}
	take := func(k string) string { v := fields["--"+k]; delete(fields, "--"+k); return v }
	if len(words) == 0 {
		return bad("missing command")
	}
	take("json")
	o.instance = take("instance")
	o.directory = take("state-dir")
	if take("no-wait") != "" {
		wait = false
		if take("wait") != "" {
			return bad("conflicting wait options")
		}
	} else {
		take("wait")
	}
	r.View = take("if-view")
	r.Selection = take("if-selection")
	repo := take("repo")
	var err error
	var t address.Address
	at := func(space, path string) { t = address.Address{Space: space, Path: path} }
	bind := func(keys ...string) {
		for _, k := range keys {
			if v := take(k); v != "" {
				t = t.With(k, v)
			}
		}
	}
	rangeArg := func(v string) error {
		if v == "" {
			return nil
		}
		var tmp options
		if e := tmp.sourceOption("--lines", v); e != nil {
			return e
		}
		t.Start, t.End = tmp.git.Start, tmp.git.End
		return nil
	}
	uri := func(v string) { t, err = address.Parse(v) }
	n := len(words)
	cmd := strings.Join(words[:min(n, 2)], " ")
	if words[0] == "compare" {
		cmd = "compare"
	}
	if n == 2 && slices.Contains([]string{"read", "open", "inspect", "resolve", "mark"}, words[0]) {
		r.Action = words[0]
		uri(words[1])
		if r.Action == "mark" {
			r.Label = take("label")
		}
	} else {
		expected := 2
		switch cmd {
		case "status":
			expected = 1
			at("app", "info")
			bind("brief")
			take("verbose")
		case "repo list":
			at("app", "repositories")
			bind("opened")
			if repo != "" {
				t = t.With("id", repo)
				repo = ""
			}
		case "repo resolve":
			at("app", "repositories")
			dir := take("path")
			if dir == "" {
				dir = "."
			}
			dir, err = filepath.Abs(dir)
			t = t.With("path", dir)
		case "repo alias":
			if n != 4 {
				return bad("repo alias OLD NEW")
			}
			expected = 4
			r.Action = "alias"
			at("app", "repositories")
			t = t.With("id", words[2]).With("name", words[3])
		case "repo switch":
			if n != 3 || repo != "" {
				return bad("repo switch ALIAS")
			}
			expected = 3
			repo = words[2]
			at("ui", "repository")
			r.Action = "open"
		case "page list":
			at("ui", "tabs")
		case "page switch":
			if n != 3 {
				return bad("page switch ID")
			}
			expected = 3
			r.Action = "open"
			at("ui", "tabs/"+words[2])
		case "page top", "page refresh":
			r.Action = "open"
			at("ui", "current/"+words[1])
		case "back", "forward":
			expected = 1
			r.Action = "open"
			at("ui", cmd)
		case "history", "history latest", "history next", "history prev":
			r.Action = "open"
			at("ui", "history")
			if n == 1 {
				expected = 1
			} else {
				t.Path += "/" + words[1]
			}
		case "history head":
			r.Action = "open"
			at("git", "head")
		case "history select", "commit show", "commit open", "commit files":
			if n != 3 {
				return bad(cmd + " REV")
			}
			expected = 3
			if cmd == "commit files" {
				at("git", "diff")
				t = t.With("commit", words[2])
				bind("parent")
				take("stat")
			} else {
				at("git", "commit/"+words[2])
				if cmd != "commit show" {
					r.Action = "open"
				}
			}
		case "history list":
			at("git", "commits")
			if fields["--expr"] != "" && fields["--query"] != "" {
				return bad("choose --expr or --query")
			}
			bind("ref", "path", "follow", "unfiltered", "query", "expr")
		case "branch list", "tag list", "worktree list":
			at("git", map[string]string{"branch": "branches", "tag": "tags", "worktree": "worktrees"}[words[0]])
		case "file list":
			at("ui", "current/files")
			if rev := take("rev"); rev != "" {
				at("git", "tree")
				t = t.With("rev", rev)
			}
		case "file next", "file prev":
			at("ui", "current/files/"+words[1])
			r.Action = "open"
		case "file select":
			if n != 3 {
				return bad("file select PATH")
			}
			expected = 3
			at("ui", "current/files")
			t = t.With("path", words[2])
			r.Action = "select"
		case "file read", "file open", "file blame", "blame read":
			if n < 3 || n != 3 && cmd != "file read" {
				return bad(cmd + " PATH")
			}
			expected = n
			at("git", "blob/"+words[2])
			if n > 3 {
				at("git", "blobs")
				r.Paths = words[2:]
			}
			if cmd == "file blame" || cmd == "blame read" {
				t.Path = "blame/" + words[2]
			}
			if cmd == "file open" || cmd == "file blame" {
				r.Action = "open"
			}
			bind("rev", "version")
			if line := take("line"); line != "" {
				err = rangeArg(line)
			}
		case "diff read", "diff files", "compare":
			if cmd == "compare" {
				if n != 3 {
					return bad("compare OLD NEW")
				}
				r.Action = "open"
				words = append([]string{"diff"}, words...)
				n++
			}
			if ref := take("at-ref"); ref != "" {
				uri(ref)
				if err == nil && (t.Space != "git" || t.Path != "diff" && !strings.HasPrefix(t.Path, "diff/")) {
					return bad("expected Git diff address")
				}
			} else if n == 4 {
				expected = 4
				at("git", "diff")
				t = t.With("old", words[2]).With("new", words[3])
				if path := take("path"); path != "" {
					t.Path += "/" + path
				}
			} else {
				return bad("diff read --at-ref URI or diff read OLD NEW --path PATH")
			}
			take("stat")
			bind("side")
		case "ui state":
			// Preserve the state projection (including actions as an availability map).
			// Explicit inspect uses a separate list of supported address operations.
			r.Action = "read"
			at("ui", "")
			if id := take("page"); id != "" {
				t.Path = "tabs/" + id
			}
			base := "current"
			if t.Path != "" {
				base = t.Path
			}
			if take("selection") != "" {
				t.Path = base + "/viewer/selection"
			} else if take("visible") != "" {
				t.Path = base + "/viewer/visible"
				bind("side")
			} else if fields["--lines"] != "" {
				t.Path = base + "/viewer/lines"
				bind("side")
			}
		case "ui open":
			if n != 3 {
				return bad("ui open URI")
			}
			expected = 3
			uri(words[2])
			r.Action = "open"
		case "ui result":
			if n != 3 {
				return bad("ui result OPERATION_ID")
			}
			expected = 3
			r.Action = "result"
			at("ui", "result")
			t = t.With("id", words[2])
		case "ui mark":
			if n != 3 || words[2] != "list" {
				return bad("ui mark list")
			}
			expected = 3
			at("ui", "marks")
		case "workspace list":
			scope := take("scope")
			if scope == "" {
				scope = "all"
			}
			at("git", "workspace/"+scope)
		case "workspace":
			expected = 1
			at("ui", "workspace")
			r.Action = "open"
		case "todo open":
			r.Action = "open"
			at("collab", "todos")
			if n == 3 {
				expected = 3
				if strings.HasPrefix(words[2], "xggit://") {
					uri(words[2])
					if err == nil && t.Space != "collab" {
						return bad("expected a Todo or discussion address")
					}
				} else if fields := strings.Split(words[2], ":"); len(fields) == 5 && fields[0] == "xggit" {
					t.Path = fields[3] + "/" + fields[4]
					if repo == "" {
						repo = fields[2]
					}
					t = t.With("instance", fields[1]).With("space", fields[2])
				} else {
					t.Path = "todo/" + words[2]
				}
			}
		case "receipt get":
			at("collab", "receipt")
			bind("request-key")
			t = t.With("key", t.Get("request-key"))
			delete(t.Query, "request-key")
		case "author list":
			at("collab", "authors")
		default:
			return bad("unknown command: " + cmd + "; use --help")
		}
		if n != expected {
			return bad("unexpected arguments for " + cmd)
		}
	}
	if err != nil {
		return bad(err.Error())
	}
	if repo != "" {
		if t.Space == "app" || t.Repo != "" {
			return bad("repository specified twice")
		}
		t.Repo = repo
	}
	if t.Repo == "." {
		t.Repo, err = filepath.Abs(".")
		if err != nil {
			return bad(err.Error())
		}
	}
	if v := take("lines"); v != "" {
		if t.Start > 0 || t.Space == "ui" && !strings.HasSuffix(t.Path, "/lines") {
			return bad("conflicting line range")
		}
		if err = rangeArg(v); err != nil {
			return bad(err.Error())
		}
	}
	if v := take("around"); v != "" {
		r.Around, err = strconv.Atoi(v)
		if err != nil || r.Around < 0 || r.Around > 100 || !strings.HasSuffix(t.Path, "selection") {
			return bad("--around requires selection and 0-100 lines")
		}
	}
	if v := take("include"); v != "" {
		if t.Space != "app" || t.Path != "repositories" || v != "sources" {
			r.Include = strings.Split(v, ",")
		}
	}
	if v := take("limit"); v != "" {
		r.Limit, err = strconv.Atoi(v)
		if err != nil || r.Limit < 1 || r.Limit > 200 {
			return bad("--limit 1-200")
		}
	}
	r.Cursor = take("cursor")
	offset, length, format := take("offset"), take("length"), take("format")
	if offset != "" || length != "" || format != "" {
		b := &automation.ByteRange{Length: automation.CLISourceBytes, Format: "hex"}
		if offset != "" {
			b.Offset, err = strconv.ParseInt(offset, 10, 64)
			if err != nil {
				return bad("invalid --offset")
			}
		}
		if length != "" {
			b.Length, err = strconv.Atoi(length)
			if err != nil {
				return bad("invalid --length")
			}
		}
		if format != "" {
			b.Format = format
		}
		r.Bytes = b
	}
	if take("all") != "" {
		kind, _, _ := strings.Cut(t.Path, "/")
		pagedGit := t.Space == "git" && slices.Contains([]string{"diff", "blob", "blobs", "workspace", "tree"}, kind)
		if r.Action != "read" || (!pagedGit && !t.UIFileList()) || t.Start != 0 || r.Cursor != "" || r.Limit != 0 {
			return bad("--all requires a file list, file, diff or workspace read without --lines, --limit or --cursor")
		}
		o.allPages = true
		r.Limit = 200
	}
	for k := range fields {
		return bad("unsupported option: " + k)
	}
	r.URI = t.String()
	raw, _ := json.Marshal(r)
	if _, _, e := automation.DecodeObject(raw); e != nil {
		return bad(e.Error())
	}
	return o, r, wait, nil
}
