package app

// Cross-feature coordination. Bind branch reads and cross-page navigation.

import (
	"context"
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/pages"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func (a *App) collaborationIndexKey(s *session, p *page) string {
	if a.collaboration.store == nil {
		return ""
	}
	_, projection := a.collaborationViewState(s)
	return a.collaborationIndexKeyForProjection(s, p, projection)
}
func (a *App) collaborationIndexKeyForProjection(s *session, p *page, projection *collaborationProjection) string {
	anchorKey := projection.IndexKey()
	executor, err := a.configuredExecutionForLocation(p.repo.Location())
	ref, _ := a.catalogLookup(p.repo.Location())
	return cmdkernel.Key([]any{p.notes.List().Branch, s.refs, anchorKey, p.repo.Location(), p.repo.Identity(), ref.SourceID, executor, fmt.Sprint(err), p.collaborationIndexEpoch})
}

// Materializes a derived Git-read cache. It never changes saved view intent or
// history ranges; restore installs the intent and lifecycle maintenance reads it.
func (a *App) maintainCollaborationIndex(s *session, p *page) {
	if p == nil || p.Kind() != pagekind.Todo || p.notes.List().Branch == "" || a.collaboration.store == nil || p.sourceJob.Busy {
		return
	}
	_, projection := a.collaborationViewState(s)
	key := a.collaborationIndexKeyForProjection(s, p, projection)
	if p.collaborationIndex.Key() == key && p.collaborationIndex.Ready() {
		return
	}
	branch := p.notes.List().Branch
	input := projection.BranchRead()
	repo := p.repo
	expected, err := a.configuredExecutionForLocation(repo.Location())
	ref, _ := a.catalogLookup(repo.Location())
	if err != nil {
		return
	}
	guard := a.liveOpenPageGuard(s, p)
	if guard.PageIncarnation == 0 {
		return
	}
	p.collaborationIndex = discussion.PendingIndex(key)
	a.taskRepo(p.sourceReadSlot(), repo, "comment-branch-filter", func(ctx context.Context) (func(), error) {
		// Keep original task ownership, but never publish a captured old executor
		// under the independently computed current configuration key.
		binding := gitread.BindingFromContext(ctx)
		if binding == nil || cmdkernel.Key(binding.Executor()) != cmdkernel.Key(expected) || filecontent.SourceOf(ctx) != ref.SourceID {
			return nil, nil
		}
		index := input.Read(ctx, repo, key, branch)
		return func() {
			if !guard.Matches(a.liveOpenPageGuard(s, p)) || key != a.collaborationIndexKey(s, p) {
				return
			}
			p.collaborationIndex = index
		}, nil
	})
}

type commentLocationIntent struct {
	page   *page
	repo   *gitread.Repo
	anchor collaboration.Anchor
}

func (a *App) prepareCommentLocation(s *session, p *page, target string) (*commentLocationIntent, error) {
	if a.collaboration.store == nil {
		return nil, fmt.Errorf("协作存储不可用")
	}
	anchor, err := discussion.Location(a.collaboration.snapshot(), a.collaborationSpace(s), target)
	if err != nil {
		return nil, err
	}
	if discussion.Working(anchor) && anchor.Worktree != "" && anchor.Worktree != p.repo.Location() {
		for _, candidate := range s.pages.All() {
			if candidate.repo.Location() == anchor.Worktree {
				return &commentLocationIntent{candidate, candidate.repo, anchor}, nil
			}
		}
		return nil, fmt.Errorf("请先打开评论所属的工作区")
	}
	return &commentLocationIntent{p, p.repo, anchor}, nil
}

func (a *App) openCollaborationLocation(v *readLifecycleIntent) error {
	s, p, target := v.owner, v.origin, v.noteTarget
	loc := v.commentLocation
	if loc == nil || loc.page.repo != loc.repo || !v.guard.Matches(a.liveOpenPageGuard(s, loc.page)) {
		return fmt.Errorf("评论所属工作区已变化，请重新选择")
	}
	anchor := loc.anchor
	if anchor.Kind == "todo" {
		return a.openTodoPage(s, p, anchor.Todo, false)
	}
	if anchor.Kind == "repo" {
		before := a.lifecycleValue(s, p, p.repo, "reading")
		after := before
		a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
			view := p.collaborationValue()
			view.Thread = strings.TrimPrefix(target, "thread:")
			p.installCollaborationView(view)
		})
		return nil
	}
	if discussion.Working(anchor) {
		a.openWorkingCommentLocation(v)
		return nil
	}
	if (anchor.Kind == "comparison" || anchor.Kind == "line") && historyread.FixedRevision(anchor.New) {
		anchor.OID = anchor.New
	}
	if anchor.OID == "" {
		return fmt.Errorf("该条目没有关联提交")
	}
	if a.reuseCommentPage(v, anchor) {
		return nil
	}
	repo := p.repo
	a.taskRepo(p.sourceReadSlot(), repo, "comment-location", func(ctx context.Context) (func(), error) {
		commit, err := repo.Commit(ctx, anchor.OID)
		if err != nil {
			return nil, err
		}
		return func() {
			q := newPage(repo, "评论位置 · "+a.short(anchor.OID), pagekind.History)
			restorePageSidebar(q, capturePageSidebar(p))
			if !a.addPage(s, q) {
				return
			}
			fileLine := anchor.Kind == "line" && anchor.Old == anchor.New
			if anchor.Kind == "line" && !fileLine {
				q.installBodyState(q.fileBody.WithFull(true))
			}
			saved := capturePage(q)
			saved.Commit, saved.TopCommit = anchor.OID, anchor.OID
			saved.Selected = []string{anchor.OID}
			saved.Comparison.New = anchor.OID
			saved.Comparison.Old = repo.EmptyTree
			if len(commit.Parents) > 0 {
				saved.Comparison.Old = commit.Parents[0]
			}
			if anchor.Kind == "commit" && anchor.New == anchor.OID {
				for i, parent := range commit.Parents {
					if anchor.Old == parent {
						q.installDetailState(q.info.WithParent(i))
						saved.Parent = i
						saved.Comparison.Old = parent
						break
					}
				}
			}
			if anchor.Kind == "comparison" || anchor.Kind == "line" {
				saved.Comparison.Old = anchor.Old
				saved.Comparison.New = anchor.New
			}
			saved.CurrentPath = anchor.Path
			if anchor.Kind == "comparison" || anchor.Kind == "line" && !fileLine {
				saved.Selected = []string{anchor.Old, anchor.New}
			}
			if fileLine {
				q.installPageState(q.WithMode(1))
				saved.Mode = 1
				q.installDiscussionState(q.notes.WithLine(anchor.Line))
			} else if anchor.Kind == "line" {
				frozen := anchor
				q.notes = q.notes.WithComment(&frozen)
			}

			saved.Query.Tips = s.tips(q)
			view := q.collaborationValue()
			view.Open = anchor.Kind != "line"
			view.Expanded = map[string]bool{anchorEditor(anchor): true}
			view.Thread = strings.TrimPrefix(target, "thread:")
			q.installCollaborationView(view)
			saved.Collaboration = q.savedCollaborationView()
			q.awaitList(&saved)
			a.history(s, q, false)
		}, nil
	})
	return nil
}

