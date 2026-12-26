package discussion

import (
	"fmt"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
)

func References(state collaboration.State, todo collaboration.Todo) []collaborationview.TodoReference {
	var out []collaborationview.TodoReference
	for _, item := range todo.Items {
		target := collaboration.DescribeTodoItem(state, todo.Space, item)
		row := collaborationview.TodoReference{ID: item.ID, Number: item.PublicNumber, Title: target.Title, TargetNumber: target.Number,
			Note: item.Note, SourceMark: item.SourceMark, Excerpt: item.Excerpt}
		if !target.Available {
			row.Status = "unavailable"
		} else if item.Kind == "git" {
			q := item.Source
			start, end := q.Anchor.Line, q.Anchor.EndLine
			if start == 0 {
				start, end = q.Start, q.End
			}
			if start > 0 {
				row.Title += fmt.Sprintf(" · L%d", start)
				if end > start {
					row.Title += fmt.Sprintf("–%d", end)
				}
			}
			if q.Scope != "" || q.Anchor.Worktree != "" || q.Version == "worktree" || q.Version == "index" {
				row.Status = "needs_check"
			}
		}
		out = append(out, row)
	}
	return out
}
