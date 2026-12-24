package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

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

type UIWorkingComments struct {
	Overview          bool                        `json:"overview"`
	Open              bool                        `json:"open"`
	Thread            string                      `json:"thread,omitempty"`
	Confirm           string                      `json:"confirm,omitempty"`
	ConfirmedRevision uint64                      `json:"confirmedRevision,omitempty"`
	Revision          uint64                      `json:"locationRevision"`
	History           int                         `json:"historyCount"`
	Pending           int                         `json:"pendingCount"`
	Locations         map[string]UIWorkingComment `json:"locations,omitempty"`
}

type UIWorkingComment struct {
	Scope  string `json:"scope,omitempty"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Path   string `json:"path,omitempty"`
	Line   int    `json:"line,omitempty"`
	End    int    `json:"endLine,omitempty"`
}

func (a *App) workingCommentsUIState(s *session, p *page, full bool) *UIWorkingComments {
	if p.kind != pagekind.Working || !p.collaboration.Open || a.collaboration.store == nil {
		return nil
	}
	anchor := a.displayedCollaborationAnchor(s, p)
	v := &UIWorkingComments{Overview: anchor.Kind == "working" && anchor.Source == "all", Open: p.collaboration.HistoryOpen, Thread: p.collaboration.HistoryThread, Confirm: p.collaboration.HistoryConfirm, ConfirmedRevision: p.collaboration.HistoryConfirmRevision}
	rows := a.currentWorkingCommentRows(s, p)
	if rows != nil {
		v.Revision = p.workingCommentLocations.revision
	}
	if full {
		v.Locations = map[string]UIWorkingComment{}
	}
	_, projection := a.collaborationViewState(s)
	for _, th := range projection.discussionIndex().threads {
		if !isWorkingComment(th.Anchor) || th.Anchor.Worktree != "" && th.Anchor.Worktree != p.repo.Location() {
			continue
		}
		row := rows[th.ID]
		switch row.Status {
		case "":
			row.Status = "pending"
			fallthrough
		case "pending":
			v.Pending++
		case "history", "legacy":
			v.History++
		}
		if full {
			v.Locations[th.ID] = UIWorkingComment{Scope: th.Anchor.Source, Status: row.Status, Reason: row.Reason, Path: row.Path, Line: row.Line, End: row.End}
		}
	}
	return v
}

func isWorkingComment(anchor collaboration.Anchor) bool {
	return anchor.Kind == "working" || anchor.Kind == "line" && (anchor.Worktree != "" || anchor.Snapshot != "")
}

func worktreeCommentScopeLabel(scope string) string {
	switch scope {
	case "staged":
		return "已暂存"
	case "unstaged":
		return "未暂存"
	case "untracked":
		return "未跟踪"
	case "conflicts":
		return "冲突"
	case "all":
		return "全部改动"
	default:
		return "原范围未知"
	}
}

func workingCommentOrigin(anchor collaboration.Anchor, t func(string) string) string {
	scope := t(worktreeCommentScopeLabel(anchor.Source))
	if anchor.Path == "" {
		return scope
	}
	side := "新版"
	if anchor.Side == "old" {
		side = "旧版"
	}
	lines := fmt.Sprintf("L%d", anchor.Line)
	if anchor.EndLine > anchor.Line {
		lines += fmt.Sprintf("–%d", anchor.EndLine)
	}
	return fmt.Sprintf("%s · %s %s · %s", scope, anchor.Path, lines, t(side))
}

func (a *App) workingCommentLocationKey(s *session, p *page) string {
	_, projection := a.collaborationViewState(s)
	var observed string
	if s.external != nil {
		observed = s.external.observed.Worktree
	}
	return cmdkernel.Key([]any{p.repo.Location(), p.repo.Head, p.detailJob.Seq, observed, projection.generation})
}

func (a *App) workingCommentRow(s *session, p *page, id string) workingcommentread.Location {
	if row, ok := a.currentWorkingCommentRows(s, p)[id]; ok {
		return row
	}
	return workingcommentread.Location{Status: "pending"}
}

func (a *App) currentWorkingCommentRows(s *session, p *page) map[string]workingcommentread.Location {
	if p.externalDirty || p.refreshPending || p.detailJob.Busy || s.external != nil && s.external.issue != "" || p.workingCommentLocations.key != a.workingCommentLocationKey(s, p) {
		return nil
	}
	return p.workingCommentLocations.rows
}

func (a *App) maintainWorkingCommentLocations(s *session, p *page) {
	if p == nil || p.kind != pagekind.Working || p.sourceJob.Busy || p.detailJob.Busy || p.externalDirty || a.collaboration.store == nil {
		return
	}
	key := a.workingCommentLocationKey(s, p)
	cache := p.workingCommentLocations
	if key == cache.key && (cache.retryAfter.IsZero() || time.Now().Before(cache.retryAfter)) {
		return
	}
	state, _ := a.collaborationViewState(s)
	anchors := map[string]collaboration.Anchor{}
	for id, th := range state.Threads {
		if isWorkingComment(th.Anchor) && (th.Anchor.Worktree == "" || th.Anchor.Worktree == p.repo.Location()) {
			anchors[id] = th.Anchor
		}
	}
	repo := p.repo
	if len(anchors) == 0 {
		return
	}
	display := a.externalDisplay()
	a.taskRepo(&p.sourceJob, repo, "check-comment-locations", func(ctx context.Context) (func(), error) {
		rows := workingcommentread.Read(ctx, repo, anchors)
		return func() {
			if a.externalForeground() && display == a.externalDisplay() && a.foregroundPage(s, p) && key == a.workingCommentLocationKey(s, p) {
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
	s, p, target, loc := v.owner, v.origin, v.args.Target, v.commentLocation
	repo, anchor := loc.repo, loc.anchor
	thread := strings.TrimPrefix(target, "thread:")
	e := a.commands.active
	a.taskRepo(&loc.page.sourceJob, repo, "locate-working-comment", func(ctx context.Context) (func(), error) {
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
			q.Scope = anchor.Source
			if !workingcommentread.ValidScope(q.Scope) {
				q.Scope = "unstaged"
			}
			q.Comparison.Scope = q.Scope
			view := q.collaborationValue()
			view.Open = true
			restorePageSidebar(q, capturePageSidebar(p))
			if row.Status == "history" || row.Status == "legacy" {
				view.HistoryOpen, view.HistoryThread = true, thread
			} else if anchor.Kind == "line" {
				q.reopenFile(row.Path)
				q.pendingComment = &location
				q.fullContext = true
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
	if !ok || d.currentPath != anchor.Path && patch.OldName != anchor.Path && patch.NewName != anchor.Path {
		return workingcommentread.Location{}, false
	}
	start, end := anchor.Line, anchor.EndLine
	if verified.Status == "current" && verified.Path == d.currentPath {
		start, end = verified.Line, verified.End
	}
	fresh, err := collaborationLineAnchor(d, anchor.Side, start, end)
	if err != nil || fresh.Context != anchor.Context {
		return workingcommentread.Location{}, false
	}
	return workingcommentread.Location{Status: "current", Line: start, End: end}, true
}
