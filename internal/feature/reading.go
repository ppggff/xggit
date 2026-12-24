package feature

import "xggit/internal/cmdkernel"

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
