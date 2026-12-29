package app

// Cross-feature coordination. Application records mirror the existing flat workspace schema.
// Only the registered adapters convert them to wire values.

import (
	"xggit/internal/feature/activity"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/files"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/search"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/tag"
	"xggit/internal/feature/theme"
	"xggit/internal/feature/updates"
	"xggit/internal/feature/versions"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui"
)

type savedFileInput = files.SavedInput
type savedInfoPosition = detail.SavedPosition
type savedTheme = theme.SavedPanel
type pageInputs struct {
	EditingTerm                    string                        `json:",omitempty"`
	Find                           workspacesnapshot.AppListFind `json:",omitzero"`
	ComparisonFind                 workspacesnapshot.AppListFind `json:",omitzero"`
	Text, Kind, Path, Since, Until string
	savedFileInput
	Regexp, Follow     bool
	Filters            []gitread.HistoryFilter
	FilterDraft        gitread.HistoryFilter
	FiltersOpen        bool
	ConditionsHidden   bool `json:",omitempty"`
	CompareA, CompareB string
	savedSearchPanel
}
type savedTag = tag.Saved
type savedBlame = blame.Saved
type savedMatches = search.Saved
type savedSearchPanel = search.SavedPanel
type pageReading struct {
	SourceDigest     string  `json:",omitempty"`
	DiffDigest       string  `json:",omitempty"`
	PendingReveal    string  `json:",omitempty"`
	DiffSplitPercent float32 `json:",omitempty"`
	savedTag
	savedBlame
	savedMatches
	MatchesColumnVersion int    `json:",omitempty"`
	BlameColumnVersion   int    `json:",omitempty"`
	FilesColumnVersion   int    `json:",omitempty"`
	FilesAnchor          string `json:",omitempty"`
	HistoryColumnVersion int    `json:",omitempty"`
	ImageX, ImageY       float32
	savedInfoPosition
	ConditionX, ConditionY                     float32
	History, Files                             stdwidgets.ListPosition
	Columns                                    ui.TableLayout `json:",omitzero"`
	FilesColumns, BlameColumns, MatchesColumns ui.TableLayout `json:",omitzero"`
	GraphX                                     float32
	HistoryCursor                              string `json:",omitempty"`
	Code                                       *stdreader.ReadingState
	Diff                                       *stdreader.DiffReadingState
	MarkdownX, MarkdownY                       float32
	TOCOpen                                    bool
	TOCFilter                                  string
	DiagramModes                               map[string]string `json:",omitempty"`
	SearchSplit                                float32           `json:",omitempty"`
	Zoom                                       float32
	ImageFit                                   bool `json:",omitempty"`
}
type inputPosition = workspace.InputPosition
type savedNavigator = navigator.SavedPanel
type savedUpdates = updates.SavedPanel
type savedPanels struct {
	CommandDefinitions savedDefinitionDrafts `json:",omitempty"`
	CommandSequences   []UISequenceRun       `json:",omitempty"`
	CommandLibrary     savedCommandLibrary   `json:",omitempty"`
	activity.SavedPanel
	VersionFiles versions.Saved
	catalog.SavedCatalog
	savedTheme
	connections.SavedWindow
	Commands savedCommandPanel
	logs.Saved
	operations.SavedHistory
	settings.SavedSettings

	savedUpdates
	MessageX, MessageY float32
	savedNavigator
	Message       bool
	MessageCommit gitread.Commit
}
type workspaceState struct {
	TabLayouts     map[pagekind.Kind]tabLayout `json:",omitzero"`
	Notifications  []notificationRecord        `json:",omitempty"`
	SourceReadings map[string]savedSession     `json:",omitempty"`
	Version        int
	Sessions       []savedSession
	ActiveRepo     string
	Panels         savedPanels
	Inputs         map[string]inputPosition
	Focus          string
	ResumeToken    string
}
