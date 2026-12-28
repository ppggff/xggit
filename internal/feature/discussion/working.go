package discussion

import (
	"fmt"
	"xggit/internal/collaboration"
	"xggit/internal/pagekind"
	"xggit/internal/workingcommentread"
)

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

func (c *Projection) WorkingSummary(notes State, anchor collaboration.Anchor, worktree string, rows map[string]workingcommentread.Location, revision uint64, full bool) *UIWorkingComments {
	v := &UIWorkingComments{Overview: anchor.Kind == "working" && anchor.Source == "all", Open: notes.HistoryOpen(), Thread: notes.HistoryThread(), Confirm: notes.HistoryConfirm(), ConfirmedRevision: notes.HistoryConfirmRevision()}

	if rows != nil {
		v.Revision = revision
	}
	if full {
		v.Locations = map[string]UIWorkingComment{}
	}

	for _, th := range c.discussionIndex().threads {
		if !Working(th.Anchor) || th.Anchor.Worktree != "" && th.Anchor.Worktree != worktree {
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

func ScopeLabel(scope string) string {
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

func Origin(anchor collaboration.Anchor, t func(string) string) string {
	scope := t(ScopeLabel(anchor.Source))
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

// ObserveWorking filters both the compact and display passes before they
// attempt to load an anchor or query the published discussion.
func ObserveWorking(kind pagekind.Kind, open, connected bool) bool {
	return kind == pagekind.Working && open && connected
}
