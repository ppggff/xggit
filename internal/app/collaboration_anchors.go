package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"xggit/internal/collaboration"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/workingcommentread"
)

func anchorEditor(anchor collaboration.Anchor) string {
	return collaboration.AnchorEditor(anchor)
}
func parseAnchorEditor(editing string) (collaboration.Anchor, error) {
	var v collaboration.Anchor
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(editing, "anchor:"))
	if err == nil {
		err = json.Unmarshal(b, &v)
	}
	return v, err
}

// Frozen displayed context, not the ambient selection at publish time.
func collaborationAnchor(p *page) collaboration.Anchor {
	d := displayedDetailPage(p)
	v := collaboration.Anchor{Kind: "commit", OID: d.commit.OID, Old: d.Comparison.Old, New: d.Comparison.New}
	if externalWorkingPage(d) {
		v.Kind, v.OID = "working", d.repo.Head
		if _, live := d.ReadingTarget.HeadScopedTarget(); live && d.Comparison.Old != "" {
			v.OID = d.commit.OID
		}
		v.Worktree, v.Source = d.repo.Location(), d.Scope
		if v.Source == "" {
			v.Source = d.Comparison.Scope
		}
	} else if d.timeline.Selected().Len() == 2 || d.kind == pagekind.Compare {
		v.Kind, v.OID = "comparison", d.Comparison.New
	}
	return v
}

func (a *App) displayedCollaborationAnchor(s *session, p *page) collaboration.Anchor {
	if fixed, err := parseAnchorEditor(p.collaboration.Editing); err == nil && fixed.Kind == "working" && a.retainWorkingDraftAnchor(s, p, fixed) {
		return fixed
	}
	return collaborationAnchor(p)
}

func windowedWholeDiscussion(anchor collaboration.Anchor) bool {
	switch anchor.Kind {
	case "commit":
		return true
	case "comparison":
		return historyread.FixedRevision(anchor.Old) && historyread.FixedRevision(anchor.New)
	case "working":
		return anchor.Worktree != "" || anchor.Snapshot != "" && historyread.FixedRevision(anchor.OID)
	default:
		return false
	}
}

func (a *App) displayedLineDiscussion(s *session, p *page, key string) bool {
	if a.current() != s || s.current() != p {
		return false
	}
	anchor, err := parseAnchorEditor(key)
	d := displayedDetailPage(p)
	if err != nil || anchor.Kind != "line" || !p.collaboration.Expanded[key] ||
		d.preview != 0 || d.kind == pagekind.Artifact || d.loadingSnapshot {
		return false
	}
	if anchor.Worktree != "" {
		var verified workingcommentread.Location
		if rows := a.currentWorkingCommentRows(s, p); rows != nil {
			_, projection := a.collaborationViewState(s)
			index, _ := collaborationAnchorIndexKey(anchor)
			for _, th := range projection.discussionIndex().anchors[index] {
				verified = rows[th.ID]
				if verified.Status == "current" {
					break
				}
			}
		}
		if _, ok := displayedWorkingCommentLine(d, anchor, verified); ok {
			return true
		}
	}
	if anchor.Path != d.currentPath {
		return false
	}
	fresh, err := collaborationLineAnchor(d, anchor.Side, anchor.Line, anchor.EndLine)
	return err == nil && key == anchorEditor(fresh) || a.retainWorkingDraftAnchor(s, p, anchor)
}

