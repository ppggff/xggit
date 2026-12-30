// Package preferences holds the settings of the application and the rules for
// their values. It neither reads nor writes the file that keeps them.
package preferences

import (
	"slices"
	"strings"

	"xggit/internal/avatar"
	"xggit/internal/diagnostic"
	"xggit/internal/diffreading"
	"xggit/internal/historyview"
	"xggit/internal/titlebar"
	"xggit/internal/typeface"
)

// Values are the settings as the settings file keeps them, next to what other
// features store in it.
type Values struct {
	ControlValues
	ProgramValues
	Font  string
	Theme string
	ReadingValues
	UpdateValues
	Typefaces typeface.Set `json:",omitempty"`
}

type ControlValues struct {
	AutomationEnabled bool `json:"localCLIEnabled"`
	OptIns[bool]
	AutomationContentRead  bool
	ActivityMotionDisabled bool
	ToolbarOrder           []string `json:",omitempty"`
	ToolbarSlots           int
	ToolbarUsage           map[string]titlebar.Use
}

type ProgramValues struct {
	GitExecutable      string
	OperationsDisabled bool
	Diagnostics        *diagnostic.Config
}

type ReadingValues struct {
	HoverModifier      string
	AvatarSource       string `json:",omitempty"`
	AvatarDirectory    string `json:",omitempty"`
	AvatarShape        string `json:",omitempty"`
	Language           string
	FontSize           float32
	TabSize            int
	ShowWhitespace     bool
	DiffMarkerPosition string
	ListHoverDisabled  []string `json:",omitempty"`
	DiffContext        string
	HashLength         int
	GraphLaneSpacing   int `json:",omitempty"`
	HistoryBatch       int
	AutoHistoryLimit   int
	Wrap               bool
	SourceWrap         *bool `json:",omitempty"`
	BlameWrap          bool  `json:",omitempty"`
	SearchContextWrap  bool  `json:",omitempty"`
	MarkdownCodeWrap   bool  `json:",omitempty"`
	CommandOutputWrap  bool  `json:",omitempty"`
	Layout             int
}

type UpdateValues struct {
	AutoUpdateChecksDisabled     bool `json:",omitempty"`
	AutoUpdateCheckIntervalHours int  `json:",omitempty"`
	InterfaceZoom                int  `json:",omitempty"`
}

// Defaults are the settings of a new installation.
func Defaults() Values {
	logs := diagnostic.Defaults()
	return Values{
		DiffMarkerPosition: MarkersFixed, ToolbarSlots: 3, Diagnostics: &logs, HoverModifier: "shift",
		AvatarSource: avatar.Letters, AvatarShape: avatar.Rounded, Font: "monospace", FontSize: 13, TabSize: 4,
		HashLength: 9, GraphLaneSpacing: historyview.DefaultGraphLaneSpacing, HistoryBatch: 200, AutoHistoryLimit: 100000,
	}
}

// Known replaces what this version cannot use, for example in a file of
// another version. Openers are the commands that the toolbar can offer.
func (v Values) Known(openers []string) Values {
	logs := diagnostic.Defaults()
	if v.Diagnostics != nil {
		logs = diagnostic.Normalize(*v.Diagnostics)
	}
	v.Diagnostics = &logs
	v.FontSize = max(9, min(30, v.FontSize))
	v.Typefaces = typeface.Normalize(v.Typefaces)
	v.TabSize = max(1, min(16, v.TabSize))
	v.ToolbarSlots = titlebar.SlotCount(v.ToolbarSlots)
	v.ToolbarUsage = titlebar.Normalize(openers, v.ToolbarUsage)
	v.ToolbarOrder = titlebar.FixedOrder(openers, v.ToolbarOrder, v.ToolbarUsage, v.ToolbarSlots)
	v.DiffMarkerPosition = Markers(v.DiffMarkerPosition)
	v.HoverModifier = Modifier(v.HoverModifier)
	known := v.Avatars().Known()
	v.AvatarSource, v.AvatarShape = known.Source, known.Shape
	v.HashLength = HashLength(v.HashLength)
	v.GraphLaneSpacing = historyview.NormalizeGraphLaneSpacing(v.GraphLaneSpacing)
	v.HistoryBatch = HistoryBatch(v.HistoryBatch)
	v.AutoHistoryLimit = HistoryLimit(v.AutoHistoryLimit)
	return v
}

