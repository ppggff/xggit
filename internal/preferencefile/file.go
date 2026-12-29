// Package preferencefile preserves the byte format of the shared settings file.
package preferencefile

import (
	"encoding/json"
	"xggit/internal/bookmark"
	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
	"xggit/internal/themeedit"
	"xggit/internal/titlebar"
	"xggit/internal/typeface"
)

// File is the shared disk representation. Feature-specific records are
// supplied as values by the composition root.
type File[Search, Session, Visit, Recents any] struct {
	preferences.Values
	SSHProfiles              map[string]gitread.SSHConfig
	Searches                 map[string][]Search
	OpenSessions             []Session
	ActiveRepo               string
	CustomThemes             map[string]themeedit.Definition
	SidebarHidden            bool
	Sidebar, History, Files  float32
	RecentRepos              []string
	RepositoryBrowserHistory []Visit `json:",omitempty"`
	NavigatorRecent          Recents
	Stars                    map[string][]bookmark.Bookmark
	Recent                   map[string][]bookmark.Bookmark
}

// MarshalJSON preserves the flat settings file, including its key order.
// Paired checkpoints and recovery manifests identify the file by its bytes.
func (p File[Search, Session, Visit, Recents]) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		AutomationEnabled        bool `json:"localCLIEnabled"`
		CLIFeedback              bool `json:"cliFeedback,omitempty"`
		CLIUsageRecording        bool `json:"cliUsageRecording,omitempty"`
		AutomationContentRead    bool
		ActivityMotionDisabled   bool
		ToolbarOrder             []string `json:",omitempty"`
		ToolbarSlots             int
		ToolbarUsage             map[string]titlebar.Use
		SSHProfiles              map[string]gitread.SSHConfig
		GitExecutable            string
		OperationsDisabled       bool
		Diagnostics              *diagnostic.Config
		Searches                 map[string][]Search
		OpenSessions             []Session
		ActiveRepo               string
		Font                     string
		CustomThemes             map[string]themeedit.Definition
		Theme                    string
		SidebarHidden            bool
		HoverModifier            string
		AvatarSource             string `json:",omitempty"`
		AvatarDirectory          string `json:",omitempty"`
		AvatarShape              string `json:",omitempty"`
		Language                 string
		FontSize                 float32
		TabSize                  int
		ShowWhitespace           bool
		DiffMarkerPosition       string
		ListHoverDisabled        []string `json:",omitempty"`
		DiffContext              string
		HashLength               int
		GraphLaneSpacing         int `json:",omitempty"`
		HistoryBatch             int
		AutoHistoryLimit         int
		Wrap                     bool
		SourceWrap               *bool `json:",omitempty"`
		BlameWrap                bool  `json:",omitempty"`
		SearchContextWrap        bool  `json:",omitempty"`
		MarkdownCodeWrap         bool  `json:",omitempty"`
		CommandOutputWrap        bool  `json:",omitempty"`
		Layout                   int
		Sidebar, History, Files  float32
		RecentRepos              []string
		RepositoryBrowserHistory []Visit `json:",omitempty"`
		NavigatorRecent          Recents
		Stars                    map[string][]bookmark.Bookmark
		Recent                   map[string][]bookmark.Bookmark

		AutoUpdateChecksDisabled     bool `json:",omitempty"`
		AutoUpdateCheckIntervalHours int  `json:",omitempty"`
		InterfaceZoom                int  `json:",omitempty"`

		Typefaces typeface.Set `json:",omitempty"`
	}{
		AutomationEnabled:            p.AutomationEnabled,
		CLIFeedback:                  p.CLIFeedback,
		CLIUsageRecording:            p.CLIUsageRecording,
		AutomationContentRead:        p.AutomationContentRead,
		ActivityMotionDisabled:       p.ActivityMotionDisabled,
		ToolbarOrder:                 p.ToolbarOrder,
		ToolbarSlots:                 p.ToolbarSlots,
		ToolbarUsage:                 p.ToolbarUsage,
		SSHProfiles:                  p.SSHProfiles,
		GitExecutable:                p.GitExecutable,
		OperationsDisabled:           p.OperationsDisabled,
		Diagnostics:                  p.Diagnostics,
		Searches:                     p.Searches,
		OpenSessions:                 p.OpenSessions,
		ActiveRepo:                   p.ActiveRepo,
		Font:                         p.Font,
		CustomThemes:                 p.CustomThemes,
		Theme:                        p.Theme,
		SidebarHidden:                p.SidebarHidden,
		HoverModifier:                p.HoverModifier,
		AvatarSource:                 p.AvatarSource,
		AvatarDirectory:              p.AvatarDirectory,
		AvatarShape:                  p.AvatarShape,
		Language:                     p.Language,
		FontSize:                     p.FontSize,
		TabSize:                      p.TabSize,
		ShowWhitespace:               p.ShowWhitespace,
		DiffMarkerPosition:           p.DiffMarkerPosition,
		ListHoverDisabled:            p.ListHoverDisabled,
		DiffContext:                  p.DiffContext,
		HashLength:                   p.HashLength,
		GraphLaneSpacing:             p.GraphLaneSpacing,
		HistoryBatch:                 p.HistoryBatch,
		AutoHistoryLimit:             p.AutoHistoryLimit,
		Wrap:                         p.Wrap,
		SourceWrap:                   p.SourceWrap,
		BlameWrap:                    p.BlameWrap,
		SearchContextWrap:            p.SearchContextWrap,
		MarkdownCodeWrap:             p.MarkdownCodeWrap,
		CommandOutputWrap:            p.CommandOutputWrap,
		Layout:                       p.Layout,
		Sidebar:                      p.Sidebar,
		History:                      p.History,
		Files:                        p.Files,
		RecentRepos:                  p.RecentRepos,
		RepositoryBrowserHistory:     p.RepositoryBrowserHistory,
		NavigatorRecent:              p.NavigatorRecent,
		Stars:                        p.Stars,
		Recent:                       p.Recent,
		AutoUpdateChecksDisabled:     p.AutoUpdateChecksDisabled,
		AutoUpdateCheckIntervalHours: p.AutoUpdateCheckIntervalHours,
		InterfaceZoom:                p.InterfaceZoom,
		Typefaces:                    p.Typefaces,
	})
}

// WithoutLegacySessions drops the settings mirror after the workspace has
// taken ownership. The caller still owns the original in-memory preferences.
func (p File[Search, Session, Visit, Recents]) WithoutLegacySessions() File[Search, Session, Visit, Recents] {
	p.OpenSessions = nil
	p.ActiveRepo = ""
	return p
}

// Encode writes legacy session fields only while the workspace has no
// separate durable session. An update backup always includes that session.
func (p File[Search, Session, Visit, Recents]) Encode(separateWorkspace bool) ([]byte, error) {
	if separateWorkspace {
		p = p.WithoutLegacySessions()
	}
	return json.MarshalIndent(p, "", "  ")
}
