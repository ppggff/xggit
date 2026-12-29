package discussion

import (
	"errors"
	"path/filepath"
	"xggit/internal/collaboration"
	"xggit/internal/workingcommentread"
)

type WorkingDestination struct {
	Location      collaboration.Anchor
	Original      collaboration.Anchor
	Thread, Scope string
	Current, Line bool
}

func LocateWorking(anchor collaboration.Anchor, thread string, row workingcommentread.Location) (WorkingDestination, error) {
	if row.Status != "current" && row.Status != "history" && row.Status != "legacy" {
		return WorkingDestination{}, errors.New("原位置暂不可核对，原页面保留")
	}
	v := WorkingDestination{Original: anchor, Location: anchor, Thread: thread, Scope: anchor.Source, Current: row.Status == "current"}
	if !workingcommentread.ValidScope(v.Scope) {
		v.Scope = "unstaged"
	}
	if v.Current && anchor.Kind == "line" {
		v.Line = true
		v.Location.Path, v.Location.Line, v.Location.EndLine = row.Path, row.Line, row.End
	}
	return v, nil
}

// OpenView points at history when the worktree changed. A moved line still
// uses the original editor key to identify its discussion.
func (d WorkingDestination) OpenView(view View) View {
	view.Open = true
	if !d.Current {
		view.HistoryOpen, view.HistoryThread = true, d.Thread
	} else if d.Line {
		view.Expanded = map[string]bool{collaboration.AnchorEditor(d.Original): true}
	}
	return view
}
func WorkingTitle(path string) string { return "未提交 · " + filepath.Base(path) }

// AtWorking installs an independently verified line only while it is
// current. A historical thread opens its history without moving the cursor.
func (s State) AtWorking(d WorkingDestination) State {
	v := d.OpenView(s.View())
	if d.Line {
		s = s.WithComment(&d.Location)
	}
	return s.WithView(v)
}
