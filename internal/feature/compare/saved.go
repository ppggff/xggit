package compare

import (
	"xggit/internal/feature"
	"xggit/internal/workspacesnapshot"
)

// Saved is how a page shows its comparison, in the workspace file.
type Saved struct {
	ComparisonOnly        bool `json:",omitempty"`
	ComparisonCompact     bool `json:",omitempty"`
	ComparisonMetadata    bool `json:",omitempty"`
	ComparisonHistoryOpen bool `json:",omitempty"`
	ComparisonCommon      bool `json:",omitempty"`
	ComparisonFileHistory bool `json:",omitempty"`
}

func Restore(v Saved) State { return State{}.Restored(v) }

func (s State) Save() Saved {
	return Saved{s.only, s.compact, s.metadata, s.open, s.shared, s.file}
}

func (s State) Restored(v Saved) State {
	s.only, s.compact, s.metadata = v.ComparisonOnly, v.ComparisonCompact, v.ComparisonMetadata
	s.open, s.shared, s.file = v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory
	return s
}

// SavedInputs is what is typed on the page about its comparison.
type SavedInputs struct {
	ComparisonFind     workspacesnapshot.AppListFind `json:",omitzero"`
	CompareA, CompareB string
}

// Inputs has the saved form SavedInputs.
type Inputs struct {
	find  workspacesnapshot.AppListFind
	typed [2]string
}

func RestoreInputs(v SavedInputs) Inputs {
	return Inputs{v.ComparisonFind, [2]string{v.CompareA, v.CompareB}}
}

func (v Inputs) Save() SavedInputs { return SavedInputs{v.find, v.typed[0], v.typed[1]} }

func (s State) Inputs() Inputs { return Inputs{s.find, s.inputs} }

func (s State) WithInputs(v Inputs) State {
	s.find, s.inputs = v.find, v.typed
	return s
}

var (
	savedChoices = feature.NewPart("AppSavedPage", Restore)
	savedInputs  = feature.NewPart("AppPageInputs", RestoreInputs)
)
