// Package discussion owns the page discussion and Todo list, their
// independent editor and reading positions, and local draft recovery.
package discussion

import (
	"maps"

	"xggit/internal/collaboration"
	"xggit/internal/workspacesnapshot"
)

// View is the flat command and workspace representation. A live Todo list
// exists on Todo pages only. Reading or editing a View cannot change a page.
type View workspacesnapshot.AppCollaborationView

type List struct {
	Find                                 workspacesnapshot.AppListFind
	FindReveal                           uint64
	Selected, Query, Filter, Tag, Branch string
	Scroll, ListScroll                   float32
}

func (v List) ListQuery() string {
	if v.Find.Enabled {
		return ""
	}
	return v.Query
}
func (v View) List() List {
	return List{Selected: v.Selected, Query: v.Query, Filter: v.Filter, Tag: v.Tag, Find: v.Find, FindReveal: v.FindReveal, Branch: v.Branch, Scroll: v.Scroll, ListScroll: v.ListScroll}
}
func (v View) Selecting(target string) View {
	v.Selected, v.Editing, v.Thread = target, "", ""
	return v
}
func EditorTarget(editing string) string {
	if editing == "drafts" || editing == "grants" {
		return ""
	}
	return editing
}
func enabled(v map[string]bool) map[string]bool {
	if v == nil {
		return nil
	}
	out := make(map[string]bool, len(v))
	for k, on := range v {
		if on {
			out[k] = true
		}
	}
	return out
}
func (v View) Clone() View {
	v.Editing = EditorTarget(v.Editing)
	v.Expanded, v.Collapsed = enabled(v.Expanded), enabled(v.Collapsed)
	v.Positions = maps.Clone(v.Positions)
	v.DiscussionReading = maps.Clone(v.DiscussionReading)
	return v
}

type Panel struct {
	Editing, Thread               string
	Open                          bool
	Expanded, Collapsed           map[string]bool
	Positions                     map[string]float32
	DiscussionReading             map[string]workspacesnapshot.AppDiscussionPosition
	HistoryOpen                   bool
	HistoryThread, HistoryConfirm string
	HistoryConfirmRevision        uint64
}

type State struct {
	panel               Panel
	list, legacy        *List
	mount, findRevision uint64
	line                int
	comment             *collaboration.Anchor
}

// Todo creates a list owned by the page. Other page kinds use the zero value.
func Todo() State             { return State{list: &List{}} }
func (s State) HasList() bool { return s.list != nil }
func (s State) List() List {
	if s.list != nil {
		return *s.list
	}
	return List{}
}
func (s State) SharesList(other State) bool    { return s.list != nil && s.list == other.list }
func (s State) Mount() uint64                  { return s.mount }
func (s State) FindRevision() uint64           { return s.findRevision }
func (s State) Editing() string                { return s.panel.Editing }
func (s State) Thread() string                 { return s.panel.Thread }
func (s State) Open() bool                     { return s.panel.Open }
func (s State) HistoryOpen() bool              { return s.panel.HistoryOpen }
func (s State) HistoryThread() string          { return s.panel.HistoryThread }
func (s State) HistoryConfirm() string         { return s.panel.HistoryConfirm }
func (s State) HistoryConfirmRevision() uint64 { return s.panel.HistoryConfirmRevision }
func (s State) Expanded(key string) bool       { return s.panel.Expanded[key] }
func (s State) Collapsed() map[string]bool     { return maps.Clone(s.panel.Collapsed) }
func (s State) Position(key string) float32    { return s.panel.Positions[key] }
func (s State) Reading(key string) workspacesnapshot.AppDiscussionPosition {
	return s.panel.DiscussionReading[key]
}
func (s State) Panel() Panel {
	p := s.panel
	p.Expanded, p.Collapsed = maps.Clone(p.Expanded), maps.Clone(p.Collapsed)
	p.Positions, p.DiscussionReading = maps.Clone(p.Positions), maps.Clone(p.DiscussionReading)
	return p
}
func (s State) View() View {
	d, t := s.panel, s.List()
	return View{Editing: d.Editing, Thread: d.Thread, Open: d.Open, Expanded: d.Expanded, Collapsed: d.Collapsed,
		Positions: d.Positions, DiscussionReading: d.DiscussionReading, HistoryOpen: d.HistoryOpen,
		HistoryThread: d.HistoryThread, HistoryConfirm: d.HistoryConfirm, HistoryConfirmRevision: d.HistoryConfirmRevision,
		Selected: t.Selected, Query: t.Query, Filter: t.Filter, Tag: t.Tag, Branch: t.Branch,
		Find: t.Find, FindReveal: t.FindReveal, Scroll: t.Scroll, ListScroll: t.ListScroll}.Clone()
}

