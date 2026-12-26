package discussion

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
	"xggit/internal/historyread"
)

func ParseAnchor(editing string) (collaboration.Anchor, error) {
	var v collaboration.Anchor
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(editing, "anchor:"))
	if err == nil {
		err = json.Unmarshal(b, &v)
	}
	return v, err
}

func Windowed(anchor collaboration.Anchor) bool {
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

// Content describes the version already displayed, including the exact diff
// whose line numbers a local comment may cite.
type Content struct {
	Anchor   collaboration.Anchor
	Path     string
	Document filebodyview.Document
}

func (c Content) Line(side string, start, end int) (collaboration.Anchor, error) {
	v, vpath := c.Anchor, c.Path
	if start < 1 || end < start || (side != "old" && side != "new") || vpath == "" {
		return v, fmt.Errorf("无效评论行")
	}
	patch, ok := c.Document.Patch()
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
	v.Kind, v.Path, v.Side, v.Line, v.EndLine = "line", vpath, side, start, end
	if v.Worktree == "" && side == "old" {
		v.OID = v.Old
	} else if v.Worktree == "" && historyread.FixedRevision(v.New) {
		v.OID = v.New
	}
	v.Context = collaboration.Hash(text)
	return v, nil
}

func SameAnchor(a, b collaboration.Anchor) bool {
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
func MatchesAnchor(s collaboration.State, editing string, anchor collaboration.Anchor) bool {
	if strings.HasPrefix(editing, "anchor:") {
		v, err := ParseAnchor(editing)
		return err == nil && SameAnchor(v, anchor)
	}
	if anchor.Kind == "commit" {
		return MatchesCommit(s, editing, anchor.OID)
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
	return ok && SameAnchor(th.Anchor, anchor)
}

// Resolve both typed and older editor identities, including direct-parent replies.
func DraftTarget(state collaboration.State, d collaboration.Draft) (collaboration.Anchor, string, error) {
	if d.Anchor.Kind != "" {
		return d.Anchor, "", nil
	}
	parts := strings.SplitN(d.Kind, ":", 3)
	if len(parts) < 2 {
		return collaboration.Anchor{}, "", fmt.Errorf("草稿目标无效")
	}
	switch parts[0] {
	case "anchor":
		a, e := ParseAnchor(d.Kind)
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
func (p Page) CommitLoaded(oid string) bool {
	if oid == "" {
		return false
	}
	if p.Commit == oid {
		return true
	}
	for _, co := range p.Commits {
		if co.OID == oid {
			return true
		}
	}
	return false
}
func MatchesCommit(s collaboration.State, editing, oid string) bool {
	if strings.HasPrefix(editing, "thread:commit:") {
		return strings.TrimPrefix(editing, "thread:commit:") == oid
	}
	parts := strings.SplitN(editing, ":", 2)
	if len(parts) != 2 {
		return false
	}
	id := parts[1]
	if parts[0] == "comment" || parts[0] == "reply-to" {
		id = s.Comments[id].Thread
	}
	t, ok := s.Threads[id]
	return ok && t.Anchor.Kind == "commit" && t.Anchor.OID == oid
}

// Day precision keeps detached rendering stable between frames.
func Working(anchor collaboration.Anchor) bool {
	return anchor.Kind == "working" || anchor.Kind == "line" && (anchor.Worktree != "" || anchor.Snapshot != "")
}