func collaborationLineAnchor(p *page, side string, start, end int) (collaboration.Anchor, error) {
	v := collaborationAnchor(p)
	d := displayedDetailPage(p)
	if start < 1 || end < start || (side != "old" && side != "new") || d.currentPath == "" {
		return v, fmt.Errorf("无效评论行")
	}
	patch, ok := d.bodyDocumentValue().Patch()
	if !ok {
		return v, fmt.Errorf("文件没有 Diff")
	}
	text := ""
	count := 0
	for _, h := range patch.Hunks {
		old, n := h.OldStart, h.NewStart
		for _, line := range h.Lines {
			if len(line) == 0 || line[0] == '\\' {
				continue
			}
			index := n
			valid := line[0] != '-'
			if side == "old" {
				index = old
				valid = line[0] != '+'
			}
			if valid && index >= start && index <= end {
				text += line[1:] + "\n"
				count++
			}
			if line[0] != '+' {
				old++
			}
			if line[0] != '-' {
				n++
			}
		}
	}
	if count != end-start+1 {
		return v, fmt.Errorf("评论范围包含尚未读取的行，请先展开原文")
	}
	v.Kind, v.Path, v.Side, v.Line, v.EndLine = "line", d.currentPath, side, start, end
	if v.Worktree == "" && side == "old" {
		v.OID = d.Comparison.Old
	} else if v.Worktree == "" && historyread.FixedRevision(d.Comparison.New) {
		v.OID = d.Comparison.New
	}
	v.Context = collaboration.Hash(text)
	return v, nil
}

func sameCollaborationAnchor(a, b collaboration.Anchor) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case "commit":
		return a.OID == b.OID
	case "comparison":
		return a.Old == b.Old && a.New == b.New
	case "working":
		return a.Worktree == b.Worktree && a.OID == b.OID && a.Source == b.Source && a.Snapshot == b.Snapshot
	case "line":
		return a.Worktree == b.Worktree && a.Source == b.Source && a.Path == b.Path && a.Side == b.Side && a.Line == b.Line && a.EndLine == b.EndLine && a.Old == b.Old && a.New == b.New && a.Context == b.Context && a.Snapshot == b.Snapshot
	case "todo":
		return a.Todo == b.Todo
	case "repo":
		return true
	}
	return false
}
func collaborationEditorMatchesAnchor(s collaboration.State, editing string, anchor collaboration.Anchor) bool {
	if strings.HasPrefix(editing, "anchor:") {
		v, err := parseAnchorEditor(editing)
		return err == nil && sameCollaborationAnchor(v, anchor)
	}
	if anchor.Kind == "commit" {
		return collaborationEditorMatches(s, editing, anchor.OID)
	}
	parts := strings.SplitN(editing, ":", 2)
	if len(parts) != 2 {
		return false
	}
	id := parts[1]
	if parts[0] == "comment" || parts[0] == "reply-to" {
		id = s.Comments[id].Thread
	}
	th, ok := s.Threads[id]
	return ok && sameCollaborationAnchor(th.Anchor, anchor)
}

// Resolve both typed and older editor identities, including direct-parent replies.
func collaborationDraftTarget(state collaboration.State, d collaboration.Draft) (collaboration.Anchor, string, error) {
	if d.Anchor.Kind != "" {
		return d.Anchor, "", nil
	}
	parts := strings.SplitN(d.Kind, ":", 3)
	if len(parts) < 2 {
		return collaboration.Anchor{}, "", fmt.Errorf("草稿目标无效")
	}
	switch parts[0] {
	case "anchor":
		a, e := parseAnchorEditor(d.Kind)
		return a, "", e
	case "todo", "item-note":
		return collaboration.Anchor{Kind: "todo", Todo: parts[1]}, "", nil
	case "thread":
		if len(parts) == 3 {
			a := collaboration.Anchor{Kind: parts[1]}
			if a.Kind == "commit" {
				a.OID = parts[2]
			} else {
				a.Todo = parts[2]
			}
			return a, "", nil
		}
	case "reply", "convert":
		th, ok := state.Threads[parts[1]]
		if ok && th.Space == d.Space {
			return th.Anchor, th.ID, nil
		}
	case "reply-to", "comment":
		co, ok := state.Comments[parts[1]]
		th, found := state.Threads[co.Thread]
		if ok && found && th.Space == d.Space {
			return th.Anchor, th.ID, nil
		}
	}
	return collaboration.Anchor{}, "", fmt.Errorf("原讨论不可用，草稿保留")
}

// New legacy drafts have the same verified-source requirement as typed drafts.
func collaborationCommitLoaded(p *page, oid string) bool {
	if oid == "" {
		return false
	}
	if p.commit.OID == oid {
		return true
	}
	for _, co := range p.timeline.All() {
		if co.OID == oid {
			return true
		}
	}
	return false
}
