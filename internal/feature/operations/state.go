// Package operations shows what the user has done: the retained records, the
// conditions on the list, one opened record, and the commands that change them.
package operations

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/stdwidgets"
)

// State is what the user has chosen in the window and where they read. Methods
// that change something return a copy.
type State struct {
	open     bool
	session  uint64 // changes when the window opens, closes or is restored
	query    string
	here     bool   // only the repository in front
	result   string // "" until one has been chosen
	expanded string

	position stdwidgets.ListPosition
	version  uint64 // of the position; a report about an older one is late
}

// SavedHistory is the state in the workspace file.
type SavedHistory struct {
	Operations                   bool
	ActionsList                  stdwidgets.ListPosition
	ActionFilter, ActionExpanded string
	ActionResult                 string
	ActionRepoOnly               bool
}

const (
	allResults = "all"
	abnormal   = "abnormal"
	running    = "running"
	canceled   = "canceled"
)

// The workspace file has always held the result by its Chinese name.
var results = []struct{ id, name string }{{allResults, "全部结果"}, {abnormal, "仅异常"}, {running, "正在运行"}, {canceled, "已取消"}}

func resultName(id string) string {
	for _, r := range results {
		if r.id == id {
			return r.name
		}
	}
	return ""
}

func (s State) Save() SavedHistory {
	return SavedHistory{Operations: s.open, ActionsList: s.position, ActionFilter: s.query, ActionExpanded: s.expanded, ActionResult: resultName(s.result), ActionRepoOnly: s.here}
}

// Restore starts a session with a saved state.
func Restore(v SavedHistory) State { return State{}.restored(v) }

// restored takes over what was saved, as another session of the window.
func (s State) restored(v SavedHistory) State {
	s.open, s.query, s.here, s.expanded, s.position = v.Operations, v.ActionFilter, v.ActionRepoOnly, v.ActionExpanded, v.ActionsList
	s.result = ""
	for _, r := range results {
		if r.name == v.ActionResult {
			s.result = r.id
		}
	}
	s.session++
	s.version++
	return s
}

func (s State) Open() bool       { return s.open }
func (s State) Session() uint64  { return s.session }
func (s State) Query() string    { return s.query }
func (s State) Expanded() string { return s.expanded }

// Result is the condition on what became of an operation.
func (s State) Result() string {
	if s.result == "" {
		return allResults
	}
	return s.result
}

// Scope is "repository" when only the one in front is listed.
func (s State) Scope() string {
	if s.here {
		return "repository"
	}
	return "all"
}

func (s State) key() string {
	return cmdkernel.Key(struct{ Query, Scope, Result, Expanded string }{s.query, s.Scope(), s.Result(), s.expanded})
}

// PanelSummary is the window in the receipts of its own commands.
func (s State) PanelSummary() feature.PanelSummary {
	return feature.PanelSummary{Session: s.session, Panel: "operations", Visible: s.open, Key: s.key(), Selected: s.expanded}
}

// WithOpen opens or closes the window, as the session that a receipt names.
func (s State) WithOpen(open bool, session uint64) State {
	s.open, s.session = open, session
	return s
}

func (s State) withExpanded(id string) State {
	s.expanded = id
	return s
}

func (s State) withPosition(at stdwidgets.ListPosition) State {
	s.position = at
	return s
}

func FilterDefaults(v map[string]string, s State) {
	v["query"], v["scope"], v["result"] = s.Query(), s.Scope(), s.Result()
}
func TargetDefaults(v map[string]string, s State, selecting bool) {
	v["target"] = s.Expanded()
	if selecting {
		v["visible"] = "true"
	}
}

// WindowFact is the minimal identity for a companion open or close.
// Full panel projections may include unrelated selection or display data.
func (s State) WindowFact() *feature.PanelSummary {
	return &feature.PanelSummary{Panel: "operations", Visible: s.open, Session: s.session}
}
