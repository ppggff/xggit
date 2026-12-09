package app

import "xggit/internal/stdreader"

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/diffreading"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const (
	diffMarkerFixed  = "fixed"
	diffMarkerNative = "native"
)

func normalizedDiffMarkerPosition(value string) string {
	if value == diffMarkerNative {
		return diffMarkerNative
	}
	return diffMarkerFixed
}

var diffContextChoices = diffreading.Contexts()

func validDiffContext(value string) string {
	for _, v := range diffContextChoices {
		if v == value {
			return v
		}
	}
	return ""
}
func defaultDiffContext(value string) string {
	if validDiffContext(value) == "" {
		return "3"
	}
	return value
}
func (a *App) pageDiffContext(p *page) string {
	if p.fullContext {
		return "full"
	}
	if p.diffContext != "" {
		return defaultDiffContext(p.diffContext)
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
	if p.repo == nil || p.scope != "" || !fixedFileRevision(p.comparison.Old) || !fixedFileRevision(p.comparison.New) || p.currentPath == "" {
		return nil
	}
	old, next := p.file.OldPath, p.currentPath
	if old == "" {
		old = next
	}
	if strings.HasPrefix(p.file.Status, "A") || p.comparison.Old == p.repo.EmptyTree {
		old = ""
	}
	if strings.HasPrefix(p.file.Status, "D") {
		next = ""
	}
	return []UIDiffSource{{Side: "old", Revision: p.comparison.Old, Path: old}, {Side: "new", Revision: p.comparison.New, Path: next}}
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
	reading := p.fileBodyReadingValue().Diff
	derived, err := p.body.DiffView(p.fileBodyReadingValue(), a.fileBodyDiffOptions(p))
	if err != nil {
		return nil
	}
	state := &UIDiffState{ProjectionToken: a.diffReadingToken(p), CurrentHunk: derived.Current + 1, InsideHunk: derived.Inside, Context: a.pageDiffContext(p), Expanded: reading.ExpandUnchanged, ExpansionLines: 20, Revealed: reading.Revealed, Regions: derived.Regions, HunkHeaders: derived.Headers}
	state.Sources = p.diffSources()
	for _, marker := range filebodyview.Markers(p.bodyDocumentValuePatch()) {
		side := "new"
		if marker.Old {
			side = "old"
		}
		state.NoNewline = append(state.NoNewline, UIDiffEOF{Side: side, Line: marker.Line + 1})
	}
	if p.diffHeaders != nil {
		for _, h := range derived.Visible {
			state.VisibleHunks = append(state.VisibleHunks, UIDiffHunk{h, p.diffHeaders.header(h), true})
		}
	}
	return state
}

// Validate the independently read compact metadata against the full patch.
// In particular, a worktree edit between Git calls must not mislabel content.
func samePatchChanges(a, b editor.FilePatch) bool {
	changes := func(p editor.FilePatch) []string {
		var out []string
		for _, h := range p.Hunks {
			old, next := h.OldStart, h.NewStart
			if h.OldLines == 0 {
				old++
			}
			if h.NewLines == 0 {
				next++
			}
			for _, line := range h.Lines {
				if len(line) == 0 || line[0] == '\\' {
					continue
				}
				switch line[0] {
				case '-':
					out = append(out, fmt.Sprintf("%d:%d:%s", old, next, line))
					old++
				case '+':
					out = append(out, fmt.Sprintf("%d:%d:%s", old, next, line))
					next++
				default:
					old++
					next++
				}
			}
		}
		return out
	}
	return a.OldName == b.OldName && a.NewName == b.NewName && a.Binary == b.Binary && slices.Equal(changes(a), changes(b))
}

func (p *page) bodyDocumentValuePatch() editor.FilePatch {
	patch, _ := p.bodyDocumentValue().Patch()
	return patch
}
