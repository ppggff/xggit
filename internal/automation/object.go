package automation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
	"xggit/internal/address"
)

const MaxReadPaths = 32

type ByteRange struct {
	Offset int64  `json:"offset"`
	Length int    `json:"length"`
	Format string `json:"format"`
}

type ObjectRequest struct {
	Paths     []string   `json:"paths,omitempty"`
	Bytes     *ByteRange `json:"bytes,omitempty"`
	Label     string     `json:"label,omitempty"`
	Action    string     `json:"action"`
	URI       string     `json:"uri"`
	Include   []string   `json:"include,omitempty"`
	Limit     int        `json:"limit,omitempty"`
	Cursor    string     `json:"cursor,omitempty"`
	View      string     `json:"ifView,omitempty"`
	Selection string     `json:"ifSelection,omitempty"`
	Around    int        `json:"around,omitempty"`
}

func DecodeObject(b []byte) (ObjectRequest, address.Address, error) {
	var r ObjectRequest
	bad := errors.New("invalid_arguments")
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if len(b) > 32768 || !utf8.Valid(b) || d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF || r.Limit < 0 || r.Limit > 200 || r.Around < 0 || r.Around > 100 || len(r.Cursor) > 256 || len(r.View) > 128 || len(r.Selection) > 128 {
		return r, address.Address{}, bad
	}
	switch r.Action {
	case "inspect", "read", "resolve", "open", "alias", "select", "result", "mark":
	default:
		return r, address.Address{}, bad
	}
	a, err := address.Parse(r.URI)
	if err != nil {
		return r, a, err
	}
	for _, v := range r.Include {
		switch v {
		case "targets", "panels", "focus", "actions", "jobs", "find", "search", "history", "files", "comparison", "diff":
		default:
			return r, a, bad
		}
	}
	if a.Start > 0 && a.End-a.Start >= CLISourceLines {
		return r, a, bad
	}
	if err := r.validateAddress(a); err != nil {
		return r, a, err
	}
	return r, a, nil
}

