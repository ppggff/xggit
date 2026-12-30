package settings

import (
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
	"xggit/internal/feature"

	"xggit/internal/cmdkernel"
	"xggit/internal/preferences"
	"xggit/internal/settingsview"
	"xggit/internal/viewstate"
)

// Reading is how far the window has been scrolled.
type Reading = settingsview.Reading

// State is the settings window: the form as it is edited, and where the user is
// in it. It is a value: a change makes another one, and what it holds is never
// written to.
type State struct {
	open    bool
	session uint64 // a new one each time the window opens or closes
	form    preferences.Form
	limit   string // the history limit as typed
	// numbers are the number fields as typed. The keys are those of the
	// workspace file, which has always used some of the labels.
	numbers  map[string]viewstate.NumberInput
	category string // as saved, which can be of another version
	place    place
	reading  Reading
}

// place is what the user looks for in the window. It belongs to one session.
type place struct {
	session, revision, reveals uint64
	query, field               string
}

// SavedSettings is the window in the workspace file.
type SavedSettings struct {
	Numbers              map[string]*viewstate.NumberInput
	SettingsCategory     string `json:",omitempty"`
	SettingsX, SettingsY float32
	Settings             bool
	SettingsDraft        preferences.Form
	AutoLimitText        string
}

// Restore shows the window as it was saved. Engine.Restore also completes the
// form.
func Restore(v SavedSettings) State {
	s := State{open: v.Settings, form: v.SettingsDraft, limit: v.AutoLimitText, category: v.SettingsCategory, reading: Reading{X: v.SettingsX, Y: v.SettingsY}}
	if v.Numbers != nil {
		s.numbers = map[string]viewstate.NumberInput{}
		for key, number := range v.Numbers {
			if number != nil {
				s.numbers[key] = *number
			}
		}
	}
	return s
}

func (s State) Save() SavedSettings {
	v := SavedSettings{Settings: s.open, SettingsDraft: s.form, AutoLimitText: s.limit, SettingsCategory: s.category, SettingsX: s.reading.X, SettingsY: s.reading.Y}
	if s.numbers != nil {
		v.Numbers = map[string]*viewstate.NumberInput{}
		for key, number := range s.numbers {
			v.Numbers[key] = &number
		}
	}
	return v
}

func (s State) Open() bool      { return s.open }
func (s State) Session() uint64 { return s.session }

// Form is what the window edits, and LimitText the history limit as typed.
func (s State) Form() preferences.Form { return s.form.Clone() }
func (s State) LimitText() string      { return s.limit }

// Category is the page of the window that is shown.
func (s State) Category() string { return settingsview.NormalizeCategory(s.category) }

// Shows reports whether the window is open at a category that was chosen.
func (s State) Shows(category string) bool { return s.open && s.category == category }

// Lifetime identifies the texts of the window for as long as typing continues
// them.
func (s State) Lifetime(run string) string { return fmt.Sprintf("%s:%d", run, s.session) }

// WithWindow opens or closes the window over the form that it has.
func (s State) WithWindow(open bool, session uint64) State {
	s.open, s.session = open, session
	return s
}

// WithTheme chooses a theme in the form.
func (s State) WithTheme(id string) State {
	s.form.Theme = id
	return s
}

// Filled starts the form anew with the settings in use.
func (s State) Filled(v preferences.Values, text func(string) string) State {
	s.form = v.Form()
	s.limit = limitText(s.form.AutoHistoryLimit, text)
	s.numbers = nil
	return s.typed(text)
}

// numbered has number fields of its own to write to.
func (s State) numbered() State {
	s.numbers = maps.Clone(s.numbers)
	if s.numbers == nil {
		s.numbers = map[string]viewstate.NumberInput{}
	}
	return s
}

// typed gives every number field its text.
func (s State) typed(text func(string) string) State {
	s = s.numbered()
	for _, name := range catalog.numbers {
		f := catalog.byName[name].number.current(s.form, text)
		n := s.numbers[f.key]
		if !n.Initialized {
			n.NumberDraft = f.shown().NumberDraft
		}
		_, n.Valid = f.parse(n.Draft)
		s.numbers[f.key] = n
	}
	return s
}

