package app

// Cross-feature coordination. Bind the displayed file and the active discussion.

import (
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/pagekind"
	"xggit/internal/workingcommentread"
)

func anchorEditor(anchor collaboration.Anchor) string {
	return collaboration.AnchorEditor(anchor)
}

// Frozen displayed context, not the ambient selection at publish time.
func collaborationAnchor(p *page) collaboration.Anchor {
	d := displayedDetailPage(p)
	v := collaboration.Anchor{Kind: "commit", OID: d.CommitID(), Old: d.Comparison().Old, New: d.Comparison().New}
	if externalWorkingPage(d) {
		v.Kind, v.OID = "working", d.repo.Head
		if _, live := d.ReadingTarget().HeadScopedTarget(); live && d.Comparison().Old != "" {
			v.OID = d.CommitID()
		}
		v.Worktree, v.Source = d.repo.Location(), d.Scope()
		if v.Source == "" {
			v.Source = d.Comparison().Scope
		}
	} else if d.timeline.Selected().Len() == 2 || d.Kind() == pagekind.Compare {
		v.Kind, v.OID = "comparison", d.Comparison().New
	}
	return v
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
	anchor, err := discussion.ParseAnchor(key)
	d := displayedDetailPage(p)
	if err != nil || anchor.Kind != "line" || !p.notes.Expanded(key) ||
		d.Preview() != 0 || d.Kind() == pagekind.Artifact || d.loadingSnapshot {
		return false
	}
	if anchor.Worktree != "" {
		var verified workingcommentread.Location
		if rows := a.currentWorkingCommentRows(s, p); rows != nil {
			_, projection := a.collaborationViewState(s)
			verified = projection.CurrentLine(anchor, rows)
		}
		if _, ok := displayedWorkingCommentLine(d, anchor, verified); ok {
			return true
		}
	}
	if anchor.Path != d.CurrentPath() {
		return false
	}
	fresh, err := collaborationLineAnchor(d, anchor.Side, anchor.Line, anchor.EndLine)
	return err == nil && key == anchorEditor(fresh) || a.retainWorkingDraftAnchor(s, p, anchor)
}

func discussionContent(p *page) discussion.Content {
	d := displayedDetailPage(p)
	return discussion.Content{Anchor: collaborationAnchor(p), Path: d.CurrentPath(), Document: d.bodyDocumentValue()}
}
func collaborationLineAnchor(p *page, side string, start, end int) (collaboration.Anchor, error) {
	return discussionContent(p).Line(side, start, end)
}
