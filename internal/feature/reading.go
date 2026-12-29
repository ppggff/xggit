package feature

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// PresentationSummary is how a page and its panels are laid out and read,
// without the text they show. A focus or a heading in it is one that was asked
// for; the window may not have got there yet.
type PresentationSummary struct {
	Serial         uint64  `json:"requestSerial,omitempty"`
	OnlyFile       bool    `json:"onlyFile"`
	Follow         bool    `json:"follow"`
	Regexp         bool    `json:"regexp"`
	Kind           string  `json:"kind"`
	Field          string  `json:"field,omitempty"`
	Value          string  `json:"value,omitempty"`
	Path           string  `json:"path,omitempty"`
	Revision       string  `json:"revision,omitempty"`
	TextKey        string  `json:"textKey,omitempty"`
	Bytes          int     `json:"bytes,omitempty"`
	Visible        bool    `json:"visible"`
	DetailsVisible bool    `json:"detailsVisible"`
	FilesVisible   bool    `json:"filesVisible"`
	Focused        bool    `json:"focused"`
	Wrap           bool    `json:"wrap"`
	SourceWrap     bool    `json:"sourceWrap"`
	Whitespace     bool    `json:"whitespace"`
	Columns        int     `json:"columns,omitempty"`
	TabWidth       int     `json:"tabWidth,omitempty"`
	ImageFit       bool    `json:"imageFit,omitempty"`
	Zoom           float32 `json:"zoom,omitempty"`
	HeadingCount   int     `json:"headingCount,omitempty"`
	Target         int     `json:"target"`
	Size           float32 `json:"size,omitempty"`

	ComparisonHistory bool `json:"comparisonHistory,omitempty"`
	ComparisonCommon  bool `json:"comparisonCommon,omitempty"`
	ComparisonFile    bool `json:"comparisonFile,omitempty"`
}

var PresentationFact = cmdkernel.NewFact[PresentationSummary](290, "presentation")

// LifecycleSummary is how far opening, reading or arranging a page has come,
// and which one.
type LifecycleSummary struct {
	Operation  string `json:"operation"`
	Phase      string `json:"phase"`
	Location   string `json:"location,omitempty"`
	SourceID   string `json:"sourceId,omitempty"`
	Repository string `json:"repository,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	PageID     string `json:"pageId,omitempty"`
	PageKind   string `json:"pageKind,omitempty"`
	Head       string `json:"head,omitempty"`
	Revision   string `json:"revision,omitempty"`
	Path       string `json:"path,omitempty"`
	References int    `json:"referenceCount"`
	Worktrees  int    `json:"worktreeCount"`
	Stashes    int    `json:"stashCount"`
}

var LifecycleFact = cmdkernel.NewFact[LifecycleSummary](350, "lifecycle")

// SelectionSummary names the row a page has selected among those it lists. A
// list that can select several names them all by their key.
type SelectionSummary struct {
	Kind          string `json:"kind"`
	Revision      string `json:"revision,omitempty"`
	Path          string `json:"path,omitempty"`
	Line          int    `json:"line"`
	Commit        string `json:"commit,omitempty"`
	Index         int    `json:"index"`
	Count         int    `json:"count"`
	SelectedCount int    `json:"selectedCount"`
	SelectionKey  string `json:"selectionKey,omitempty"`
}

var SelectionFact = cmdkernel.NewFact[SelectionSummary](300, "resultSelection")

// ReadingStart is what a command begins with that changes only how a page is
// read. The facts say what it asks for.
func ReadingStart(command, location string, guard cmdkernel.Guard, facts ...cmdkernel.FactValue) Start {
	asked := RequestedReading(command, location)
	return Start{Guard: guard, Target: cmdkernel.Target{Owner: guard.Owner, Facts: append(cmdkernel.Facts{LifecycleFact.Of(&asked)}, facts...)}}
}

// ConfigurationSummary is what a page compares and in which order it lists
// commits. Parent counts from one.
type ConfigurationSummary struct {
	Comparison gitread.Comparison `json:"comparison"`
	Scope      string             `json:"scope,omitempty"`
	Part       int                `json:"stashPart"`
	Parent     int                `json:"parent"`
	Order      string             `json:"order,omitempty"`
}

var ConfigurationFact = cmdkernel.NewFact[ConfigurationSummary](330, "configuration")

// PageReader is an intent after which the application reads its page anew. What
// the results still belong to depends on each read, so the application says it.
type PageReader interface{ ReadsPage() }

// RequestedReading is the original operation, before a nested read can
// change either the command route or the published location.
func RequestedReading(command, location string) LifecycleSummary {
	return LifecycleSummary{Operation: command, Phase: "requested", Location: location}
}
