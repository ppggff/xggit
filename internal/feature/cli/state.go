package cli

import (
	"maps"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Saved is the part of settings managed by the connection command. Restore
// doesn't start a server, clear any logs or create a mark.
type Saved struct{ Enabled, ContentRead bool }
type Access struct{ enabled, contentRead bool }

func Restore(v Saved) Access                { return Access{v.Enabled, v.ContentRead} }
func (a Access) Save() Saved                { return Saved{a.enabled, a.contentRead} }
func (a Access) WithEnabled(on bool) Access { return Access{on, on} }
func (a Access) Summary() feature.PanelSummary {
	return feature.PanelSummary{Panel: "automation", Visible: a.enabled, Key: cmdkernel.Key(a.Save())}
}

// State is scoped to a running instance. Mark identity includes a page,
// document, pose, author and permission revision. Do not restore these on restart.
type State struct {
	reportSession uint64
	marks         map[uint64]MarkGroup
}

func (s State) ReportVisible(open bool, session uint64) bool {
	return open && s.reportSession != 0 && s.reportSession == session
}
func (s State) WithReport(session uint64) State { s.reportSession = session; return s }
func (s State) Mark(number uint64) (MarkGroup, bool) {
	group, ok := s.marks[number]
	return group.detached(), ok
}
func (g MarkGroup) detached() MarkGroup { g.Items = slices.Clone(g.Items); return g }
func (s State) Groups() []MarkGroup {
	if len(s.marks) == 0 {
		return nil
	}
	groups := sortedMarks(s.marks)
	for i, g := range groups {
		groups[i] = g.detached()
	}
	return groups
}

// Remove groups containing line marks when access to loaded text is revoked.
// Whole-region marks remain usable.
func (s State) WithoutContent() State {
	changed := false
	for number, group := range s.marks {
		for _, item := range group.Items {
			if item.Target.Start > 0 {
				if !changed {
					s.marks = maps.Clone(s.marks)
					changed = true
				}
				delete(s.marks, number)
				break
			}
		}
	}
	return s
}
func (s State) withoutGroup(number uint64) State {
	s.marks = maps.Clone(s.marks)
	delete(s.marks, number)
	return s
}
func (s State) withGroup(group MarkGroup, existing bool, live func(MarkGroup) bool) State {
	s.marks = maps.Clone(s.marks)
	if s.marks == nil {
		s.marks = map[uint64]MarkGroup{}
	}
	if !existing && len(s.marks) >= 128 {
		for _, old := range sortedMarks(s.marks) {
			if !live(old.detached()) {
				delete(s.marks, old.Number)
				break
			}
		}
	}
	s.marks[group.Number] = group.detached()
	return s
}
