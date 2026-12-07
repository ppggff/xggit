package automation

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path"
	"strings"
	"unicode/utf8"
)

const (
	CLISourceLines = 200
	CLISourceBytes = 32 << 10
)

type GitRequest struct {
	Repository string `json:"repository,omitempty"`
	AtRef      string `json:"atRef,omitempty"`
	Commit     string `json:"commit,omitempty"`
	Old        string `json:"old,omitempty"`
	New        string `json:"new,omitempty"`
	Parent     int    `json:"parent,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	Scope      string `json:"scope,omitempty"`
	Version    string `json:"version,omitempty"`
	Path       string `json:"path,omitempty"`
	Side       string `json:"side,omitempty"`
	Start      int    `json:"start,omitempty"`
	End        int    `json:"end,omitempty"`
	Patch      bool   `json:"patch,omitempty"`
	Cursor     string `json:"cursor,omitempty"`
}

func CLIObjectID(v string) bool {
	return (len(v) == 40 || len(v) == 64) && validHex(v, len(v))
}

func CLISourcePath(v string) bool {
	for _, component := range strings.Split(v, "/") {
		if strings.EqualFold(strings.TrimRight(component, ". "), ".git") {
			return false
		}
	}
	return v != "" && v != "." && v != ".." && len(v) <= 4096 && utf8.ValidString(v) &&
		!strings.ContainsRune(v, 0) && !path.IsAbs(v) && path.Clean(v) == v && !strings.HasPrefix(v, "../")
}

func DecodeGitRequest(req Request) (GitRequest, error) {
	var g GitRequest
	bad := errors.New("invalid_arguments")
	if req.WaitMillis != 0 || len(req.Arguments) > 32<<10 || !utf8.Valid(req.Arguments) ||
		!bytes.HasPrefix(bytes.TrimSpace(req.Arguments), []byte("{")) {
		return g, bad
	}
	d := json.NewDecoder(bytes.NewReader(req.Arguments))
	d.DisallowUnknownFields()
	if d.Decode(&g) != nil || d.Decode(new(any)) != io.EOF || !g.valid() {
		return g, bad
	}
	return g, nil
}

func (g GitRequest) valid() bool {
	if len(g.Repository) > 128 || len(g.AtRef) > 320 || len(g.Worktree) > 4096 || strings.ContainsRune(g.Worktree, 0) ||
		len(g.Cursor) > 128 || g.Path != "" && !CLISourcePath(g.Path) ||
		g.Side != "" && g.Side != "old" && g.Side != "new" ||
		g.Start < 0 || g.End < g.Start || g.End > 1000000000 || g.End-g.Start >= CLISourceLines ||
		g.Start == 0 && g.End != 0 || g.Parent < 0 || g.Parent > 1024 ||
		g.Patch && (g.Side != "" || g.Start != 0) {
		return false
	}
	pair := g.Old != "" || g.New != ""
	if pair && (!CLIObjectID(g.Old) || !CLIObjectID(g.New)) || g.Commit != "" && !CLIObjectID(g.Commit) {
		return false
	}
	if g.AtRef != "" {
		return g.Repository == "" && g.Commit == "" && g.Scope == "" && g.Version == "" &&
			!pair && g.Parent == 0 && g.Path == "" && g.Worktree == "" && (g.Cursor == "" || g.Side == "" && g.Start == 0 && !g.Patch)
	}
	if g.Repository == "" || g.Path == "" && (g.Side != "" || g.Start != 0 || g.Patch) || g.Path != "" && g.Cursor != "" {
		return false
	}
	if g.Commit != "" || pair {
		return g.Scope == "" && g.Version == "" && g.Worktree == "" && !(pair && (g.Commit != "" || g.Parent != 0))
	}
	if g.Parent != 0 || (g.Scope == "") == (g.Version == "") {
		return false
	}
	if g.Version != "" {
		return g.Path != "" && g.Side == "" && !g.Patch && (g.Version == "head" || g.Version == "index" || g.Version == "worktree")
	}
	switch g.Scope {
	case "all", "staged", "unstaged", "untracked", "conflicts":
		return true
	}
	return false
}
