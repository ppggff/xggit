package history

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/readtarget"
	"xggit/internal/refname"
)

// A location outside the current filter opens an independent traversal.
const OutsideNotice = "此页显示目标提交及其祖先；原历史筛选条件已保留。"

func (v Located) OutsideTitle(reference string, short func(string) string) string {
	label := short(v.Commit.OID)
	if strings.HasPrefix(reference, "refs/") {
		label = refname.Label(reference)
	}
	return "筛选外 · " + label
}

// PreviewLocation resolves only the window, without copying a live page or
// issuing a scroll to a detached scene. The actual selection follows commit.
func (s State) PreviewLocation(v Located) (State, error) {
	s = s.WithFolds(s.Folds()).WithoutSelection()
	if !v.KeepWindow {
		s = s.Accept(v.Commits, v.Layout)
	}
	next, ok := s.Revealed(v.Commit.OID)
	if !ok {
		return State{}, fmt.Errorf("定位结果中缺少目标提交")
	}
	return next, nil
}
func (s State) LocationWindow(v Located) State {
	return s.WithStart(v.Query.Skip).WithCanFold(v.CanFold).WithMore(v.Index != nil && v.Query.Skip+len(v.Commits) < v.Index.Len())
}
func (s State) LocationRows(preview State) State {
	return s.WithRowsOf(preview).WithFolds(preview.Folds())
}
func (v Located) Selection(repo, page string) SelectRequest {
	return SelectRequest{Repository: repo, Page: page, Mode: "replace", Commits: []string{v.Commit.OID}, Cursor: v.Commit.OID}
}

type LocationCheck struct {
	Refresh, Outside, Latest, Dormant bool
	Active, Panel, SameSnapshot, Busy bool
}

func (v LocationCheck) Validate(refsCurrent func() bool) error {
	if v.Refresh && (!v.Active || v.Panel || !v.SameSnapshot || v.Busy || !refsCurrent()) {
		return fmt.Errorf("view_changed")
	}
	return nil
}
func (v LocationCheck) RestoreDetail() bool          { return v.Dormant && !v.Outside }
func (v LocationCheck) ShowDetail() bool             { return v.Latest || v.RestoreDetail() }
func (v LocationCheck) Handoff(sameOrigin bool) bool { return !v.Outside && (!v.Active || sameOrigin) }
func (v LocationCheck) UpdatedMetadata(out Located, repo *gitread.Repo, refs []gitread.Ref, trees []gitread.Worktree, stashes []gitread.Ref) (*historyread.Repository, error) {
	m := out.Metadata
	if m == nil {
		return nil, nil
	}
	if !v.Refresh || v.Outside || out.KeepWindow || !readtarget.SameRepository(repo, m.Repo) {
		return nil, fmt.Errorf("view_changed")
	}
	if repo.Head == m.Repo.Head && repo.Branch == m.Repo.Branch && slices.Equal(refs, m.Refs) && slices.Equal(trees, m.Worktrees) && slices.Equal(stashes, m.Stashes) {
		return nil, nil
	}
	return m, nil
}
func (v Located) Targets(before cmdkernel.Target, destination string) (cmdkernel.Target, cmdkernel.Target) {
	after := before.Clone()
	after.ObjectIDs = []string{v.Commit.OID}
	after.DestinationPageID = destination
	return before, after
}
func WithMetadata(before, after cmdkernel.Target, old, fresh feature.LifecycleSummary, command string, m *historyread.Repository) (cmdkernel.Target, cmdkernel.Target) {
	old.Operation, fresh.Operation = command, command
	fresh.References, fresh.Worktrees, fresh.Stashes = len(m.Refs), len(m.Worktrees), len(m.Stashes)
	feature.LifecycleFact.Set(&before, &old)
	feature.LifecycleFact.Set(&after, &fresh)
	return before, after
}
