package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/diffreading"
	"xggit/internal/filereading"
	"xggit/internal/historyread"
	"xggit/internal/preferences"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
)

func validDiffContext(value string) string {
	if slices.Contains(preferences.DiffContexts, value) {
		return value
	}
	return ""
}
func (a *App) pageDiffContext(p *page) string {
	if p.fullContext {
		return "full"
	}
	if p.diffContext != "" {
		return preferences.DiffContext(p.diffContext)
	}
	return a.effectiveReadingOptions(p).Context
}
func diffContextLabel(c *ui.Context, value string) string {
	if value == "full" {
		return tr(c, "全文")
	}
	return fmt.Sprintf(tr(c, "%s 行"), value)
}
func (a *App) fileBodyDiffOptions(p *page) filereading.DiffOptions {
	n, _ := strconv.Atoi(a.pageDiffContext(p))
	if n == 0 {
		n = -1
	}
	return filereading.DiffOptions{Layout: a.effectiveReadingOptions(p).Layout, ContextLines: n, ExpansionLines: diffreading.ExpansionLines, Dynamic: p.bodyDocumentValue().Values().FullPatch}
}
func (a *App) configurePageDiff(p *page) {
	if p == nil {
		return
	}
	if p.body != nil {
		reading := p.body.Reading()
		reading.Diff.ExpandUnchanged = a.pageDiffContext(p) == "full"
		p.body.Install(reading)
	}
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

func (p *page) diffSources() []UIDiffSource {
	if p.repo == nil || p.Scope != "" || !historyread.FixedRevision(p.Comparison.Old) || !historyread.FixedRevision(p.Comparison.New) || p.currentPath == "" {
		return nil
	}
	_, old := automationDiffSource(p, true)
	_, next := automationDiffSource(p, false)
	if strings.HasPrefix(p.file.Status, "A") || p.Comparison.Old == p.repo.EmptyTree {
		old = ""
	}
	if strings.HasPrefix(p.file.Status, "D") {
		next = ""
	}
	return []UIDiffSource{{Side: "old", Revision: p.Comparison.Old, Path: old}, {Side: "new", Revision: p.Comparison.New, Path: next}}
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

func (a *App) diffUIState(p *page) *UIDiffState {
	if detailTargetPending(p) || !p.hasDiff() {
		return nil
	}
	pose := p.fileBodyReadingValue()
	reading := pose.Diff
	derived, err := p.body.DiffView(pose, a.fileBodyDiffOptions(p))
	if err != nil {
		return nil
	}
	state := &UIDiffState{ProjectionToken: a.diffReadingToken(p), CurrentHunk: derived.Current + 1, InsideHunk: derived.Inside, Context: a.pageDiffContext(p), Expanded: reading.ExpandUnchanged, ExpansionLines: 20, Revealed: reading.Revealed, Regions: derived.Regions, HunkHeaders: derived.Headers}
	state.Sources = p.diffSources()
	for _, marker := range p.bodyDocumentValue().EOFMarkers() {
		side := "new"
		if marker.Old {
			side = "old"
		}
		state.NoNewline = append(state.NoNewline, UIDiffEOF{Side: side, Line: marker.Line + 1})
	}
	if p.diffHeaders != nil {
		for _, h := range derived.Visible {
			state.VisibleHunks = append(state.VisibleHunks, UIDiffHunk{h, p.diffHeaders.Header(h), true})
		}
	}
	return state
}
