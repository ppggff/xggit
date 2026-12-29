package discussion

import (
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/workingcommentread"
)

// DisplaySource describes what is actually on screen. During a transition
// its commit and working-tree base may differ from the latest selection.
type DisplaySource struct {
	Kind                   pagekind.Kind
	Commit, Head, Location string
	Target                 readtarget.ReadingTarget
	Selected               int
	Working                bool
}

func (doc DisplaySource) Anchor() collaboration.Anchor {
	v := collaboration.Anchor{Kind: "commit", OID: doc.Commit, Old: doc.Target.Comparison.Old, New: doc.Target.Comparison.New}
	if doc.Working {
		v.Kind, v.OID = "working", doc.Head
		if _, live := doc.Target.HeadScopedTarget(); live && doc.Target.Comparison.Old != "" {
			v.OID = doc.Commit
		}
		v.Worktree, v.Source = doc.Location, doc.Target.Scope
		if v.Source == "" {
			v.Source = doc.Target.Comparison.Scope
		}
	} else if doc.Selected == 2 || doc.Kind == pagekind.Compare {
		v.Kind, v.OID = "comparison", doc.Target.Comparison.New
	}
	return v
}

func (doc DisplaySource) Content(path string, body filebodyview.Document) Content {
	return Content{Anchor: doc.Anchor(), Path: path, Document: body}
}

// WorkingLine first considers an independently verified move and then
// checks the exact side, lines and context against the displayed patch.
func (c Content) WorkingLine(anchor collaboration.Anchor, verified workingcommentread.Location) (workingcommentread.Location, bool) {
	return DisplayedWorkingLine(anchor, verified, func() Content { return c })
}

// DisplayedWorkingLine avoids projecting a document for a fixed anchor.
func DisplayedWorkingLine(anchor collaboration.Anchor, verified workingcommentread.Location, read func() Content) (workingcommentread.Location, bool) {
	if anchor.Worktree == "" || anchor.Kind != "line" {
		return workingcommentread.Location{}, false
	}
	c := read()
	current := c.Anchor
	if current.Worktree != anchor.Worktree || current.Source != anchor.Source {
		return workingcommentread.Location{}, false
	}
	patch, ok := c.Document.Patch()
	if !ok || c.Path != anchor.Path && patch.OldName != anchor.Path && patch.NewName != anchor.Path {
		return workingcommentread.Location{}, false
	}
	start, end := anchor.Line, anchor.EndLine
	if verified.Status == "current" && verified.Path == c.Path {
		start, end = verified.Line, verified.End
	}
	fresh, err := c.Line(anchor.Side, start, end)
	if err != nil || fresh.Context != anchor.Context {
		return workingcommentread.Location{}, false
	}
	return workingcommentread.Location{Status: "current", Line: start, End: end}, true
}

func (c Content) HasLine(key string, anchor collaboration.Anchor, verified workingcommentread.Location, retain func() bool) bool {
	if _, ok := c.WorkingLine(anchor, verified); ok {
		return true
	}
	if anchor.Path != c.Path {
		return false
	}
	fresh, err := c.Line(anchor.Side, anchor.Line, anchor.EndLine)
	return err == nil && key == collaboration.AnchorEditor(fresh) || retain()
}

func ShownLine(key string, expanded bool, preview int, kind pagekind.Kind, loading bool) (collaboration.Anchor, bool) {
	anchor, err := ParseAnchor(key)
	return anchor, err == nil && anchor.Kind == "line" && expanded && preview == 0 && kind != pagekind.Artifact && !loading
}

// DraftAt keeps a working draft only against its original editing instance.
func DraftAt(anchor collaboration.Anchor, editing, path string, same func() bool, input func() (string, collaboration.Anchor, string, bool), document func() string) bool {
	if !Working(anchor) || editing != collaboration.AnchorEditor(anchor) || !same() {
		return false
	}
	if anchor.Kind != "working" && (anchor.Kind != "line" || anchor.Path != path) {
		return false
	}
	owner, request, doc, ok := input()
	return ok && owner == editing && SameAnchor(request, anchor) && doc == document()
}