// ReplacesMount checks only identity and visibility. Reading the same
// discussion at a new position preserves its active input and composition.
func (s State) ReplacesMount(v View) bool {
	old := s.panel
	return old.Editing != v.Editing || s.List().Selected != v.Selected || old.Thread != v.Thread || old.Open != v.Open || old.HistoryOpen != v.HistoryOpen ||
		old.HistoryThread != v.HistoryThread || old.HistoryConfirm != v.HistoryConfirm || old.HistoryConfirmRevision != v.HistoryConfirmRevision ||
		!maps.Equal(old.Expanded, v.Expanded) || !maps.Equal(old.Collapsed, v.Collapsed)
}
func (s State) WithView(v View) State {
	v = v.Clone()
	if s.ReplacesMount(v) {
		s.mount++
	}
	s.panel = Panel{Editing: v.Editing, Thread: v.Thread, Open: v.Open, Expanded: v.Expanded, Collapsed: v.Collapsed,
		Positions: v.Positions, DiscussionReading: v.DiscussionReading, HistoryOpen: v.HistoryOpen,
		HistoryThread: v.HistoryThread, HistoryConfirm: v.HistoryConfirm, HistoryConfirmRevision: v.HistoryConfirmRevision}
	if s.list != nil {
		old, next := *s.list, v.List()
		if old.Find != next.Find || old.Query != next.Query || old.Filter != next.Filter || old.Tag != next.Tag || old.Branch != next.Branch {
			s.findRevision++
		}
		if old != next {
			s.list = &next
		}
	}
	return s
}
func (s State) Finished(selected string) State {
	v := s.View()
	v.Editing = ""
	if selected != "" && s.list != nil {
		v.Selected = selected
	}
	return s.WithView(v)
}
func (s State) SelectedEntry(target string) State { return s.WithView(s.View().Selecting(target)) }
func (s State) SelectedComment(entry, comment string) State {
	v := s.View()
	key := "todo:" + entry
	if v.Expanded == nil {
		v.Expanded = map[string]bool{}
	}
	if v.DiscussionReading == nil {
		v.DiscussionReading = map[string]workspacesnapshot.AppDiscussionPosition{}
	}
	v.Expanded[key] = true
	v.DiscussionReading[key] = workspacesnapshot.AppDiscussionPosition{RowKey: "comment/" + comment}
	return s.WithView(v)
}

// A requested reveal belongs to the originating page and is consumed on
// delivery of the matching file. It never survives restart.
func (s State) Line() int            { return s.line }
func (s State) WithLine(n int) State { s.line = n; return s }
func (s State) Comment() *collaboration.Anchor {
	if s.comment == nil {
		return nil
	}
	a := *s.comment
	return &a
}
func (s State) WithComment(a *collaboration.Anchor) State {
	s.comment = nil
	if a != nil {
		v := *a
		s.comment = &v
	}
	return s
}

type Saved struct {
	Collaboration View `json:",omitzero"`
}
type Checkpoint struct{ view View }

func Restore(v Saved) Checkpoint {
	c := v.Collaboration.Clone()
	c.FindReveal = 0
	return Checkpoint{c}
}
func (c Checkpoint) Save() Saved { return Saved{c.view.Clone()} }
func (s State) Checkpoint() Checkpoint {
	v := s.View()
	v.FindReveal = 0
	if old := s.legacy; old != nil {
		v.Selected, v.Query, v.Filter, v.Tag, v.Branch = old.Selected, old.Query, old.Filter, old.Tag, old.Branch
		v.Scroll, v.ListScroll = old.Scroll, old.ListScroll
	}
	return Checkpoint{v}
}
func (s State) Restored(c Checkpoint) State {
	s = s.WithView(c.view)
	s.legacy = nil
	if t := c.view.List(); s.list == nil && t != (List{}) {
		// Older v2 checkpoints could contain Todo fields on a history page.
		// Keep them solely for the round trip, without activating a list.
		s.legacy = &t
	}
	return s
}

// VisibleCollapsed projects explicit folds for the comment tree. The view
// always receives a writable set, even before a fold is recorded.
func (s State) VisibleCollapsed() map[string]bool {
	if s.panel.Collapsed == nil {
		return map[string]bool{}
	}
	return enabled(s.panel.Collapsed)
}