// Rebased follows a line spacing that was saved outside the window, unless the
// form has another one.
func (s State) Rebased(before, spacing int, text func(string) string) State {
	f := catalog.byName["graphLaneSpacing"].number.current(s.form, text)
	n, typed := s.numbers[f.key]
	if s.form.GraphLaneSpacing != before || typed && n.Initialized && (!n.Valid || n.Draft != strconv.Itoa(before)) {
		return s
	}
	s.form.GraphLaneSpacing = spacing
	if typed {
		f.value = float64(spacing)
		n.NumberDraft = f.shown().NumberDraft
		s = s.numbered()
		s.numbers[f.key] = n
	}
	return s
}

func (s State) placed() place {
	if !s.open || s.place.session != s.session {
		return place{session: s.session}
	}
	return s.place
}

// Number is a number field as typed.
type Number struct {
	Text  string `json:"text"`
	Valid bool   `json:"valid"`
}

func (s State) Numbers(text func(string) string) map[string]Number {
	out := map[string]Number{}
	for _, name := range catalog.numbers {
		key := catalog.byName[name].number.savedKey(text)
		if n := s.numbers[key]; n.Initialized {
			out[name] = Number{n.Draft, n.Valid}
		}
	}
	return out
}

// Key changes with what the form holds.
func (s State) Key(text func(string) string) string {
	return cmdkernel.Key(struct {
		Draft   preferences.Form
		Limit   string
		Numbers map[string]Number
	}{s.form, s.limit, s.Numbers(text)})
}

// A blank key means a legacy workspace used the translated label as a key.
type numberSpec struct {
	label, fixedKey string
	low, high       float64
	read            func(preferences.Form) float64
	set             func(*preferences.Form, int)
}

func numeric(name, category, label, key string, low, high float64, read func(preferences.Form) float64, set func(*preferences.Form, int)) definition {
	return definition{name: name, category: category, number: &numberSpec{label: label, fixedKey: key, low: low, high: high, read: read, set: set}}
}

func (spec *numberSpec) savedKey(text func(string) string) string {
	if spec.fixedKey != "" {
		return spec.fixedKey
	}
	return text(spec.label)
}

func (spec *numberSpec) current(f preferences.Form, text func(string) string) number {
	return number{key: spec.savedKey(text), value: spec.read(f), numberSpec: spec}
}

type number struct {
	*numberSpec
	key   string
	value float64
}

func (f number) parse(typed string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) && v >= f.low && v <= f.high
}

// shown is the field before anything has been typed into it.
func (f number) shown() viewstate.NumberInput {
	typed := strconv.FormatFloat(f.value, 'f', 0, 64)
	_, valid := f.parse(typed)
	return viewstate.NumberInput{NumberDraft: viewstate.NumberDraft{Draft: typed, Valid: valid, Initialized: true}}
}

func limitText(n int, text func(string) string) string {
	switch n {
	case -1:
		return text("无限")
	case 0:
		return text("关闭")
	}
	return strconv.Itoa(n)
}

func parseLimit(typed string, text func(string) string) (int, bool) {
	switch typed = strings.TrimSpace(typed); typed {
	case text("无限"), "unlimited", "-1":
		return -1, true
	case text("关闭"), "off", "0":
		return 0, true
	}
	n, err := strconv.Atoi(typed)
	return n, err == nil && n >= 1 && n <= 1000000000
}

func FormExecutable(s State, installed string) string {
	if s.Open() {
		return s.form.GitExecutable
	}
	return installed
}

func (s State) WindowFact(section string, text func(string) string, generation uint64, running bool) *feature.PanelSummary {
	return &feature.PanelSummary{Panel: "settings", Visible: s.Open(), Mode: section, Key: s.Key(text), SettingsSession: s.Session(), ProbeGeneration: generation, ProbeRunning: running}
}
