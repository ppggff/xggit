// Package sourceread resolves bounded Git sources independently of the UI.
package sourceread

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
)

const filePageSize = 8

// Target is a request enriched with server-verified location and version data.
// Expected is present for mutable file references. It covers both sides.
type Target struct {
	automation.GitRequest
	Anchor       collaboration.Anchor
	Expected     string
	WorktreeHead *string
	FixedVersion string
	SourceDigest string
	PinLine      bool
	// An anchor emitted by a file read can be positioned in source.
	// Diff selection and discussion anchors require the original Diff row.
	SourceLine bool
	// Optional bounded projection of a whole file. Never affects a fixed line anchor.
	LineOffset, LineLimit     int
	LineByteOffset, PageBytes int
	// The object reader pages a single verified patch without a second Git read.
	PagePatch bool
}

func (t Target) RequiresDiffLine() bool {
	a := t.Anchor
	return a.Kind == "line" && !t.SourceLine && (a.Old != a.New || a.Worktree != "")
}

type Reference struct {
	Target Target
	Anchor collaboration.Anchor // only verified fixed locations can be published
}

// ReadingFile carries the resolved file identity into a later UI open. A
// source-only file uses source line coordinates even inside a change list.
type ReadingFile struct {
	File        gitread.File
	SourceOnly  bool
	fingerprint string
}

type Result struct {
	PatchData      []byte     `json:"-"`
	Status         string     `json:"status"`
	ContentDigest  string     `json:"-"`
	Reason         string     `json:"reason,omitempty"`
	Kind           string     `json:"kind,omitempty"`
	Commit         string     `json:"commit,omitempty"`
	Parents        []string   `json:"parents,omitempty"`
	Subject        string     `json:"subject,omitempty"`
	Old            string     `json:"old,omitempty"`
	New            string     `json:"new,omitempty"`
	Scope          string     `json:"scope,omitempty"`
	Worktree       string     `json:"worktree,omitempty"`
	Head           string     `json:"head,omitempty"`
	Files          []File     `json:"files,omitempty"`
	NextCursor     string     `json:"nextCursor,omitempty"`
	Path           string     `json:"path,omitempty"`
	Side           string     `json:"side,omitempty"`
	Version        string     `json:"version,omitempty"`
	Object         string     `json:"object,omitempty"`
	Line           int        `json:"line,omitempty"`
	EndLine        int        `json:"endLine,omitempty"`
	Lines          []Line     `json:"lines,omitempty"`
	Patch          string     `json:"patch,omitempty"`
	Truncated      bool       `json:"truncated,omitempty"`
	Ref            string     `json:"ref,omitempty"`
	SourceRef      string     `json:"sourceRef,omitempty"`
	TotalFiles     int        `json:"-"`
	TotalLines     int        `json:"-"`
	PartialLine    bool       `json:"partialLine,omitempty"`
	LineByteOffset int        `json:"lineByteOffset,omitempty"`
	NextPage       TextPage   `json:"-"`
	RootRef        *Reference `json:"-"`
	FileRef        *Reference `json:"-"`

	Reading *ReadingFile `json:"-"`
}

type Line struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
}

type File struct {
	Path     string     `json:"path"`
	OldPath  string     `json:"oldPath,omitempty"`
	Status   string     `json:"status"`
	Ref      string     `json:"ref,omitempty"`
	Problem  string     `json:"problem,omitempty"`
	Location *Reference `json:"-"`
}

type problem struct{ code string }

func (p problem) Error() string { return p.code }

func Failure(err error) Result {
	var p problem
	code := "source_unavailable"
	switch {
	case errors.As(err, &p):
		return Result{Status: p.code, Reason: err.Error()}
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		code = "query_canceled"
	case errors.Is(err, gitread.ErrUnsupported), errors.Is(err, gitread.ErrGitUnavailable) && !errors.Is(err, gitread.ErrSSH):
		code = "capability_unavailable"
	case errors.Is(err, gitread.ErrSSH):
		code = "ssh_unavailable"
	case errors.Is(err, gitread.ErrObjectUnavailable):
		code = "object_unavailable"
	case errors.Is(err, gitread.ErrOffset):
		code = "offset_out_of_range"
	case errors.Is(err, gitread.ErrIndexChanged):
		code = "source_changed"
	case errors.Is(err, gitread.ErrLimit):
		code = "source_too_large"
	case errors.Is(err, os.ErrNotExist):
		code = "path_unavailable"
	}
	return Result{Status: code, Reason: code}
}

