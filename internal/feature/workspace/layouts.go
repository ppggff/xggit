package workspace

import (
	"maps"
	"slices"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

// A layout belongs to a page kind in the application workspace. A page only
// supplies the kind and command target. Its selection and viewport stay local.
type TabLayout struct {
	Primary, Files       ui.TableLayout `json:",omitzero"`
	DiffSplit, PaneSplit float32        `json:",omitempty"`
	CommitInfoHeight     float32        `json:",omitempty"`
	revision             uint64
}

func (v TabLayout) Revision() uint64                   { return v.revision }
func (v TabLayout) After(previous TabLayout) TabLayout { v.revision = previous.revision + 1; return v }
func ColumnsEmpty(layout ui.TableLayout) bool {
	return len(layout.Order) == 0 && len(layout.Widths) == 0
}
func (v TabLayout) Empty() bool {
	return ColumnsEmpty(v.Primary) && ColumnsEmpty(v.Files) && v.DiffSplit == 0 && v.PaneSplit == 0 && v.CommitInfoHeight == 0
}
func SupportsLayout(kind pagekind.Kind) bool {
	t := kind.Traits()
	return t.Reading || t.List != pagekind.NoList || t.HasPaneSplit()
}

// Each feature still interprets its own current and legacy column IDs.
type LayoutRules struct {
	History, Search, Blame, Files func(tablecolumns.Columns, int) tablecolumns.Columns
}
type LegacyLayout struct {
	Kind      pagekind.Kind
	TodoSplit float32
	Columns   LegacyColumns
}

func (r LayoutRules) Normalize(kind pagekind.Kind, saved TabLayout, primaryVersion, filesVersion int) TabLayout {
	var layout TabLayout
	t := kind.Traits()
	if t.Reading {
		layout.Files = ui.TableLayout(r.Files(tablecolumns.Columns(saved.Files), filesVersion))
		if saved.CommitInfoHeight >= 100 && saved.CommitInfoHeight <= 10000 {
			layout.CommitInfoHeight = saved.CommitInfoHeight
		}
		if saved.DiffSplit > 0 && saved.DiffSplit < 100 {
			layout.DiffSplit = saved.DiffSplit
		}
	}
	if t.HasPaneSplit() && saved.PaneSplit >= t.SplitMin && saved.PaneSplit <= t.SplitMax {
		layout.PaneSplit = saved.PaneSplit
	}
	switch t.List {
	case pagekind.Commits:
		layout.Primary = ui.TableLayout(r.History(tablecolumns.Columns(saved.Primary), primaryVersion))
	case pagekind.Matches:
		layout.Primary = ui.TableLayout(r.Search(tablecolumns.Columns(saved.Primary), primaryVersion))
	case pagekind.Lines:
		layout.Primary = ui.TableLayout(r.Blame(tablecolumns.Columns(saved.Primary), primaryVersion))
	}
	if ColumnsEmpty(layout.Primary) {
		layout.Primary = ui.TableLayout{}
	}
	if ColumnsEmpty(layout.Files) {
		layout.Files = ui.TableLayout{}
	}
	return layout
}

func (r LayoutRules) Merge(out map[pagekind.Kind]TabLayout, p LegacyLayout) {
	reading, layout := p.Columns, TabLayout{}
	var primaryVersion, filesVersion int
	layout.Files, filesVersion = reading.FilesColumns, reading.FilesColumnVersion
	layout.DiffSplit = reading.DiffSplitPercent
	switch p.Kind.Traits().List {
	case pagekind.Matches:
		layout.Primary, primaryVersion = reading.MatchesColumns, reading.MatchesColumnVersion
		if reading.SearchSplit != 60 {
			layout.PaneSplit = reading.SearchSplit
		}
	case pagekind.Lines:
		layout.Primary, primaryVersion = reading.BlameColumns, reading.BlameColumnVersion
	default:
		layout.Primary, primaryVersion = reading.Columns, reading.HistoryColumnVersion
	}
	if p.Kind == pagekind.Todo {
		layout.PaneSplit = p.TodoSplit
	}
	layout = r.Normalize(p.Kind, layout, primaryVersion, filesVersion)
	current := out[p.Kind]
	if ColumnsEmpty(current.Primary) {
		current.Primary = layout.Primary
	}
	if ColumnsEmpty(current.Files) {
		current.Files = layout.Files
	}
	if current.DiffSplit == 0 {
		current.DiffSplit = layout.DiffSplit
	}
	if current.PaneSplit == 0 {
		current.PaneSplit = layout.PaneSplit
	}
	if !current.Empty() {
		out[p.Kind] = current
	}
}

// Only detached page values participate. A copied session keeps the original
// live pages and their reading reports untouched.
type LayoutPage[P any] interface {
	LegacyLayout() LegacyLayout
	WithoutLayout() P
}
type LayoutSession[S, P any] interface {
	Location() string
	Source() string
	LayoutEntry() string
	LayoutPages() (int, []P, []P)
	WithLayoutPages([]P, []P) S
}

// RestoreLayouts gives the active tab in the active repository first
// choice, then open repositories in saved order and finally closed sources.
func RestoreLayouts[S LayoutSession[S, P], P LayoutPage[P]](r LayoutRules, saved map[pagekind.Kind]TabLayout, active string, sessions []S, closed map[string]S) map[pagekind.Kind]TabLayout {
	out := make(map[pagekind.Kind]TabLayout)
	if saved != nil {
		for k, v := range saved {
			if v = r.Normalize(k, v, 1, 1); !v.Empty() {
				out[k] = v
			}
		}
		return out
	}
	for _, s := range sessions {
		if active == s.Location() || active != "" && (active == s.Source() || active == s.LayoutEntry()) {
			importSession(r, out, s)
			break
		}
	}
	for _, s := range sessions {
		importSession(r, out, s)
	}
	for _, k := range slices.Sorted(maps.Keys(closed)) {
		importSession(r, out, closed[k])
	}
	return out
}
func importSession[S LayoutSession[S, P], P LayoutPage[P]](r LayoutRules, out map[pagekind.Kind]TabLayout, s S) {
	i, pages, work := s.LayoutPages()
	if i >= 0 && i < len(pages) {
		r.Merge(out, pages[i].LegacyLayout())
	}
	for _, p := range pages {
		r.Merge(out, p.LegacyLayout())
	}
	for _, p := range work {
		r.Merge(out, p.LegacyLayout())
	}
}

// StripLayouts acts only on the captured session slice. The closed map
// and all page slices can still be shared with undo or a pending read.
func StripLayouts[S LayoutSession[S, P], P LayoutPage[P]](open []S, closed map[string]S) map[string]S {
	for i, s := range open {
		open[i] = withoutLayouts(s)
	}
	closed = maps.Clone(closed)
	for k, s := range closed {
		closed[k] = withoutLayouts(s)
	}
	return closed
}
func withoutLayouts[S LayoutSession[S, P], P LayoutPage[P]](s S) S {
	_, pages, work := s.LayoutPages()
	return s.WithLayoutPages(stripPages(pages), stripPages(work))
}
func stripPages[P LayoutPage[P]](pages []P) []P {
	pages = slices.Clone(pages)
	for i := range pages {
		pages[i] = pages[i].WithoutLayout()
	}
	return pages
}
