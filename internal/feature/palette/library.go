package palette

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandview"
	"xggit/internal/feature"
)

const LibraryQueryLimit = 2048

type Library struct {
	panelSession, listVersion, detailsVersion, revealSerial uint64
	open                                                    bool
	query, kind, selected, source                           string
	revision                                                uint64
	list, details                                           commandview.Reading
}

type SavedLibrary struct {
	Open                          bool
	Query, Kind, Selected, Source string
	ListY, DetailsY               float32
}

type LibrarySummary struct {
	ListY           float32  `json:"listY"`
	DetailsY        float32  `json:"detailsY"`
	Open            bool     `json:"open"`
	Query           string   `json:"query"`
	Kind            string   `json:"kind"`
	Source          string   `json:"source"`
	Selected        string   `json:"selected"`
	Token           string   `json:"token"`
	Total           int      `json:"total"`
	Matching        []string `json:"matching"`
	SelectedMissing bool     `json:"selectedMissing"`
}

func LibraryKind(kind string) string {
	if slices.Contains([]string{"query", "action", "preset", "composite"}, kind) {
		return kind
	}
	return "all"
}

func LibrarySource(source string) string {
	if slices.Contains([]string{"builtin", "user", "archived"}, source) {
		return source
	}
	return "all"
}

func (p Library) Save() SavedLibrary {
	selected := p.selected
	if selected == "" {
		selected = "ui.state"
	}
	return SavedLibrary{p.open, p.query, LibraryKind(p.kind), selected, LibrarySource(p.source), p.list.Y, p.details.Y}
}

func (p Library) Restore(v SavedLibrary) Library {
	p.open, p.query, p.kind, p.selected, p.source = v.Open, v.Query, LibraryKind(v.Kind), v.Selected, LibrarySource(v.Source)
	if len(p.query) > LibraryQueryLimit {
		p.query = ""
	}
	if p.selected == "" || len(p.selected) > 128 {
		p.selected = "ui.state"
	}
	valid := func(y float32) float32 {
		if math.IsNaN(float64(y)) || math.IsInf(float64(y), 0) || y < 0 {
			return 0
		}
		return y
	}
	p.list.Y, p.details.Y = valid(v.ListY), valid(v.DetailsY)
	p.revealSerial = 0
	p.revision++
	p.panelSession++
	p.listVersion++
	p.detailsVersion++
	return p
}

func (w Window) LibraryToken() string {
	p := &w.Library
	drafts := map[string]string{}
	for id, draft := range w.Book.drafts {
		drafts[id] = w.DraftToken(draft)
	}
	return fmt.Sprintf("library:%s:%s:%d:%d:%d:%s:%s", w.Run, w.Storage, p.panelSession, p.revision, w.Book.revision, cmdkernel.Key(drafts), cmdkernel.Key(struct {
		Open                          bool
		Query, Kind, Selected, Source string
	}{p.open, p.query, LibraryKind(p.kind), p.selected, LibrarySource(p.source)}))
}

func libraryMatches(id, title string, words []string) bool {
	haystack := strings.ToLower(id + " " + title)
	for _, word := range words {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

// The visible list requests titles with the same draft precedence and
// filtering as its state token. A state-only query never builds the title map.
func (w Window) Match(builtins [][4]string, users []feature.CommandSpec, withTitles bool) (LibrarySummary, map[string]string) {
	p := &w.Library
	v := LibrarySummary{ListY: p.list.Y, DetailsY: p.details.Y, Open: p.open, Query: p.query, Kind: LibraryKind(p.kind), Source: LibrarySource(p.source), Selected: p.Save().Selected, Token: w.LibraryToken()}
	// Only user entries and drafts can override an existing ID. Keep the
	// registry in its compact form even when editing a command.
	var overrides map[string]feature.CommandSpec
	if len(users) != 0 || len(w.Book.drafts) != 0 {
		overrides = w.CommandsByID(users)
	}
	capacity := len(overrides)
	if v.Source != "user" && v.Source != "archived" {
		capacity += len(builtins)
	}
	v.Matching = make([]string, 0, capacity)
	var titles map[string]string
	if withTitles {
		titles = make(map[string]string, capacity)
	}
	words := strings.Fields(strings.ToLower(p.query))
	add := func(id, title, kind, origin string, archived bool) {
		v.Total++
		if (v.Source == "archived") != archived || v.Source == "builtin" && origin != "builtin" || v.Source == "user" && origin == "builtin" {
			return
		}
		if v.Kind != "all" && v.Kind != kind {
			return
		}
		if len(words) == 0 || libraryMatches(id, title+" "+w.Text(title), words) {
			v.Matching = append(v.Matching, id)
			if withTitles {
				titles[id] = title
			}
		}
	}
	for _, b := range builtins {
		if _, shadowed := overrides[b[0]]; !shadowed {
			add(b[0], b[1], b[2], "builtin", false)
		}
	}
	for id, spec := range overrides {
		e := w.Book.entry(id)
		add(id, spec.Title, spec.Definition.Kind, spec.Definition.Origin, e != nil && e.Record != nil && e.Record.Archived)
	}
	sort.Strings(v.Matching)
	v.SelectedMissing = !w.Knows(v.Selected)
	return v, titles
}

func libraryAux(v SavedLibrary) *feature.PanelSummary {
	return &feature.PanelSummary{Panel: "command-library", Visible: v.Open, Key: cmdkernel.Key(struct{ Query, Kind, Source string }{v.Query, v.Kind, v.Source}), Category: v.Kind, Selected: v.Selected}
}

func (l Library) Open() bool                                { return l.open }
func (l Library) Query() string                             { return l.query }
func (l Library) Kind() string                              { return l.kind }
func (l Library) Source() string                            { return l.source }
func (l Library) Selected() string                          { return l.selected }
func (l Library) Session() uint64                           { return l.panelSession }
func (l Library) ListVersion() uint64                       { return l.listVersion }
func (l Library) DetailsVersion() uint64                    { return l.detailsVersion }
func (l Library) RevealSerial() uint64                      { return l.revealSerial }
func (l Library) List() commandview.Reading                 { return l.list }
func (l Library) Details() commandview.Reading              { return l.details }
func (l Library) WithList(v commandview.Reading) Library    { l.list = v; return l }
func (l Library) WithDetails(v commandview.Reading) Library { l.details = v; return l }
func (l Library) WithVisibility(open bool, session uint64) Library {
	l.open, l.panelSession = open, session
	return l
}

func KindLabel(kind string) string {
	if kind == "query" {
		return "查询"
	}
	if kind == "action" {
		return "动作"
	}
	if kind == "preset" {
		return "预设"
	}
	if kind == "composite" {
		return "组合"
	}
	return "全部"
}
