package settings

import (
	"maps"
	"slices"
	"xggit/internal/historyview"
	"xggit/internal/preferences"
	"xggit/internal/titlebar"
	"xggit/internal/workspacesnapshot"
)

type Layout struct {
	InterfaceZoom        int                                      `json:"interfaceZoom"`
	Typefaces            map[string]workspacesnapshot.AppTypeface `json:"typefaces,omitempty"`
	TitlebarToken        string                                   `json:"titlebarToken"`
	ToolbarFixedActions  []Shown                                  `json:"toolbarFixedActions"`
	ToolbarRecentActions []Shown                                  `json:"toolbarRecentActions"`
	ToolbarSlots         int                                      `json:"toolbarSlots"`
	ToolbarActions       []Shown                                  `json:"toolbarCandidates"`
	Font                 string                                   `json:"font"`
	FontSize             float32                                  `json:"fontSize"`
	TabSize              int                                      `json:"tabSize"`
	SidebarVisible       bool                                     `json:"sidebarVisible"`
	SidebarWidth         float32                                  `json:"sidebarWidth"`
	HistoryHeight        float32                                  `json:"historyHeight"`
	GraphLaneSpacing     int                                      `json:"graphLaneSpacing"`
	FilesWidth           float32                                  `json:"filesWidth"`
	Theme                string                                   `json:"theme"`
	Language             string                                   `json:"language"`
	ListHoverDisabled    []string                                 `json:"listHoverDisabled,omitempty"`
	DiffMarkerPosition   string                                   `json:"diffMarkerPosition"`
	AvatarSource         string                                   `json:"avatarSource"`
	AvatarShape          string                                   `json:"avatarShape"`
	DiffColumns          int                                      `json:"diffColumns"`
	Wrap                 bool                                     `json:"wrap"`
	DiffWrap             bool                                     `json:"diffWrap"`
	SourceWrap           bool                                     `json:"sourceWrap"`
	BlameWrap            bool                                     `json:"blameWrap"`
	SearchContextWrap    bool                                     `json:"searchContextWrap"`
	MarkdownCodeWrap     bool                                     `json:"markdownCodeWrap"`
	CommandOutputWrap    bool                                     `json:"commandOutputWrap"`
	ShowWhitespace       bool                                     `json:"showWhitespace"`
	DiffContext          string                                   `json:"defaultDiffContext"`

	SidebarPreferredVisible bool `json:"sidebarPreferredVisible"`
}

type PaneLayout struct {
	Sidebar, History, Files        float32
	SidebarHidden, PreferredHidden bool
}

// DescribeLayout reports the effective UI and the saved preference for
// the sidebar separately. All mutable fields are detached from preferences.
func DescribeLayout(prefs preferences.Values, token string, panes PaneLayout) Layout {
	columns := 2
	if prefs.Layout == 1 {
		columns = 1
	}

	avatar := prefs.Avatars().Known()
	return Layout{InterfaceZoom: preferences.Zoom(prefs.InterfaceZoom),
		Typefaces:               maps.Clone(prefs.Typefaces),
		TitlebarToken:           token,
		ToolbarSlots:            titlebar.SlotCount(prefs.ToolbarSlots),
		ToolbarActions:          Summary(Ranked(prefs)),
		ToolbarFixedActions:     Summary(Fixed(prefs)),
		ToolbarRecentActions:    Summary(Latest(prefs)),
		Font:                    prefs.Font,
		FontSize:                prefs.FontSize,
		TabSize:                 prefs.TabSize,
		SidebarVisible:          !panes.SidebarHidden,
		SidebarPreferredVisible: !panes.PreferredHidden,
		SidebarWidth:            panes.Sidebar,
		HistoryHeight:           panes.History,
		GraphLaneSpacing:        historyview.NormalizeGraphLaneSpacing(prefs.GraphLaneSpacing),
		FilesWidth:              panes.Files,
		Theme:                   prefs.Theme,
		Language:                preferences.Language(prefs.Language),
		ListHoverDisabled:       slices.Clone(prefs.ListHoverDisabled),
		DiffMarkerPosition:      preferences.Markers(prefs.DiffMarkerPosition),
		AvatarSource:            avatar.Source,
		AvatarShape:             avatar.Shape,
		DiffColumns:             columns,
		Wrap:                    prefs.Wrap,
		DiffWrap:                prefs.Wrap,
		SourceWrap:              preferences.SourceWraps(prefs.Wrap, prefs.SourceWrap),
		BlameWrap:               prefs.BlameWrap,
		SearchContextWrap:       prefs.SearchContextWrap,
		MarkdownCodeWrap:        prefs.MarkdownCodeWrap,
		CommandOutputWrap:       prefs.CommandOutputWrap,
		ShowWhitespace:          prefs.ShowWhitespace,
		DiffContext:             preferences.DiffContext(prefs.DiffContext),
	}
}

func OpenDraft(s State) (*preferences.Form, string) {
	if !s.Open() {
		return nil, ""
	}
	draft := s.Form()
	return &draft, s.LimitText()
}
