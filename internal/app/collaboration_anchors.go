package app

// Cross-feature coordination. Bind the displayed file and the active discussion.

import (
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/workingcommentread"
)

func discussionSource(d *page) discussion.DisplaySource {
	v := discussion.DisplaySource{Kind: d.Kind(), Commit: d.CommitID(), Target: d.ReadingTarget(), Selected: d.timeline.Selected().Len(), Working: externalWorkingPage(d)}
	if v.Working {
		v.Head, v.Location = d.repo.Head, d.repo.Location()
	}
	return v
}

func collaborationAnchor(p *page) collaboration.Anchor {
	return discussionSource(displayedDetailPage(p)).Anchor()
}

func (a *App) displayedCollaborationAnchor(s *session, p *page) collaboration.Anchor {
	if fixed, err := discussion.ParseAnchor(p.notes.Editing()); err == nil && fixed.Kind == "working" && a.retainWorkingDraftAnchor(s, p, fixed) {
		return fixed
	}
	return collaborationAnchor(p)
}

func (a *App) displayedLineDiscussion(s *session, p *page, key string) bool {
	if a.current() != s || s.current() != p {
		return false
	}
	d := displayedDetailPage(p)
	anchor, ok := discussion.ShownLine(key, p.notes.Expanded(key), d.Preview(), d.Kind(), d.loadingSnapshot)
	if !ok {
		return false
	}
	var verified workingcommentread.Location
	if anchor.Worktree != "" {
		if rows := a.currentWorkingCommentRows(s, p); rows.Ready() {
			_, projection := a.collaborationViewState(s)
			verified = projection.CurrentLine(anchor, rows)
		}
	}
	return discussionContent(d).HasLine(key, anchor, verified, func() bool { return a.retainWorkingDraftAnchor(s, p, anchor) })
}

func discussionContent(p *page) discussion.Content {
	d := displayedDetailPage(p)
	return discussionSource(d).Content(d.CurrentPath(), d.bodyDocumentValue())
}
