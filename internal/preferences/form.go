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
	DraftControls
	GitExecutable    string
	RecordOperations bool
	Diagnostics      diagnostic.Config
	TextSettings
	ListHoverDisabled []string `json:",omitempty"`
	DisplaySettings
	GraphLaneSpacing int `json:",omitempty"`
	Language         string
	HistoryBatch     int
	AutoHistoryLimit int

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
	// Keep only the optional scalar values alive for the life of the draft.
	controls := controlCopy{
		enabled: v.AutomationEnabled, content: v.AutomationContentRead, choices: v.OptIns,
		motion: bar.Motion, slots: bar.Slots, updates: !v.AutoUpdateChecksDisabled,
	}
	return Form{
		AutomationEnabled: &controls.enabled, AutomationContentRead: &controls.content,
		AppOptIns: controls.draftOptIns(), ActivityMotion: &controls.motion, ToolbarSlots: &controls.slots,
		AutoUpdateChecks: &controls.updates, AutoUpdateCheckIntervalHours: updatecheck.Hours(v.AutoUpdateCheckIntervalHours),
		GitExecutable: v.GitExecutable, RecordOperations: !v.OperationsDisabled, Diagnostics: logs,
		Font: v.Font, FontSize: v.FontSize, TabSize: v.TabSize, Typefaces: typeface.Normalize(v.Typefaces),
		DiffContext: DiffContext(v.DiffContext), DiffMarkerPosition: Markers(v.DiffMarkerPosition),
		ShowWhitespace: v.ShowWhitespace, Layout: v.Layout, ListHoverDisabled: append([]string{}, v.ListHoverDisabled...),
		Wrap: v.Wrap, SourceWrap: copyChoice(&controls.source, v.SourceWrap),
		BlameWrap: v.BlameWrap, SearchContextWrap: v.SearchContextWrap,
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
	v.OptIns = applyOptIns(v.OptIns, f.AppOptIns)
	bar := v.Titlebar()
	if f.ActivityMotion != nil {
		bar.Motion = *f.ActivityMotion
	}
	if f.ToolbarSlots != nil {
		bar.Slots = titlebar.SlotCount(*f.ToolbarSlots)
	}
	v.setTitlebar(bar)
	v.OperationsDisabled = !f.RecordOperations
	// Both pointer-valued settings belong to the new installation. A
	// subsequent edit of the submitted form must change neither.
	owned := struct {
		logs   diagnostic.Config
		source bool
	}{logs: diagnostic.Normalize(f.Diagnostics)}
	v.Diagnostics = &owned.logs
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
	v.Wrap, v.SourceWrap = f.Wrap, copyChoice(&owned.source, f.SourceWrap)
	v.BlameWrap, v.SearchContextWrap = f.BlameWrap, f.SearchContextWrap
	v.MarkdownCodeWrap, v.CommandOutputWrap = f.MarkdownCodeWrap, f.CommandOutputWrap
	v.HashLength = HashLength(f.HashLength)
	if f.GraphLaneSpacing != 0 {
		v.GraphLaneSpacing = historyview.NormalizeGraphLaneSpacing(f.GraphLaneSpacing)
	}
	v.HistoryBatch, v.AutoHistoryLimit = HistoryBatch(f.HistoryBatch), HistoryLimit(f.AutoHistoryLimit)
	v.Theme, v.HoverModifier = f.Theme, Modifier(f.HoverModifier)
	if f.AvatarSource != "" || f.AvatarShape != "" {
		known := f.Avatars().Known()
		if f.AvatarSource != "" {
			v.AvatarSource, v.AvatarDirectory = known.Source, strings.TrimSpace(f.AvatarDirectory)
		}
		if f.AvatarShape != "" {
			v.AvatarShape = known.Shape
		}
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
	f.DraftControls, f.SourceWrap = CloneChoices(f.DraftControls, sourceOverride(f.Wrap, f.SourceWrap))
	return f
}
