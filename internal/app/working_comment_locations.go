package app

// Cross-feature coordination. Verify locations against the live worktree and reading.

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workingcommentread"
)

type workingCommentLocations struct {
	key        string
	rows       map[string]workingcommentread.Location
	retryAfter time.Time
	revision   uint64
}

type UIWorkingComments = discussion.UIWorkingComments
type UIWorkingComment = discussion.UIWorkingComment

func (a *App) workingCommentsUIState(s *session, p *page, full bool) *UIWorkingComments {
	if !discussion.ObserveWorking(p.Kind(), p.notes.Open(), a.collaboration.store != nil) {
		return nil
	}
	anchor := a.displayedCollaborationAnchor(s, p)
	rows := a.currentWorkingCommentRows(s, p)
	_, projection := a.collaborationViewState(s)
	return projection.WorkingSummary(p.notes, anchor, p.repo.Location(), rows, p.workingCommentLocations.revision, full)
}
func (a *App) workingCommentLocationKey(s *session, p *page) string {
	_, projection := a.collaborationViewState(s)
	return cmdkernel.Key([]any{p.repo.Location(), p.repo.Head, p.detailJob.Seq, s.external.Seen().Worktree, projection.Generation()})
}

func (a *App) workingCommentRow(s *session, p *page, id string) workingcommentread.Location {
	if row, ok := a.currentWorkingCommentRows(s, p)[id]; ok {
		return row
	}
	return workingcommentread.Location{Status: "pending"}
}

func (a *App) currentWorkingCommentRows(s *session, p *page) map[string]workingcommentread.Location {
	if p.externalDirty || p.refreshPending || p.detailJob.Busy || s.external.Issue() != "" || p.workingCommentLocations.key != a.workingCommentLocationKey(s, p) {
		return nil
	}
	return p.workingCommentLocations.rows
}

func (a *App) maintainWorkingCommentLocations(s *session, p *page) {
	if p == nil || p.Kind() != pagekind.Working || p.sourceJob.Busy || p.detailJob.Busy || p.externalDirty || a.collaboration.store == nil {
		return
	}
	key := a.workingCommentLocationKey(s, p)
	cache := p.workingCommentLocations
	if key == cache.key && (cache.retryAfter.IsZero() || time.Now().Before(cache.retryAfter)) {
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
				value := workingCommentLocations{key: key, rows: rows, revision: p.workingCommentLocations.revision + 1}
				if len(rows) != len(anchors) {
					value.retryAfter = time.Now().Add(15 * time.Second)
				}
				p.workingCommentLocations = value
			}
		}, nil
	})
}

func (a *App) verifyWorkingComment(ctx context.Context, repo *gitread.Repo, anchor collaboration.Anchor) (bool, error) {
	row := workingcommentread.Read(ctx, repo, map[string]collaboration.Anchor{"new": anchor})["new"]
	if anchor.Kind == "working" && row.EmptyScope {
		return true, nil
	}
	if row.Status != "current" || anchor.Kind == "line" && (row.Path != anchor.Path || row.Line != anchor.Line || row.End != anchor.EndLine) {
		return false, fmt.Errorf("工作区评论位置已变化或不可核对，原草稿保留")
	}
	return false, nil
}

func (a *App) openWorkingCommentLocation(v *readLifecycleIntent) {
	s, p, target, loc := v.owner, v.origin, v.noteTarget, v.commentLocation
	repo, anchor := loc.repo, loc.anchor
	thread := strings.TrimPrefix(target, "thread:")
	e := a.commands.active
	a.taskRepo(loc.page.sourceReadSlot(), repo, "locate-working-comment", func(ctx context.Context) (func(), error) {
		row := workingcommentread.Read(ctx, repo, map[string]collaboration.Anchor{thread: anchor})[thread]
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return func() {
			if row.Status != "current" && row.Status != "history" && row.Status != "legacy" {
				e.Fail("comment_location_pending", "原位置暂不可核对，原页面保留")
				return
			}
			location := anchor
			if row.Status == "current" {
				if anchor.Kind == "line" {
					location.Path, location.Line, location.EndLine = row.Path, row.Line, row.End
				}
				if a.reuseCommentPage(v, location) {
					return
				}
			}
			q := newPage(repo, "未提交 · "+filepath.Base(repo.Path), pagekind.Working)
			scope := anchor.Source
			if !workingcommentread.ValidScope(scope) {
				scope = "unstaged"
			}
			q.installPageState(q.WithWorkingScope(scope))
			view := q.collaborationValue()
			view.Open = true
			restorePageSidebar(q, capturePageSidebar(p))
			if row.Status == "history" || row.Status == "legacy" {
				view.HistoryOpen, view.HistoryThread = true, thread
			} else if anchor.Kind == "line" {
				q.installPendingDetail(q.detail.ReopenFile(row.Path))
				q.notes = q.notes.WithComment(&location)
				q.installBodyState(q.fileBody.WithFull(true))
				view.Expanded = map[string]bool{anchorEditor(anchor): true}
			}
			q.installCollaborationView(view)
			if a.addPage(s, q) {
				a.readCommandDetail(e, q)
			}
		}, nil
	})
}

func displayedWorkingCommentLine(p *page, anchor collaboration.Anchor, verified workingcommentread.Location) (workingcommentread.Location, bool) {
	if anchor.Worktree == "" || anchor.Kind != "line" {
		return workingcommentread.Location{}, false
	}
	d := displayedDetailPage(p)
	current := collaborationAnchor(d)
	if current.Worktree != anchor.Worktree || current.Source != anchor.Source {
		return workingcommentread.Location{}, false
	}
	patch, ok := d.bodyDocumentValue().Patch()
	if !ok || d.CurrentPath() != anchor.Path && patch.OldName != anchor.Path && patch.NewName != anchor.Path {
		return workingcommentread.Location{}, false
	}
	start, end := anchor.Line, anchor.EndLine
	if verified.Status == "current" && verified.Path == d.CurrentPath() {
		start, end = verified.Line, verified.End
	}
	fresh, err := collaborationLineAnchor(d, anchor.Side, start, end)
	if err != nil || fresh.Context != anchor.Context {
		return workingcommentread.Location{}, false
	}
	return workingcommentread.Location{Status: "current", Line: start, End: end}, true
}