func (v ReadingValues) Avatars() avatar.Settings {
	return avatar.Settings{Source: v.AvatarSource, Directory: v.AvatarDirectory, Shape: v.AvatarShape}
}

// NoListHover reports whether the rows of a list do not react to the pointer.
func (v ReadingValues) NoListHover(list string) bool {
	return slices.Contains(v.ListHoverDisabled, list)
}

// Titlebar is how the title bar is set up.
func (v ControlValues) Titlebar() titlebar.Configuration {
	return titlebar.Configuration{Slots: titlebar.SlotCount(v.ToolbarSlots), Motion: !v.ActivityMotionDisabled}
}

func (v *ControlValues) setTitlebar(c titlebar.Configuration) {
	v.ToolbarSlots, v.ActivityMotionDisabled = c.Slots, !c.Motion
}

func (v Values) WithTitlebar(c titlebar.Configuration) Values {
	v.setTitlebar(c)
	return v
}

// Where the marks of added and removed lines are.
const (
	MarkersFixed  = "fixed"
	MarkersNative = "native"
)

func Markers(position string) string {
	if position == MarkersNative {
		return MarkersNative
	}
	return MarkersFixed
}

// DiffContexts are the numbers of unchanged lines that can surround a change.
var DiffContexts = diffreading.Contexts()

func DiffContext(lines string) string {
	if !slices.Contains(DiffContexts, lines) {
		return "3"
	}
	return lines
}

// SourceWraps reports whether source text wraps. Without a choice of its own it
// follows the diffs, as before the two were separate.
func SourceWraps(diff bool, source *bool) bool {
	if source == nil {
		return diff
	}
	return *source
}

// SourceWrap is the choice to keep so that source text wraps as wanted.
func SourceWrap(diff, source bool) *bool {
	return sourceOverride(diff, &source)
}

func sourceOverride(diff bool, source *bool) *bool {
	if source != nil && diff == *source {
		return nil
	}
	return source
}

// Modifier is what has to be held to see more about a commit, or "always".
func Modifier(key string) string {
	switch key {
	case "always", "alt", "shift":
		return key
	}
	return "shift"
}

func HashLength(n int) int {
	if n == 0 {
		return 9
	}
	return max(7, min(64, n))
}

// HistoryBatch is how many commits are read at a time; 0 reads all of them.
func HistoryBatch(n int) int {
	if n == 0 {
		return 0
	}
	if n < 1 {
		return 200
	}
	return min(1000, n)
}

// HistoryLimit is how many commits may still be read at once. -1 is unlimited
// and 0 never reads all. Other values count what the filters leave.
func HistoryLimit(n int) int {
	if n < -1 {
		return 100000
	}
	return n
}

func Language(tag string) string {
	if strings.HasPrefix(strings.ToLower(tag), "en") {
		return "en"
	}
	return "zh-Hans"
}

// Zooms are the sizes of the interface, in percent.
var Zooms = []int{75, 80, 90, 100, 110, 125, 150, 175, 200}

func Zoom(percent int) int {
	if slices.Contains(Zooms, percent) {
		return percent
	}
	return 100
}

// HistoryPageSize limits each read even if the preference requests every
// commit. Zero still means continue through all subsequent pages.
func HistoryPageSize(batch int) int {
	n := HistoryBatch(batch)
	if n == 0 {
		return 1000
	}
	return n
}

// HistoryPolicy is copied at admission. Workers never access live settings.
type HistoryPolicy struct {
	Batch, AutoLimit int
	All              bool
}

func HistoryReadPolicy(batch, autoLimit int) HistoryPolicy {
	return HistoryPolicy{Batch: HistoryPageSize(batch), AutoLimit: autoLimit, All: batch == 0}
}
