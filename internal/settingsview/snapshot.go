// Package settingsview is the detached, immutable settings form projection.
package settingsview

import (
	"github.com/egoist/mygo/ui"
	"maps"
	"slices"
	"xggit/internal/viewstate"
)

type Kind uint8

const SearchInputKey = "settings/search"

const (
	Text Kind = iota + 1
	Number
	Toggle
	Menu
	Segmented
	Theme
	AutoLimit
)

type Choice struct {
	Value, Label, Tooltip string
	Disabled              bool
}
type Field struct {
	Category, HoverGroup                                                                            string
	WrapGroup                                                                                       bool
	AccessibleLabel                                                                                 string
	Region, Name, Label, Caption, Value, Selected, InputKey, Lifetime, Placeholder, Tooltip, Header string
	Kind                                                                                            Kind
	Standalone, Invalid, Disabled, Fill, Inline, Hidden                                             bool
	NumberValue, Low, High                                                                          float64
	NumberKey                                                                                       string
	NumberState                                                                                     viewstate.NumberInput
	Options                                                                                         []Choice
}
type Reading struct {
	X, Y    float32
	Version uint64
}
type Style struct {
	MenuDecorated, InputDecorated, PrimaryDecorated                             bool
	MenuBorder, InputBorder, Primary, PrimaryHover, PrimaryPressed, PrimaryText ui.Color
}
type Git struct {
	Error, Current, CurrentPath, Probe, Failure, FailureDetail, CancelKey, JobError, JobErrorDetail string
	ProbeDisabled, Busy, SettingsBusy                                                               bool
}

// ReportVersion is the detached identity of the observed CLI report.
// No service handle or discovery credentials enter the view.
type ReportVersion struct{ Listener, Revision uint64 }

type Values struct {
	NoResultHover                                                       bool
	InvalidField, Category, ValidationMessage                           string
	SearchQuery, RevealedField                                          string
	Scene, FormToken, SampleFont                                        string
	CLIReport, CLIUsageStatus, CLIStatus, CLIHint, CLIInstance, CLIPath string
	CLIReportVersion                                                    ReportVersion
	UpdateResult, UpdateCheckLabel, UpdateCheckReason                   string
	SampleSize                                                          float32
	Session, RevealVersion                                              uint64
	Open, AutoLimitValid, NumbersValid, SaveDisabled                    bool
	Reading                                                             Reading
	Git                                                                 Git
	Style                                                               Style
}
type Snapshot struct {
	values Values
	fields []Field
	labels map[string]string
}

func cloneField(field Field) Field { field.Options = slices.Clone(field.Options); return field }
func New(values Values, fields []Field, labels map[string]string) Snapshot {
	fields = slices.Clone(fields)
	for i := range fields {
		fields[i] = cloneField(fields[i])
	}
	return Snapshot{values: values, fields: fields, labels: maps.Clone(labels)}
}
func (s Snapshot) Values() Values { return s.values }
func (s Snapshot) Fields() []Field {
	fields := slices.Clone(s.fields)
	for i := range fields {
		fields[i] = cloneField(fields[i])
	}
	return fields
}
func (s Snapshot) Text(key string) string {
	if value, ok := s.labels[key]; ok {
		return value
	}
	return key
}
