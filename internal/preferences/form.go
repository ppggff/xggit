package preferences

import (
	"maps"
	"slices"
	"strings"

	"xggit/internal/avatar"
	"xggit/internal/diagnostic"
	"xggit/internal/historyview"
	"xggit/internal/titlebar"
	"xggit/internal/typeface"
	"xggit/internal/updatecheck"
)

// Form is the settings as the settings window edits them. The workspace file
// keeps it, so an absent value is one that the version that saved it did not
// have.
type Form struct {
	// LegacyAutomation is only carried from and to old workspace files. It turns
	// nothing on.
	LegacyAutomation      *bool `json:"AutomationEnabled,omitempty"`
	AutomationEnabled     *bool `json:"localCLIEnabled,omitempty"`
	CLIFeedback           *bool `json:"cliFeedback,omitempty"`
	CLIUsageRecording     *bool `json:"cliUsageRecording,omitempty"`
	AutomationContentRead *bool
	ActivityMotion        *bool
	AutoUpdateChecks      *bool `json:",omitempty"`
	ToolbarSlots          *int
	GitExecutable         string
	RecordOperations      bool
	Diagnostics           diagnostic.Config
	Font                  string
	FontSize              float32
	TabSize               int
	DiffContext           string
	DiffMarkerPosition    string   `json:",omitempty"`
	ListHoverDisabled     []string `json:",omitempty"`
	ShowWhitespace        bool
	Wrap                  bool
	SourceWrap            *bool `json:",omitempty"`
	BlameWrap             bool  `json:",omitempty"`
	SearchContextWrap     bool  `json:",omitempty"`
	MarkdownCodeWrap      bool  `json:",omitempty"`
	CommandOutputWrap     bool  `json:",omitempty"`
	Layout                int
	Theme                 string
	HoverModifier         string
	AvatarSource          string `json:",omitempty"`
	AvatarDirectory       string `json:",omitempty"`
	AvatarShape           string `json:",omitempty"`
	HashLength            int
	GraphLaneSpacing      int `json:",omitempty"`
	Language              string
	HistoryBatch          int
	AutoHistoryLimit      int

	AutoUpdateCheckIntervalHours int          `json:",omitempty"`
	Typefaces                    typeface.Set `json:",omitzero"`
}

// Form shows the settings.
func (v Values) Form() Form {
	logs := diagnostic.Defaults()
	if v.Diagnostics != nil {
		logs = diagnostic.Normalize(*v.Diagnostics)
	}
	bar, known := v.Titlebar(), v.Avatars().Known()
	updates := !v.AutoUpdateChecksDisabled
	return Form{
		AutomationEnabled: &v.AutomationEnabled, AutomationContentRead: &v.AutomationContentRead,
		CLIFeedback: &v.CLIFeedback, CLIUsageRecording: &v.CLIUsageRecording,
		ActivityMotion: &bar.Motion, ToolbarSlots: &bar.Slots,
		AutoUpdateChecks: &updates, AutoUpdateCheckIntervalHours: updatecheck.Hours(v.AutoUpdateCheckIntervalHours),
		GitExecutable: v.GitExecutable, RecordOperations: !v.OperationsDisabled, Diagnostics: logs,
		Font: v.Font, FontSize: v.FontSize, TabSize: v.TabSize, Typefaces: typeface.Normalize(v.Typefaces),
		DiffContext: DiffContext(v.DiffContext), DiffMarkerPosition: Markers(v.DiffMarkerPosition),
		ShowWhitespace: v.ShowWhitespace, Layout: v.Layout, ListHoverDisabled: append([]string{}, v.ListHoverDisabled...),
		Wrap: v.Wrap, SourceWrap: v.SourceWrap, BlameWrap: v.BlameWrap, SearchContextWrap: v.SearchContextWrap,
		MarkdownCodeWrap: v.MarkdownCodeWrap, CommandOutputWrap: v.CommandOutputWrap,
		Theme: v.Theme, HoverModifier: v.HoverModifier, Language: Language(v.Language),
		AvatarSource: known.Source, AvatarDirectory: v.AvatarDirectory, AvatarShape: known.Shape,
		HashLength: v.HashLength, GraphLaneSpacing: historyview.NormalizeGraphLaneSpacing(v.GraphLaneSpacing),
		HistoryBatch: HistoryBatch(v.HistoryBatch), AutoHistoryLimit: HistoryLimit(v.AutoHistoryLimit),
	}
}

