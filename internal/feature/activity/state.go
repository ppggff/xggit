// Package activity shows what the application is doing and where the user has
// been: the running tasks, the recent places, and the panel that lists them.
package activity

import "xggit/internal/feature"

// State is whether the panel is open. Methods that change something return a
// copy.
type State struct {
	open    bool
	session uint64 // changes when the panel opens or closes
}

// SavedPanel is the state in the workspace file.
type SavedPanel struct{ Activity bool }

func (s State) Save() SavedPanel { return SavedPanel{s.open} }

func Restore(v SavedPanel) State { return State{}.Restored(v) }

// Restored opens the panel as it was, which is not a use of it.
func (s State) Restored(v SavedPanel) State {
	s.open = v.Activity
	return s
}

func (s State) Open() bool      { return s.open }
func (s State) Session() uint64 { return s.session }

// WithOpen opens or closes the panel, as the session that a receipt names.
func (s State) WithOpen(open bool, session uint64) State {
	s.open, s.session = open, session
	return s
}

// toggled is the state after the user has asked for the panel or dismissed it.
func (s State) toggled(open bool) State {
	if s.open != open {
		s.session++
	}
	s.open = open
	return s
}

func (s State) PanelSummary() feature.PanelSummary {
	return feature.PanelSummary{Panel: "activity", Visible: s.open, Session: s.session}
}
