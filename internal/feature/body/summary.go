package body

import (
	"fmt"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/feature"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/stdreader"
)

// No buffer text is returned. Positions are one-based; columnByte counts UTF-8
// bytes, matching MyGo Pos. Goto input columns count characters instead.
type UIContentPosition struct {
	Line       int `json:"line"`
	ColumnByte int `json:"columnByte"`
}
type UIContentGoTo struct {
	Open   bool               `json:"open"`
	Draft  string             `json:"draft"`
	Valid  bool               `json:"valid"`
	Target *UIContentPosition `json:"target,omitempty"`
}
type UIContentSide struct {
	Target     string             `json:"target"`
	Active     bool               `json:"active"`
	LineCount  int                `json:"lineCount"`
	Cursor     UIContentPosition  `json:"cursor"`
	Selections []editor.Selection `json:"selections"`
	FindScope  []editor.Selection `json:"findScope"`
	Find       feature.Find       `json:"find"`
	GoTo       UIContentGoTo      `json:"goto"`
}
type UIContentState struct {
	Sides []UIContentSide `json:"sides"`
}

func (s State) Content(preview, layout int, reading filebodyview.Reading) *UIContentState {
	targets := []string{"source"}
	active := "source"
	if preview == 0 {
		targets = []string{"new"}
		active = "new"
		if layout == 0 {
			targets = []string{"old", "new"}
			if reading.Diff.OldActive {
				active = "old"
			}
		}
	}
	v := &UIContentState{Sides: make([]UIContentSide, 0, len(targets))}
	for _, target := range targets {
		view, err := s.model.ReaderView(target, reading)
		if err != nil {
			continue
		}
		r, pos := view.Reading, view.Cursor
		side := UIContentSide{Target: target, Active: target == active, LineCount: view.LineCount, Cursor: UIContentPosition{pos.Line + 1, pos.Col + 1}, Selections: r.Selections, FindScope: r.FindScope, Find: feature.Find{Open: r.FindOpen, Query: r.Find, CaseSensitive: r.CaseSensitive, WholeWord: r.WholeWord, Regexp: r.Regex, InSelection: r.InSelection, Current: -1}, GoTo: UIContentGoTo{Open: r.GoToOpen, Draft: r.GoToText}}
		if r.FindOpen {
			side.Find.Matches, side.Find.Current, side.Find.Error = view.Matches, view.Current, view.FindError
		}
		if pos, ok := view.GoTo, view.HasGoTo; ok {
			side.GoTo.Valid = true
			side.GoTo.Target = &UIContentPosition{pos.Line + 1, pos.Col + 1}
		}
		v.Sides = append(v.Sides, side)
	}
	return v
}

type UIMarkdownHeading struct {
	Position int    `json:"position"`
	Level    int    `json:"level"`
	Title    string `json:"title"`
}
type UIMarkdownDiagram struct {
	Mode  string `json:"mode"`
	Index int    `json:"index"`
	Bytes int    `json:"bytes"`
	Key   string `json:"key"`
}
type UIMarkdownCodeBlock struct {
	Index    int    `json:"index"`
	Bytes    int    `json:"bytes"`
	Key      string `json:"key"`
	Language string `json:"language"`
	Open     bool   `json:"open"`
}
type UIMarkdownState struct {
	CodeBlocks        []UIMarkdownCodeBlock `json:"codeBlocks"`
	CodeBlockCount    int                   `json:"codeBlockCount"`
	CodeBlocksOmitted int                   `json:"codeBlocksOmitted"`
	Diagrams          []UIMarkdownDiagram   `json:"diagrams"`
	DiagramCount      int                   `json:"diagramCount"`
	DiagramsOmitted   int                   `json:"diagramsOmitted"`
	Open              bool                  `json:"open"`
	Filter            string                `json:"filter"`
	Count             int                   `json:"headingCount"`
	Omitted           int                   `json:"omitted"`
	PendingTarget     int                   `json:"pendingTarget"`
	Headings          []UIMarkdownHeading   `json:"headings"`
}

func (s State) Markdown() *UIMarkdownState {
	if s.outline == nil {
		return nil
	}
	v := &UIMarkdownState{Open: s.outline.Open(), Filter: s.outline.Filter(), Count: len(s.outline.source.Headings), PendingTarget: s.outline.Target(), Headings: []UIMarkdownHeading{}}
	for _, h := range s.outline.source.Headings[:min(128, len(s.outline.source.Headings))] {
		r := []rune(h.Title)
		if len(r) > 256 {
			r = r[:256]
		}
		v.Headings = append(v.Headings, UIMarkdownHeading{h.Start, h.Level, string(r)})
	}
	v.CodeBlockCount = len(s.outline.source.Blocks)
	v.CodeBlocks = []UIMarkdownCodeBlock{}
	for _, b := range s.outline.source.Blocks[:min(128, len(s.outline.source.Blocks))] {
		v.CodeBlocks = append(v.CodeBlocks, UIMarkdownCodeBlock{b.Index, b.Bytes, b.Key, b.Language, b.Open})
	}
	v.CodeBlocksOmitted = v.CodeBlockCount - len(v.CodeBlocks)
	v.DiagramCount = len(s.outline.source.Diagrams)
	v.Diagrams = []UIMarkdownDiagram{}
	for _, d := range s.outline.source.Diagrams[:min(128, len(s.outline.source.Diagrams))] {
		v.Diagrams = append(v.Diagrams, UIMarkdownDiagram{Mode: s.Diagram(d.Index, d.Key), Index: d.Index, Bytes: d.Bytes, Key: d.Key})
	}
	v.DiagramsOmitted = v.DiagramCount - len(v.Diagrams)
	v.Omitted = v.Count - len(v.Headings)
	return v
}