func Read(ctx context.Context, binding *gitread.Binding, location, identity string, t Target, around int) Result {
	repo, err := gitread.Open(gitread.WithBinding(ctx, binding), location)
	if err == nil && repo.Identity() != identity {
		err = problem{"repository_changed"}
	}
	if err == nil && t.Worktree != "" && t.Worktree != repo.Location() {
		repo, err = worktree(ctx, repo, t.Worktree)
	}
	if err == nil {
		var result Result
		result, err = read(ctx, repo, t, around)
		if err == nil && t.Scope != "" {
			err = verifyHead(ctx, repo)
		}
		if err == nil {
			result.Status = "current"
			return result
		}
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return Failure(err)
}

func verifyHead(ctx context.Context, repo *gitread.Repo) error {
	head, err := repo.Resolve(ctx, "HEAD")
	if errors.Is(err, gitread.ErrSSH) || ctx.Err() != nil {
		return err
	}
	if head == repo.Head && (err == nil || head == "") {
		return nil
	}
	return problem{"source_changed"}
}

func worktree(ctx context.Context, repo *gitread.Repo, location string) (*gitread.Repo, error) {
	if repo.Endpoint.Host == "" && filepath.IsAbs(location) {
		if canonical, err := filepath.EvalSymlinks(location); err == nil {
			location = canonical
		}
		if location == repo.Location() && !repo.Bare {
			return repo, nil
		}
	}
	trees, err := repo.Worktrees(ctx)
	if err != nil {
		return nil, err
	}
	for _, w := range trees {
		if repo.At(w.Path) != location && w.Path != location || w.Bare {
			continue
		}
		selected, err := gitread.Open(repo.Context(ctx), repo.At(w.Path))
		if err != nil {
			return nil, err
		}
		if selected.Identity() == repo.Identity() && selected.Location() == repo.At(w.Path) {
			return selected, nil
		}
		break
	}
	return nil, problem{"worktree_unavailable"}
}

func read(ctx context.Context, repo *gitread.Repo, t Target, around int) (Result, error) {
	r := Result{}
	if t.Version != "" {
		return versionFile(ctx, repo, t, around)
	}
	if t.Anchor.Snapshot != "" || t.Anchor.Kind == "working" && (t.Worktree == "" || t.Scope == "") ||
		t.Anchor.Kind == "line" && t.Worktree != "" && t.Scope == "" {
		return r, problem{"source_unavailable"}
	}
	c, err := comparison(ctx, repo, t, &r)
	if err != nil {
		return r, err
	}
	if c.Scope != "" {
		t.Worktree = repo.Location()
		t.WorktreeHead = &repo.Head
	}
	if t.Path != "" {
		return comparisonFile(ctx, repo, c, t, r, around)
	}
	return filePage(ctx, repo, c, t, r)
}

func fullCommit(ctx context.Context, repo *gitread.Repo, oid string) (gitread.Commit, error) {
	if !automation.CLIObjectID(oid) {
		return gitread.Commit{}, problem{"source_unavailable"}
	}
	c, err := repo.Commit(ctx, oid)
	if err == nil && c.OID != oid {
		err = problem{"object_unavailable"}
	}
	return c, err
}

func comparison(ctx context.Context, repo *gitread.Repo, t Target, r *Result) (gitread.Comparison, error) {
	c := gitread.Comparison{Old: t.Old, New: t.New, Scope: t.Scope}
	switch {
	case t.Scope != "":
		if repo.Bare {
			return c, problem{"capability_unavailable"}
		}
		if t.WorktreeHead != nil && *t.WorktreeHead != repo.Head || t.Anchor.Kind != "" && repo.Head != t.Anchor.OID {
			return c, problem{"source_changed"}
		}
		r.Kind, r.Scope, r.Worktree, r.Head = "working", t.Scope, repo.Location(), repo.Head
		head := repo.Head
		if head == "" {
			head = repo.EmptyTree
		}
		switch t.Scope {
		case "all":
			r.Old, r.New = head, "WORKTREE"
		case "staged":
			r.Old, r.New = head, "INDEX"
		case "unstaged", "conflicts":
			r.Old, r.New = "INDEX", "WORKTREE"
		case "untracked":
			r.New = "WORKTREE"
		}
		return c, nil
	case t.Commit != "":
		commit, err := fullCommit(ctx, repo, t.Commit)
		if err != nil {
			return c, err
		}
		r.Kind, r.Commit, r.Parents, r.Subject = "commit", commit.OID, commit.Parents, boundedText(commit.Subject(), 2048)
		c.New = commit.OID
		switch {
		case t.Old != "":
			if t.Old != repo.EmptyTree && !contains(commit.Parents, t.Old) || t.Old == repo.EmptyTree && len(commit.Parents) != 0 {
				return c, problem{"source_changed"}
			}
		case len(commit.Parents) == 0 && t.Parent == 0:
			if commit.Shallow {
				return c, problem{"object_unavailable"}
			}
			c.Old = repo.EmptyTree
		case t.Parent > 0 && t.Parent <= len(commit.Parents):
			c.Old = commit.Parents[t.Parent-1]
		case len(commit.Parents) == 1 && t.Parent == 0:
			c.Old = commit.Parents[0]
		default:
			return c, problem{"parent_required"}
		}
	default:
		if _, err := fullCommit(ctx, repo, c.New); err != nil {
			return c, err
		}
		if c.Old != repo.EmptyTree {
			if _, err := fullCommit(ctx, repo, c.Old); err != nil {
				return c, err
			}
		}
		r.Kind = "comparison"
	}
	r.Old, r.New = c.Old, c.New
	return c, nil
}

func changedFiles(ctx context.Context, repo *gitread.Repo, c gitread.Comparison) ([]gitread.File, error) {
	files, err := detailread.Files(ctx, repo, detailread.FilesRequest{Comparison: c, Scope: c.Scope, WithoutStatistics: true})
	return files.Files, err
}

func filePage(ctx context.Context, repo *gitread.Repo, c gitread.Comparison, t Target, r Result) (Result, error) {
	files, err := changedFiles(ctx, repo, c)
	if err != nil {
		return r, err
	}
	if t.Anchor.Kind == "working" && !t.Anchor.ScopeOnly && len(files) == 0 {
		return r, problem{"source_changed"}
	}
	r.TotalFiles = len(files)
	key := filesKey(r, files)
	from := 0
	if t.Cursor != "" {
		next, ok := strings.CutPrefix(t.Cursor, key+":")
		from, err = strconv.Atoi(next)
		if !ok || err != nil || from < 0 || from >= len(files) {
			return r, problem{"cursor_expired"}
		}
	}
	for _, f := range files[from:min(from+filePageSize, len(files))] {
		item := File{Path: f.Path, OldPath: f.OldPath, Status: f.Status}
		ft := t
		ft.Cursor, ft.Path, ft.Anchor = "", f.Path, collaboration.Anchor{}
		if !automation.CLISourcePath(f.Path) || f.OldPath != "" && !automation.CLISourcePath(f.OldPath) {
			item.Path, item.OldPath, item.Problem = boundedText(f.Path, 512), boundedText(f.OldPath, 512), "path_unavailable"
		} else if c.Scope != "" {
			ft.Expected, err = fingerprint(ctx, repo, r, f)
			if err != nil {
				item.Problem = Failure(err).Status
			}
		}
		if item.Problem == "" {
			item.Location = &Reference{Target: ft}
		}
		r.Files = append(r.Files, item)
	}
	if next := from + len(r.Files); next < len(files) {
		r.NextCursor = fmt.Sprintf("%s:%d", key, next)
	}
	if c.Scope == "" {
		kind := "comparison"
		if r.Commit != "" {
			kind = "commit"
		}
		r.RootRef = &Reference{Anchor: collaboration.Anchor{Kind: kind, OID: c.New, Old: c.Old, New: c.New}}
	} else if r.NextCursor != "" {
		t.Cursor = ""
		r.RootRef = &Reference{Target: t}
	}
	return r, nil
}

func filesKey(r Result, files []gitread.File) string {
	var s strings.Builder
	for _, v := range []string{r.Old, r.New, r.Worktree, r.Head, r.Scope} {
		s.WriteString(v)
		s.WriteByte(0)
	}
	for _, f := range files {
		for _, v := range []string{f.Path, f.OldPath, f.Status} {
			s.WriteString(v)
			s.WriteByte(0)
		}
	}
	return collaboration.Hash(s.String())[:24]
}

func contains(values []string, v string) bool {
	for _, s := range values {
		if s == v {
			return true
		}
	}
	return false
}
