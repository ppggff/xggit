// Package refname reads a repository's references by their names: what kind a
// name is, how it is shown, and which names point at a commit.
package refname

import (
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/gitread"
)

// Label is the name without the prefix that tells its kind.
func Label(name string) string {
	for _, prefix := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
		name = strings.TrimPrefix(name, prefix)
	}
	return name
}

// Group is the sidebar's heading for the reference.
func Group(r gitread.Ref) string {
	switch r.Kind {
	case "branch":
		return "BRANCHES"
	case "tag":
		return "TAGS"
	case "remote":
		name, _, _ := strings.Cut(strings.TrimPrefix(r.Name, "refs/remotes/"), "/")
		return "REMOTE / " + name
	}
	return ""
}

// IsReference tells the kinds of references from the other kinds of rows.
func IsReference(kind string) bool { return kind == "branch" || kind == "remote" || kind == "tag" }

// KindLabel is the text to translate for the kind of a full name.
func KindLabel(name string) string {
	switch {
	case strings.HasPrefix(name, "refs/tags/"):
		return "标签"
	case strings.HasPrefix(name, "refs/remotes/"):
		return "远程分支"
	}
	return "分支"
}

// HasHistory reports false only for a known name that points at no commit.
func HasHistory(refs []gitread.Ref, name string) bool {
	for _, r := range refs {
		if r.Name == name {
			return r.IsCommit()
		}
	}
	return true
}

// WorktreeNames are the shortest path endings that tell the worktrees apart.
// They come from the full list, so filtering or sorting never renames one.
func WorktreeNames(trees []gitread.Worktree) map[string]string {
	names := make(map[string]string, len(trees))
	for _, w := range trees {
		names[w.Path] = filepath.Base(w.Path)
	}
	// Extend only the still-colliding suffixes by one path component.
	for {
		counts := make(map[string]int, len(names))
		for _, name := range names {
			counts[name]++
		}
		changed := false
		for path, name := range names {
			if counts[name] < 2 || name == path {
				continue
			}
			prefix, ok := strings.CutSuffix(path, "/"+name)
			if !ok || prefix == "" {
				names[path] = path
			} else {
				names[path] = filepath.Base(prefix) + "/" + name
			}
			changed = true
		}
		if !changed {
			return names
		}
	}
}

type trackingRole uint8

const (
	trackingBranch trackingRole = iota + 1
	trackedRemote
)

// Index answers questions about one complete reading of the references. It
// keeps its own copies, so it also tells whether the lists changed since.
type Index struct {
	refs      []gitread.Ref
	worktrees []gitread.Worktree
	byName    map[string]int
	tracking  []trackingRole
}

func NewIndex(refs []gitread.Ref, worktrees []gitread.Worktree) *Index {
	x := &Index{refs: slices.Clone(refs), worktrees: slices.Clone(worktrees), byName: make(map[string]int, len(refs))}
	for i, r := range x.refs {
		x.byName[r.Name] = i
	}
	x.tracking = x.trackingUpstreams()
	return x
}

func (x *Index) Matches(refs []gitread.Ref, worktrees []gitread.Worktree) bool {
	return x != nil && slices.Equal(x.refs, refs) && slices.Equal(x.worktrees, worktrees)
}

// Refs is shared with every reader and must not be changed.
func (x *Index) Refs() []gitread.Ref { return x.refs }

func (x *Index) Lookup(name string) (gitread.Ref, bool) {
	if i, ok := x.byName[name]; ok {
		return x.refs[i], true
	}
	return gitread.Ref{}, false
}

// A local branch and its remote share a badge only when their tips agree.
func (x *Index) trackingUpstreams() []trackingRole {
	var tracking []trackingRole
	for i, r := range x.refs {
		if r.Kind != "branch" || r.OID == "" {
			continue
		}
		j, ok := x.byName[r.Upstream]
		if !ok || x.refs[j].Kind != "remote" || x.refs[j].OID != r.OID {
			continue
		}
		if tracking == nil {
			tracking = make([]trackingRole, len(x.refs))
		}
		tracking[i], tracking[j] = trackingBranch, trackedRemote
	}
	return tracking
}