type UIDiffHunk struct {
	Range        stdreader.DiffHunkRange `json:"range"`
	Header       string                  `json:"header"`
	SectionReady bool                    `json:"sectionReady"` // compatibility: always true; no background lookup
}
type UIDiffEOF struct {
	Side string `json:"side"`
	Line int    `json:"line"` // display-buffer line, from 1; full patches use source coordinates
}
type UIDiffSource struct {
	Side     string `json:"side"`
	Revision string `json:"revision"`
	Path     string `json:"path,omitempty"`
}

type UIDiffState struct {
	ProjectionToken string                 `json:"projectionToken"`
	CurrentHunk     int                    `json:"currentHunk"`
	InsideHunk      bool                   `json:"insideHunk"`
	NoNewline       []UIDiffEOF            `json:"noNewline,omitempty"`
	Fallback        string                 `json:"fallback,omitempty"`
	VisibleHunks    []UIDiffHunk           `json:"visibleHunks,omitempty"`
	HeaderLoading   bool                   `json:"headerLoading"`         // compatibility: always false
	HeaderError     string                 `json:"headerError,omitempty"` // compatibility: always empty
	Context         string                 `json:"context"`
	Expanded        bool                   `json:"expanded"`
	ExpansionLines  int                    `json:"expansionLines"`
	Revealed        [][2]int               `json:"revealed"`
	Regions         []stdreader.DiffRegion `json:"regions"`
	HunkHeaders     []string               `json:"hunkHeaders"`
	Sources         []UIDiffSource         `json:"sources,omitempty"`
}

func (s State) DiffReport(pose filebodyview.Reading, options filereading.DiffOptions, token, context string, sources []UIDiffSource) *UIDiffState {
	reading := pose.Diff
	derived, err := s.model.DiffView(pose, options)
	if err != nil {
		return nil
	}
	state := &UIDiffState{ProjectionToken: token, CurrentHunk: derived.Current + 1, InsideHunk: derived.Inside, Context: context, Expanded: reading.ExpandUnchanged, ExpansionLines: 20, Revealed: reading.Revealed, Regions: derived.Regions, HunkHeaders: derived.Headers}
	state.Sources = sources
	for _, marker := range s.model.Document().EOFMarkers() {
		side := "new"
		if marker.Old {
			side = "old"
		}
		state.NoNewline = append(state.NoNewline, UIDiffEOF{Side: side, Line: marker.Line + 1})
	}
	if s.headers != nil {
		for _, h := range derived.Visible {
			state.VisibleHunks = append(state.VisibleHunks, UIDiffHunk{h, s.headers.Header(h), true})
		}
	}
	return state
}

type UIReaderState struct {
	Scope     string            `json:"scope"`
	Source    string            `json:"source"`
	Side      string            `json:"side"`
	Token     string            `json:"token"`
	LineCount int               `json:"lineCount"`
	Cursor    UIContentPosition `json:"cursor"`
	Find      feature.Find      `json:"find"`
	GoTo      UIContentGoTo     `json:"goto"`
}

func (m Reader) Report() (UIReaderState, error) {
	var view filereading.View
	if m.File != nil {
		var err error
		view, err = m.File.ReaderView(m.Address.Target, m.Pose)
		if err != nil {
			return UIReaderState{}, err
		}
	} else if m.Text != nil {
		value := m.Text.View(m.Reading)
		view = filereading.View{Reading: value.Reading, Cursor: value.Cursor, GoTo: value.GoTo, HasGoTo: value.HasGoTo, LineCount: value.LineCount, Matches: value.Matches, Current: value.Current, FindError: value.FindError}
	} else {
		return UIReaderState{}, fmt.Errorf("阅读状态缺少必要正文合同")
	}

	r, pos := view.Reading, view.Cursor
	v := UIReaderState{Scope: m.Address.Scope, Source: m.Address.Source, Side: m.Address.Target, Token: m.Identity, LineCount: view.LineCount, Cursor: UIContentPosition{pos.Line + 1, pos.Col + 1}, Find: feature.Find{Open: r.FindOpen, Query: r.Find, CaseSensitive: r.CaseSensitive, WholeWord: r.WholeWord, Regexp: r.Regex, InSelection: r.InSelection, Current: view.Current, Matches: view.Matches, Error: view.FindError}, GoTo: UIContentGoTo{Open: r.GoToOpen, Draft: r.GoToText}}
	if target := view.GoTo; view.HasGoTo {
		v.GoTo.Valid = true
		v.GoTo.Target = &UIContentPosition{target.Line + 1, target.Col + 1}
	}
	return v, nil
}
