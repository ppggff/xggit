package navigator

import (
	"context"
	"fmt"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// A stop in another query opens a separate tab. Reusing the current
// page would silently throw away its live draft and browsing context.
func VisitKind(kind pagekind.Kind) pagekind.Kind {
	if kind == pagekind.History {
		return pagekind.Revision
	}
	return kind
}
func (v ReadingStop[O, S, W]) InPage(page O, saved *S) ReadingStop[O, S, W] {
	var empty W
	v.Page, v.Saved, v.Commits, v.NeedsRestore = page, saved, empty, true
	return v
}

type ReturnPlan struct{ Cold, Same, Comparison, BuildWindow, ReadDetail bool }
type SavedView struct {
	Kind pagekind.Kind
	Mode int
	Path string
}

func (v ReadingStop[O, S, W]) Return(current Stop[O], kind pagekind.Kind, mode int, path string, history bool, saved func(*S) SavedView) ReturnPlan {
	plan := ReturnPlan{Cold: v.NeedsRestore, Same: current.Same(v.Stop())}
	if kind == pagekind.Compare && v.Saved != nil {
		view := saved(v.Saved)
		if view.Kind == pagekind.Compare {
			plan.Comparison = true
			plan.Same = plan.Same && mode == view.Mode && path == view.Path
		}
	}
	if !plan.Cold && !plan.Same {
		plan.BuildWindow = history
		plan.ReadDetail = v.Commit.OID != "" || v.Comparison.New != "" || kind == pagekind.Working
	}
	return plan
}
func (v ReturnPlan) CancelDetails() bool { return v.Cold || !v.Same }

type SavedLocation struct{ Revision, Comparison, Path string }

func (v ReadingStop[O, S, W]) Outcome(after feature.LifecycleSummary, plan ReturnPlan, saved func(*S) SavedLocation) feature.LifecycleSummary {
	after.Revision = VisitCursor(v.Comparison.New, v.Commit.OID)
	if !plan.Same {
		after.Path = ""
	}
	if plan.Cold {
		frozen := saved(v.Saved)
		after.Revision = VisitCursor(frozen.Revision, frozen.Comparison)
		after.Path = frozen.Path
	}
	return after
}

// A parked worktree can only be used after its original leaf and repository
// have both been verified. A live tab never needs this extra read.
type WorktreeCheck struct {
	Verify             bool
	Location, Identity string
}

func (v ReadingStop[O, S, W]) Worktree(open, main, parked func(O) bool, location func(O) (saved, current, identity string)) (WorktreeCheck, error) {
	var absent O
	if v.Page == absent {
		return WorktreeCheck{}, fmt.Errorf("回访页面已关闭")
	}
	if open(v.Page) {
		return WorktreeCheck{}, nil
	}
	if !main(v.Page) {
		return WorktreeCheck{}, fmt.Errorf("回访页面已关闭")
	}
	if !parked(v.Page) {
		return WorktreeCheck{}, nil
	}
	saved, current, identity := location(v.Page)
	if saved != current {
		return WorktreeCheck{true, saved, identity}, nil
	}
	return WorktreeCheck{}, nil
}
func (v WorktreeCheck) Open(ctx context.Context) (*gitread.Repo, error) {
	r, err := gitread.Open(ctx, v.Location)
	if err != nil {
		return nil, err
	}
	if r.Location() != v.Location || r.Identity() != v.Identity {
		return nil, fmt.Errorf("工作树已不属于原仓库")
	}
	return r, nil
}
func (v ReadingStop[O, S, W]) CurrentStep(n Trail[O, ReadingStop[O, S, W]], index, delta int, worktree O) bool {
	if n.Index() != index || !n.Can(delta) {
		return false
	}
	current := n.At(index + delta)
	return current.Page == v.Page && current.Saved == v.Saved && worktree == v.Page
}

// VisitRequest chooses a registered read operation. Only the window
// binds the two permitted one-step handlers.
type VisitRequest uint8

const (
	VisitBack VisitRequest = iota + 1
	VisitForward
	VisitRecent
)

func RequestVisit(id string) (VisitRequest, error) {
	switch id {
	case "navigation.back":
		return VisitBack, nil
	case "navigation.forward":
		return VisitForward, nil
	case "navigation.recent.open":
		return VisitRecent, nil
	default:
		return 0, fmt.Errorf("missing formal reading resolver: %s", id)
	}
}
func (v Record) FixedFile() bool { return v.TargetVersion == 0 && v.PageKind.Traits().ByPath }
