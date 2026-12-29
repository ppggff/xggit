package app

// Cross-feature coordination. Bind branch reads and cross-page navigation.

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/pages"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func (a *App) collaborationIndexKeyForProjection(s *session, p *page, projection *collaborationProjection) string {
	if projection == nil {
		if a.collaboration.store == nil {
			return ""
		}
		_, projection = a.collaborationViewState(s)
	}
	anchorKey := projection.IndexKey()
	executor, err := a.configuredExecutionForLocation(p.repo.Location())
	ref, _ := a.catalogLookup(p.repo.Location())
	return discussion.BranchKey(p.notes.List().Branch, s.refs, anchorKey, p.repo, ref.SourceID, executor, err, p.collaborationIndexEpoch)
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
			if !guard.Matches(a.liveOpenPageGuard(s, p)) || key != a.collaborationIndexKeyForProjection(s, p, nil) {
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
	page, err := discussion.LocationPage(anchor, p, s.pages.All(), func(q *page) string { return q.repo.Location() })
	if err != nil {
		return nil, err
	}
	return &commentLocationIntent{page, page.repo, anchor}, nil
}

func (a *App) openCollaborationLocation(v *readLifecycleIntent) error {
	s, p, target := v.owner, v.origin, v.noteTarget
	loc := v.commentLocation
	if loc == nil || loc.page.repo != loc.repo || !v.guard.Matches(a.liveOpenPageGuard(s, loc.page)) {
		return fmt.Errorf("评论所属工作区已变化，请重新选择")
	}
	dest, err := discussion.Locate(loc.anchor, target)
	if err != nil {
		return err
	}
	anchor := dest.Anchor
	switch dest.Route {
	case discussion.TodoRoute:
		return a.openTodoPage(s, p, anchor.Todo, false)
	case discussion.RepositoryRoute:
		before := a.lifecycleValue(s, p, p.repo, "reading")
		after := before
		a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
			p.installCollaborationView(dest.ThreadView(p.collaborationValue()))
		})
		return nil
	case discussion.WorkingRoute:
		a.openWorkingCommentLocation(v)
		return nil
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
			q := newPage(repo, dest.Title(a.short), pagekind.History)
			restorePageSidebar(q, capturePageSidebar(p))
			if !a.addPage(s, q) {
				return
			}
			plan := dest.CommitPage(commit, repo.EmptyTree)
			if plan.DiffLine {
				q.installBodyState(q.fileBody.WithFull(true))
			}
			saved := capturePage(q)
			saved.Commit, saved.TopCommit, saved.Selected = plan.Commit, plan.Commit, plan.Selected
			saved.Comparison.Old, saved.Comparison.New = plan.Old, plan.New
			saved.CurrentPath = plan.Path
			if plan.Parent >= 0 {
				q.installDetailState(q.info.WithParent(plan.Parent))
				saved.Parent = plan.Parent
			}
			if plan.SourceLine {
				q.installPageState(q.WithMode(1))
				saved.Mode = 1
			}
			q.installDiscussionState(q.notes.AtCommit(dest, plan))
			saved.Query.Tips = s.tips(q)
			q.installCollaborationView(dest.OpenView(q.collaborationValue()))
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
		if saved == nil {
			return false
		}
		candidate := discussion.PendingLocation{Kind: q.Kind(), Commit: saved.Commit, Path: saved.CurrentPath, SourceRev: saved.SourceRev, Selected: len(saved.Selected), Mode: saved.Mode, Preview: saved.Preview, Comparison: saved.Comparison}
		return candidate.Matches(location)
	})
	if dest == nil {
		return false
	}
	a.whenReadingReady(v, dest, func() {
		if !matchesCommentContent(dest, location) {
			a.commands.active.Fail("source_changed", a.tr("原代码版本已变化"))
			return
		}
		side, line := discussion.DestinationLine(location)
		a.activateReadingTarget(v, dest, side, line)
	})
	return true
}

func matchesCommentContent(q *page, location collaboration.Anchor) bool {
	v := discussion.VisibleLocation{Preview: q.Preview(), HasSource: q.hasSource(), HasDiff: q.hasDiff(), Path: q.CurrentPath(), Source: q.SourcePath(), Revision: q.SourceRevision(), Text: func() string { return q.bodyDocumentValue().Values().Source }}
	return v.Matches(location, func() discussion.Content { return discussionContent(q) })
}

// Install discussion state inside the same page.activated receipt as the cursor.
func installReadingComment(v *readLifecycleIntent, dest *page) {
	dest.installDiscussionState(dest.notes.AtReading(v.commentLocation.anchor, v.noteTarget))
}

func (p *page) reportLocationReadError(message string) { p.locationJob.ReportError(message) }
func (p *page) stopLocationRead()                      { p.locationJob.Stop() }
func (p *page) locationReadSlot() *cmdexec.Slot        { return &p.locationJob }

func (p *page) invalidateDiscussionIndex() {
	p.collaborationIndexEpoch++
	p.collaborationIndex = collaborationIndex{}
}
