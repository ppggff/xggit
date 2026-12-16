// Package activityview owns detached projections for the activity component.
// All containers are private, cloned at construction and copied on access.
package activityview

import (
	"github.com/egoist/mygo/ui"
	"maps"
	"slices"
)

type Job struct {
	Action                    string
	Key, Icon, Title, Context string
	Cancel                    bool
}
type Recent struct{ ID, Icon, PageKind, Summary, Title, Detail, Disabled string }
type Update struct {
	Key, Text, Label, Disabled, Error string
	Progress                          float64
	ShowProgress, Busy                bool
	RestartReady                      bool
}
type Values struct {
	Font                            string
	FontSize                        float32
	NoRecentHover                   bool
	Identity                        string
	Open, Active, HasUpdate, Motion bool
	Update                          Update
}

// SVG is an immutable native asset (its fields are private and it exposes no
// mutation API). Color is a value. Neither contains application business state.
type Icon struct {
	Name  string
	Image *ui.SVG
	Color ui.Color
}
type Snapshot struct {
	values  Values
	jobs    []Job
	recents []Recent
	icons   []Icon
	labels  map[string]string
}

func New(values Values, jobs []Job, recents []Recent, icons []Icon, labels map[string]string) Snapshot {
	return Snapshot{values: values, jobs: slices.Clone(jobs), recents: slices.Clone(recents), icons: slices.Clone(icons), labels: maps.Clone(labels)}
}
func (s Snapshot) Values() Values    { return s.values }
func (s Snapshot) Jobs() []Job       { return slices.Clone(s.jobs) }
func (s Snapshot) Recents() []Recent { return slices.Clone(s.recents) }
func (s Snapshot) Icon(name string) Icon {
	for _, icon := range s.icons {
		if icon.Name == name {
			return icon
		}
	}
	return Icon{Name: name}
}
func (s Snapshot) Text(key string) string {
	if value, ok := s.labels[key]; ok {
		return value
	}
	return key
}
