// Package readtarget names what a change reading shows, so that every feature
// that reads changes compares the same value.
package readtarget

import (
	"context"
	"xggit/internal/historyread"

	"xggit/internal/detailread"
	"xggit/internal/gitread"
)

// ReadingTarget is the value owned by a reading session. The repository and worktree
// belong to its page. An empty SinglePath means an unrestricted list.
// A target never contains a cursor, a loaded document or a transient filter.
// Saved pages spell it out in their own fields, so it encodes as nothing.
type ReadingTarget struct {
	Comparison        gitread.Comparison `json:"-"`
	Scope, SinglePath string             `json:"-"`
	Side              int                `json:"-"`
}

// The direct file read also supports legacy single-version targets with no
// old endpoint. A scoped target must resolve its file from Git's change list.
func (t ReadingTarget) StandaloneWorktreeFile(path string) bool {
	c := t.Comparison
	return path != "" && t.Scope == "" && c.Scope == "" && c.New == "WORKTREE" && (c.Old == "" || c.Old == c.New)
}

// The scope determines the logical comparison. The exact HEAD is supplied by
// the completed read and is independent of the identity of the tab or visit.
func (t ReadingTarget) HeadScopedTarget() (ReadingTarget, bool) {
	scope := t.Scope
	if scope == "" {
		scope = t.Comparison.Scope
	}
	switch scope {
	case "staged":
		t.Comparison.New = "INDEX"
	case "all":
		t.Comparison.New = "WORKTREE"
	default:
		return t, false
	}
	t.Comparison.Old, t.Comparison.Scope, t.Scope = "", scope, scope
	return t, true
}

func (t ReadingTarget) SameHeadScopedTarget(other ReadingTarget) bool {
	a, aLive := t.HeadScopedTarget()
	b, bLive := other.HeadScopedTarget()
	return aLive && bLive && a == b
}

// Incremental operations reuse a file mapping from a completed comparison.
func (t ReadingTarget) CheckWorkingFileBase(ctx context.Context, repo *gitread.Repo) error {
	if _, live := t.HeadScopedTarget(); !live {
		return nil
	}
	if t.Comparison.Old != "" && t.Comparison.Old != repo.WorkingBase() {
		return gitread.ErrReadHeadChanged
	}
	return repo.CheckReadHead(ctx)
}

func (t ReadingTarget) FileRequest(mode int, strict bool) detailread.FileRequest {
	return detailread.FileRequest{Comparison: t.Comparison, Mode: mode, Side: t.Side, Scope: t.Scope, Limit: gitread.MaxBlob, Strict: strict}
}

func (t ReadingTarget) ListRequest(mode int) detailread.FilesRequest {
	r := detailread.FilesRequest{Comparison: t.Comparison, Scope: t.Scope, Mode: mode}
	if t.SinglePath != "" {
		r.FilterPath, r.OnlyFile = t.SinglePath, true
		if t.Comparison.Old != "" && t.Comparison.Old != t.Comparison.New {
			r.Mode, r.SingleChange = 0, true
		}
	}
	return r
}

// ForFile also describes a whole comparison when path is empty. Scope
// and comparison.Scope are independent for restored and fixed targets.
func ForFile(comparison gitread.Comparison, scope, path string, side int) ReadingTarget {
	return ReadingTarget{Comparison: comparison, Scope: scope, SinglePath: path, Side: side}
}
func (t ReadingTarget) WithComparison(next gitread.Comparison) ReadingTarget {
	t.Comparison = next
	return t
}
func (t ReadingTarget) WithSide(next int) ReadingTarget { t.Side = next; return t }

// LoadedDiffSource identifies the installed comparison side. An addition
// or deletion keeps its empty side. HEAD names the pinned working base.
func (t ReadingTarget) LoadedDiffSource(file gitread.File, currentPath string, old bool) (string, string) {
	if file.Path == "" {
		file.Path = currentPath
	}
	rev, path := detailread.DiffSource(t.Comparison, file, t.Scope, old)
	if rev == "HEAD" && historyread.FixedRevision(t.Comparison.Old) {
		rev = t.Comparison.Old
	}
	return rev, path
}

// WorkingBase pairs a checked working target with the commit used to resolve it.
type WorkingBase struct {
	Target ReadingTarget
	Commit gitread.Commit
}