// Match the installed document, including the side and text of a line comment.
// The verified worktree location may have moved since the thread was created.
func (a *App) reuseCommentPage(v *readLifecycleIntent, location collaboration.Anchor) bool {
	s, loc := v.owner, v.commentLocation
	dest := a.findReadingPage(s, loc.repo, func(q *page) bool {
		if q.info.Hidden() || q.notes.HasList() || q.compare.Visiting() {
			return false
		}
		if !readingPending(q) {
			return matchesCommentContent(q, location)
		}
		// The saved target is only a hint. Recheck the actual anchor and
		// line context after loading, before exposing the discussion.
		saved := pages.PendingReading(q.restoreSnapshot(), q.listTarget())
		if saved == nil {
			saved = q.detail.Next().Reading
		}
		if saved == nil || location.Worktree != "" {
			return false
		}
		switch location.Kind {
		case "commit":
			return hasHistory(q) && saved.Commit == location.OID && len(saved.Selected) <= 1
		case "comparison":
			return (q.Kind() == pagekind.Compare || len(saved.Selected) == 2) && saved.Comparison.Old == location.Old && saved.Comparison.New == location.New
		case "line":
			if location.Old == location.New {
				return saved.Mode == 1 && saved.CurrentPath == location.Path && saved.SourceRev == location.New
			}
			return saved.CurrentPath == location.Path && saved.Comparison.Old == location.Old && saved.Comparison.New == location.New && saved.Preview == 0
		}
		return false
	})
	if dest == nil {
		return false
	}
	a.whenReadingReady(v, dest, func() {
		if !matchesCommentContent(dest, location) {
			a.commands.active.Fail("source_changed", a.tr("原代码版本已变化"))
			return
		}
		side, line := "", 0
		if location.Kind == "line" {
			side, line = location.Side, location.Line
			if location.Old == location.New && location.Worktree == "" {
				side = "source"
			}
		}
		a.activateReadingTarget(v, dest, side, line)
	})
	return true
}

func matchesCommentContent(q *page, location collaboration.Anchor) bool {
	if location.Kind != "line" {
		return discussion.SameAnchor(collaborationAnchor(q), location)
	}
	if location.Worktree == "" && location.Old == location.New && historyread.FixedRevision(location.New) {
		return q.Preview() == 1 && q.hasSource() && q.SourceRevision() == location.New && q.SourcePath() == location.Path && location.Context != "" &&
			cli.LineHash(q.bodyDocumentValue().Values().Source, location.Line, location.EndLine) == location.Context
	}
	if q.Preview() != 0 || !q.hasDiff() || q.CurrentPath() != location.Path {
		return false
	}
	fresh, err := collaborationLineAnchor(q, location.Side, location.Line, location.EndLine)
	if err != nil {
		return false
	}
	if location.Worktree != "" {
		return fresh.Worktree == location.Worktree && fresh.Source == location.Source && fresh.Context == location.Context
	}
	return discussion.SameAnchor(fresh, location)
}

// Install discussion state inside the same page.activated receipt as the cursor.
func installReadingComment(v *readLifecycleIntent, dest *page) {
	anchor := v.commentLocation.anchor
	view := dest.collaborationValue()
	view.Thread = strings.TrimPrefix(v.noteTarget, "thread:")
	if anchor.Kind == "line" {
		if view.Expanded == nil {
			view.Expanded = make(map[string]bool)
		}
		view.Expanded[anchorEditor(anchor)] = true
	} else {
		view.Open = true
	}
	dest.installCollaborationView(view)
}

func (p *page) reportLocationReadError(message string) { p.locationJob.ReportError(message) }
func (p *page) stopLocationRead()                      { p.locationJob.Stop() }
func (p *page) locationReadSlot() *cmdexec.Slot        { return &p.locationJob }

func (p *page) invalidateDiscussionIndex() {
	p.collaborationIndexEpoch++
	p.collaborationIndex = collaborationIndex{}
}
