package app

// Cross-feature coordination. Verify locations against the live worktree and reading.

import (
	"context"
	"time"
	"xggit/internal/feature/discussion"

	"xggit/internal/collaboration"
	"xggit/internal/pagekind"
	"xggit/internal/workingcommentread"
)

type workingCommentLocations = discussion.WorkingLocations

type UIWorkingComments = discussion.UIWorkingComments
type UIWorkingComment = discussion.UIWorkingComment

func (a *App) workingCommentsUIState(s *session, p *page, full bool) *UIWorkingComments {
	return p.workingCommentLocations.Summary(p.Kind(), p.notes, a.collaboration.store != nil, full, func() (*discussion.Projection, collaboration.Anchor, string, discussion.WorkingRows) {
		anchor := a.displayedCollaborationAnchor(s, p)
		rows := a.currentWorkingCommentRows(s, p)
		_, projection := a.collaborationViewState(s)
		return projection, anchor, p.repo.Location(), rows
	})
}
func (a *App) workingCommentLocationKey(s *session, p *page) string {
	_, projection := a.collaborationViewState(s)
	return projection.WorkingKey(p.repo, p.detailJob.Seq, s.external.Seen().Worktree)
}

func (a *App) workingCommentRow(s *session, p *page, id string) workingcommentread.Location {
	return discussion.WorkingRow(a.currentWorkingCommentRows(s, p), id)
}

func (a *App) currentWorkingCommentRows(s *session, p *page) discussion.WorkingRows {
	return p.workingCommentLocations.Current(p.externalDirty, p.refreshPending, p.detailJob.Busy, s.external.Issue(), func() string { return a.workingCommentLocationKey(s, p) })
}

func (a *App) maintainWorkingCommentLocations(s *session, p *page) {
	if p == nil || p.Kind() != pagekind.Working || p.sourceJob.Busy || p.detailJob.Busy || p.externalDirty || a.collaboration.store == nil {
		return
	}
	key := a.workingCommentLocationKey(s, p)
	cache := p.workingCommentLocations
	if !cache.Due(key, time.Now()) {
		return
	}
	state, _ := a.collaborationViewState(s)
	anchors := state.WorkingAnchors(p.repo.Location())
	repo := p.repo
	if len(anchors) == 0 {
		return
	}
	display := a.externalDisplay()
	a.taskRepo(p.sourceReadSlot(), repo, "check-comment-locations", func(ctx context.Context) (func(), error) {
		rows := workingcommentread.Read(ctx, repo, anchors)
		return func() {
			if a.externalWindow.Foreground() && display == a.externalDisplay() && a.foregroundPage(s, p) && key == a.workingCommentLocationKey(s, p) {
				p.workingCommentLocations = p.workingCommentLocations.Updated(key, rows, len(anchors), time.Now())
			}
		}, nil
	})
}

func (a *App) openWorkingCommentLocation(v *readLifecycleIntent) {
	s, p, target, loc := v.owner, v.origin, v.noteTarget, v.commentLocation
	repo, anchor := loc.repo, loc.anchor
	thread := discussion.ThreadID(target)
	e := a.commands.active
	a.taskRepo(loc.page.sourceReadSlot(), repo, "locate-working-comment", func(ctx context.Context) (func(), error) {
		row := workingcommentread.Read(ctx, repo, map[string]collaboration.Anchor{thread: anchor})[thread]
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return func() {
			dest, err := discussion.LocateWorking(anchor, thread, row)
			if err != nil {
				e.Fail("comment_location_pending", err.Error())
				return
			}
			if dest.Current && a.reuseCommentPage(v, dest.Location) {
				return
			}
			q := newPage(repo, discussion.WorkingTitle(repo.Path), pagekind.Working)
			q.installPageState(q.WithWorkingScope(dest.Scope))
			restorePageSidebar(q, capturePageSidebar(p))
			if dest.Line {
				q.installPendingDetail(q.detail.ReopenFile(dest.Location.Path))
				q.installBodyState(q.fileBody.WithFull(true))
			}
			q.installDiscussionState(q.notes.AtWorking(dest))
			if a.addPage(s, q) {
				a.readCommandDetail(e, q)
			}
		}, nil
	})
}
