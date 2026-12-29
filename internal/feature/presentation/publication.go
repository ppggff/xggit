package presentation

import (
	"errors"
	"xggit/internal/feature"
)

// Policy follows a display request through preparation and the guarded
// recheck. A no-op still needs to finish a requested checkpoint.
type Policy struct {
	Columns, Checkpoint    bool
	Input, ClearsReference bool
}
type Publication struct {
	Effect              string
	CancelLocate, Store bool
}

func (p Policy) Publication(target, before, after feature.PresentationSummary, hasSettings bool, reference func() bool) (Publication, error) {
	if target.Path != "" && (after.Path != target.Path || after.Revision != target.Revision) {
		return Publication{}, errors.New("阅读目标已变化，请重新选择")
	}
	v := Publication{CancelLocate: p.ClearsReference && reference()}
	if before == after {
		return v, nil
	}
	v.Effect = "reading.presentation.applied"
	if p.Input && after.Kind == "filter-focus" {
		v.Effect = "reading.navigation.requested"
	}
	v.Store = hasSettings
	return v, nil
}