// Reject selectors we cannot honor. In particular, a misspelled repository
// or revision must never fall back to the active view or HEAD.
func (r ObjectRequest) validateAddress(a address.Address) error {
	bad := errors.New("conflicting or unsupported address selectors")
	allowed := []string{}
	if a.Space != "app" {
		allowed = append(allowed, "source", "worktree")
	}
	kind, path, _ := strings.Cut(a.Path, "/")
	if kind == "blobs" && a.Space == "git" {
		if r.Action != "read" || path != "" || a.Start != 0 || len(r.Paths) < 2 || len(r.Paths) > MaxReadPaths {
			return fmt.Errorf("file read accepts up to %d paths without line ranges", MaxReadPaths)
		}
		for _, v := range r.Paths {
			if !CLISourcePath(v) || strings.IndexFunc(v, unicode.IsControl) >= 0 {
				return bad
			}
		}
	} else if len(r.Paths) > 0 {
		return bad
	}
	if b := r.Bytes; b != nil {
		if r.Action != "read" || a.Space != "git" || (kind != "blob" && kind != "blobs") || a.Start != 0 || r.Limit != 0 || r.Cursor != "" || b.Offset < 0 || b.Length < 1 || b.Length > CLISourceBytes || b.Format != "hex" && b.Format != "base64" {
			return fmt.Errorf("byte reads require a file, offset >= 0 and length 1..32768 without lines, --all, --limit or --cursor")
		}
		if len(r.Paths)*b.Length > 256<<10 {
			return fmt.Errorf("batch byte range exceeds 256 KiB; reduce --length or path count")
		}
	}
	if r.Action == "mark" && (a.Space != "git" || kind != "blob" && kind != "diff" || a.Start == 0) || r.Label != "" && (r.Action != "mark" || len(r.Label) > 320 || strings.ContainsAny(r.Label, "\r\n\x00")) {
		return bad
	}
	if len(r.Include) > 0 && a.Space != "ui" || r.Around > 0 && !strings.HasSuffix(a.Path, "selection") {
		return bad
	}
	if a.Start != 0 && !(a.Space == "ui" && strings.HasSuffix(a.Path, "/viewer/lines") || a.Space == "git" && path != "" && (kind == "blob" || kind == "diff" || kind == "blame")) {
		return bad
	}
	if r.Cursor != "" && (r.Action != "read" || a.Space == "git" && !slices.Contains([]string{"commits", "branches", "refs", "tags", "stashes", "tree", "blame", "blob", "diff", "workspace"}, kind)) {
		return bad
	}
	if r.Cursor != "" && a.Space != "git" && a.Space != "collab" && !a.UIFileList() {
		return bad
	}
	switch a.Space {
	case "app":
		switch a.Path {
		case "", "info":
			allowed = append(allowed, "brief")
		case "repositories":
			if r.Action == "alias" {
				allowed = append(allowed, "id", "name")
			} else {
				allowed = append(allowed, "id", "opened", "path")
				if len(a.Query) > 1 {
					return bad
				}
			}
		}
	case "ui":
		if a.Path == "result" {
			allowed = append(allowed, "id")
		}
		if a.Path == "current/files" && r.Action == "select" {
			allowed = append(allowed, "path")
		}
		if strings.HasSuffix(a.Path, "/viewer/visible") {
			allowed = append(allowed, "side")
		}
		if strings.HasSuffix(a.Path, "/viewer/lines") {
			allowed = append(allowed, "side")
			if a.Start == 0 {
				return bad
			}
		}
	case "collab":
		if r.Limit > 20 {
			return errors.New("Todo limit must be between 1 and 20")
		}
		allowed = append(allowed, "instance", "space")
		if a.Path == "receipt" {
			allowed = append(allowed, "key")
		}
	case "git":
		switch kind {
		case "commits":
			if a.Get("expr") != "" && a.Get("query") != "" {
				return bad
			}
			allowed = append(allowed, "ref", "path", "query", "expr", "follow", "unfiltered")
			if a.Get("follow") != "" && a.Get("path") == "" {
				return bad
			}
		case "tree", "blame":
			if kind == "tree" && path != "" && !CLISourcePath(path) {
				return bad
			}
			allowed = append(allowed, "rev")
		case "blob", "blobs":
			if a.Get("version") != "" && a.Get("version") != "worktree" && a.Get("version") != "index" {
				return bad
			}
			allowed = append(allowed, "rev", "version")
			if a.Get("rev") != "" && a.Get("version") != "" {
				return bad
			}
		case "diff":
			scope, err := DiffScope(a.Get("old"), a.Get("new"))
			if err != nil {
				return err
			}
			if scope != "" && path == "" && r.Action == "open" {
				return errors.New("use workspace to show the working tree or specify a tracked file with --path")
			}
			allowed = append(allowed, "commit", "parent", "old", "new", "side")
			if a.Get("commit") != "" && (a.Get("old") != "" || a.Get("new") != "") || a.Get("parent") != "" && a.Get("commit") == "" || path == "" && a.Get("side") != "" {
				return bad
			}
		case "workspace":
			if !slices.Contains([]string{"", "staged", "unstaged", "untracked", "all", "conflicts"}, path) {
				return bad
			}
		case "tag":
			if oid := a.Get("oid"); oid != "" && !CLIObjectID(oid) {
				return bad
			}
			allowed = append(allowed, "oid")
		case "branch", "commit":
		default:
			if path != "" {
				return bad
			}
		}
		if path == "" && (kind == "branch" || kind == "commit" || kind == "tag" || kind == "blob" || kind == "blame") || kind == "commits" && path != "" {
			return bad
		}
	}
	for k := range a.Query {
		if !slices.Contains(allowed, k) {
			return fmt.Errorf("unsupported query parameter %q for %s", k, a.Space)
		}
		switch k {
		case "opened", "brief", "follow", "unfiltered":
			if a.Get(k) != "true" {
				return bad
			}
		case "side":
			if a.Get(k) != "old" && a.Get(k) != "new" {
				return bad
			}
		}
	}
	return nil
}

// DiffScope maps Git-style endpoints to the existing working comparisons.
// Fully qualified refs remain available for branches named INDEX or WORKTREE.
func DiffScope(old, new string) (string, error) {
	switch {
	case old == "HEAD" && new == "WORKTREE":
		return "all", nil
	case old == "HEAD" && new == "INDEX":
		return "staged", nil
	case old == "INDEX" && new == "WORKTREE":
		return "unstaged", nil
	case old == "WORKTREE" || old == "INDEX" || new == "WORKTREE" || new == "INDEX":
		return "", errors.New("use HEAD WORKTREE, HEAD INDEX or INDEX WORKTREE; use refs/heads/ for branches named INDEX or WORKTREE")
	}
	return "", nil
}
