package discussion

import (
	"errors"
	"strings"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

type LocationRoute uint8

const (
	CommitRoute LocationRoute = iota
	TodoRoute
	RepositoryRoute
	WorkingRoute
)

// Destination resolves the object once. A working-tree target is verified
// separately and never reinterpreted as a fixed commit.
type Destination struct {
	Anchor collaboration.Anchor
	Thread string
	Route  LocationRoute
}

func Locate(anchor collaboration.Anchor, target string) (Destination, error) {
	v := Destination{Anchor: anchor, Thread: ThreadID(target)}
	switch {
	case anchor.Kind == "todo":
		v.Route = TodoRoute
		return v, nil
	case anchor.Kind == "repo":
		v.Route = RepositoryRoute
		return v, nil
	case Working(anchor):
		v.Route = WorkingRoute
		return v, nil
	}
	if (anchor.Kind == "comparison" || anchor.Kind == "line") && historyread.FixedRevision(anchor.New) {
		v.Anchor.OID = anchor.New
	}
	if v.Anchor.OID == "" {
		return Destination{}, errors.New("该条目没有关联提交")
	}
	return v, nil
}

type CommitDestination struct {
	Commit, Path, Old, New string
	Selected               []string
	Parent                 int
	SourceLine, DiffLine   bool
}

func (d Destination) CommitPage(commit gitread.Commit, empty string) CommitDestination {
	a := d.Anchor
	v := CommitDestination{Commit: a.OID, Path: a.Path, Old: empty, New: a.OID, Selected: []string{a.OID}, Parent: -1}
	if len(commit.Parents) > 0 {
		v.Old = commit.Parents[0]
	}
	if a.Kind == "commit" && a.New == a.OID {
		for i, parent := range commit.Parents {
			if parent == a.Old {
				v.Parent, v.Old = i, parent
				break
			}
		}
	}
	if a.Kind == "comparison" || a.Kind == "line" {
		v.Old, v.New = a.Old, a.New
		v.SourceLine = a.Kind == "line" && a.Old == a.New
		v.DiffLine = a.Kind == "line" && !v.SourceLine
		if !v.SourceLine {
			v.Selected = []string{a.Old, a.New}
		}
	}
	return v
}
func (d Destination) OpenView(v View) View {
	v.Open = d.Anchor.Kind != "line"
	v.Expanded = map[string]bool{collaboration.AnchorEditor(d.Anchor): true}
	v.Thread = d.Thread
	return v
}

// ThreadView selects a repository thread without changing the open editor.
func (d Destination) ThreadView(v View) View {
	v.Thread = d.Thread
	return v
}

func (d Destination) Title(short func(string) string) string {
	return "评论位置 · " + short(d.Anchor.OID)
}

// AtCommit keeps the source line or a frozen diff anchor until the file
// arrives. A whole-commit discussion does not change either pending target.
func (s State) AtCommit(d Destination, page CommitDestination) State {
	if page.SourceLine {
		return s.WithLine(d.Anchor.Line)
	}
	if page.DiffLine {
		return s.WithComment(&d.Anchor)
	}
	return s
}

// ThreadID accepts a qualified navigation target or an existing thread ID.
func ThreadID(target string) string { return strings.TrimPrefix(target, "thread:") }

// AtReading reveals a discussion on an existing document. Reusing a page
// keeps other expanded editors, the draft, and the surrounding panel state.
func (s State) AtReading(anchor collaboration.Anchor, target string) State {
	v := s.View()
	v.Thread = ThreadID(target)
	if anchor.Kind == "line" {
		if v.Expanded == nil {
			v.Expanded = make(map[string]bool)
		}
		v.Expanded[collaboration.AnchorEditor(anchor)] = true
	} else {
		v.Open = true
	}
	return s.WithView(v)
}