// With gives the settings that the form asks for. What it leaves out stays.
func (v Values) With(f Form) Values {
	if f.AutoUpdateChecks != nil {
		v.AutoUpdateChecksDisabled = !*f.AutoUpdateChecks
	}
	if f.AutoUpdateCheckIntervalHours != 0 {
		v.AutoUpdateCheckIntervalHours = updatecheck.Hours(f.AutoUpdateCheckIntervalHours)
	}
	if f.Typefaces != nil {
		v.Typefaces = typeface.Normalize(f.Typefaces)
	}
	if f.AutomationEnabled != nil {
		v.AutomationEnabled = *f.AutomationEnabled
		v.AutomationContentRead = v.AutomationEnabled
	}
	if f.CLIFeedback != nil {
		v.CLIFeedback = *f.CLIFeedback
	}
	if f.CLIUsageRecording != nil {
		v.CLIUsageRecording = *f.CLIUsageRecording
	}
	bar := v.Titlebar()
	if f.ActivityMotion != nil {
		bar.Motion = *f.ActivityMotion
	}
	if f.ToolbarSlots != nil {
		bar.Slots = titlebar.SlotCount(*f.ToolbarSlots)
	}
	v = v.WithTitlebar(bar)
	v.OperationsDisabled = !f.RecordOperations
	logs := diagnostic.Normalize(f.Diagnostics)
	v.Diagnostics = &logs
	v.Font = strings.TrimSpace(f.Font)
	if v.Font == "" {
		v.Font = "monospace"
	}
	v.FontSize = max(9, min(30, f.FontSize))
	v.TabSize = max(1, min(16, f.TabSize))
	v.DiffContext = DiffContext(f.DiffContext)
	if f.DiffMarkerPosition != "" {
		v.DiffMarkerPosition = Markers(f.DiffMarkerPosition)
	}
	if f.ListHoverDisabled != nil {
		v.ListHoverDisabled = slices.Clone(f.ListHoverDisabled)
	}
	v.ShowWhitespace, v.Layout = f.ShowWhitespace, f.Layout
	v.Wrap, v.SourceWrap = f.Wrap, f.SourceWrap
	v.BlameWrap, v.SearchContextWrap = f.BlameWrap, f.SearchContextWrap
	v.MarkdownCodeWrap, v.CommandOutputWrap = f.MarkdownCodeWrap, f.CommandOutputWrap
	v.HashLength = HashLength(f.HashLength)
	if f.GraphLaneSpacing != 0 {
		v.GraphLaneSpacing = historyview.NormalizeGraphLaneSpacing(f.GraphLaneSpacing)
	}
	v.HistoryBatch, v.AutoHistoryLimit = HistoryBatch(f.HistoryBatch), HistoryLimit(f.AutoHistoryLimit)
	v.Theme, v.HoverModifier = f.Theme, Modifier(f.HoverModifier)
	if f.AvatarSource != "" {
		v.AvatarSource, v.AvatarDirectory = f.Avatars().Known().Source, strings.TrimSpace(f.AvatarDirectory)
	}
	if f.AvatarShape != "" {
		v.AvatarShape = f.Avatars().Known().Shape
	}
	v.Language = Language(f.Language)
	return v
}

func (f Form) Avatars() avatar.Settings {
	return avatar.Settings{Source: f.AvatarSource, Directory: f.AvatarDirectory, Shape: f.AvatarShape}
}

// Completed fills in what a form that is still open was saved without.
func (f Form) Completed(v Values) Form {
	if f.DiffMarkerPosition == "" {
		f.DiffMarkerPosition = v.DiffMarkerPosition
	}
	f.DiffMarkerPosition = Markers(f.DiffMarkerPosition)
	if f.ListHoverDisabled == nil {
		f.ListHoverDisabled = append([]string{}, v.ListHoverDisabled...)
	}
	if f.GraphLaneSpacing == 0 {
		f.GraphLaneSpacing = v.GraphLaneSpacing
	}
	f.GraphLaneSpacing = historyview.NormalizeGraphLaneSpacing(f.GraphLaneSpacing)
	if f.Typefaces == nil {
		f.Typefaces = v.Typefaces
	}
	f.Typefaces = typeface.Normalize(f.Typefaces)
	return f
}

// Clone shares nothing with f that could be written to.
func (f Form) Clone() Form {
	f.Typefaces = maps.Clone(f.Typefaces)
	f.ListHoverDisabled = slices.Clone(f.ListHoverDisabled)
	f.SourceWrap = SourceWrap(f.Wrap, SourceWraps(f.Wrap, f.SourceWrap))
	for _, choice := range []**bool{&f.LegacyAutomation, &f.AutomationEnabled, &f.CLIFeedback, &f.CLIUsageRecording, &f.AutomationContentRead, &f.ActivityMotion, &f.AutoUpdateChecks} {
		if *choice != nil {
			value := **choice
			*choice = &value
		}
	}
	if f.ToolbarSlots != nil {
		slots := *f.ToolbarSlots
		f.ToolbarSlots = &slots
	}
	return f
}
