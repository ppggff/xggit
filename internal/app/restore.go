package app

// Cross-feature coordination. Saved pages retain the original field order.

import (
	"xggit/internal/feature/blame"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

type savedBlameLine = blame.SavedSelection
type savedSearch = search.SavedQuery
type savedComparison = compare.Saved

type savedPage struct {
	savedBlameLine
	savedSearch
	savedComparison
	// The live observer may retain scroll while replacing a visible body. Never serialized.
	liveViewport     bool
	Collaboration    collaborationView                        `json:",omitzero"`
	RelatedOrigin    string                                   `json:",omitempty"`
	RequestedQuery   *QueryFailure                            `json:",omitempty"`
	AppliedFilter    *filterState                             `json:",omitempty"`
	ReadingOptions   *workspacesnapshot.AppPageReadingOptions `json:",omitempty"`
	Sidebar          *savedSidebar                            `json:",omitempty"`
	ReferenceMode    string                                   `json:",omitempty"`
	Included, Hidden map[string]bool                          `json:",omitzero"`

	FailedQuery                               *QueryFailure `json:",omitempty"`
	DetailFocus                               bool
	LoadedCount                               int
	Inputs                                    *pageInputs  `json:",omitempty"`
	Reading                                   *pageReading `json:",omitempty"`
	PageID                                    string       `json:",omitempty"`
	ArtifactKind                              string
	SearchRegexp                              bool
	DiffContext                               string
	Notice                                    string
	SearchKind, SearchText                    string
	Selected, OpenDirs                        []string
	TopCommit                                 string
	Path, Title                               string
	Kind                                      pagekind.Kind
	Query                                     gitread.Query
	Commit                                    string
	Comparison                                gitread.Comparison
	CurrentPath, SourceRev, Scope, FileFilter string
	Mode, Preview, Side, Parent, StashPart    int
	OnlyFile, FullContext, InfoOpen           bool
	workspacesnapshot.AppFilesLayout
	SinglePath string `json:",omitempty"`
	workspacesnapshot.AppFilesOrder
	FilesHidden, DetailsHidden, TreeCollapsed bool
	Folds                                     map[string]bool

	OtherFilesMode *workspacesnapshot.AppFilesModeReading `json:",omitempty"`
}

func capturePage(p *page) savedPage {
	if v, ok := coveredPage(p); ok {
		return v
	}
	var out savedPage
	checkpoints.page.Capture(p, &out)
	return out
}
func applyPageInputs(p *page, v savedPage) { checkpoints.page.Install(p, &v) }
