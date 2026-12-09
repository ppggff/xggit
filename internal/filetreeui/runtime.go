// Package filetreeui owns native file tree widgets and their temporary state.
package filetreeui

import "xggit/internal/stdwidgets"

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"xggit/internal/filetreecommand"
	"xggit/internal/filetreeview"
)

type Action = filetreecommand.Action

type Input struct {
	Key     string
	Element ui.Element
}
type Report struct {
	Scene, Rows, Cursor  string
	Actions              []Action
	Inputs               []Input
	Reading              filetreeview.Reading
	HasColumns           bool
	Focused, FocusWithin bool
	Error                string
}
type pane struct {
	revealCurrent                                   bool
	showColumns, showStats                          bool
	columnResize                                    stdwidgets.ColumnResize
	scene, target, selection, view, menuToken       string
	frame                                           filetreeview.Snapshot
	values                                          filetreeview.Values
	tree                                            ui.OutlineState[string]
	cursor                                          int
	composing, submitted, resetOpen, columnsPending bool
	readingVersion, columnsVersion, revealSerial    uint64
	report                                          Report
	opening                                         []filetreeview.MenuItem
	openingToken, openingPath                       string
	pressTarget                                     string
	pressCanceled, released                         bool
}
type Runtime struct{ panes map[string]*pane }

func New() *Runtime { return &Runtime{panes: map[string]*pane{}} }
func (r *Runtime) ReleaseScenes(live []string) {
	for scene := range r.panes {
		if !slices.Contains(live, scene) {
			delete(r.panes, scene)
		}
	}
}
func (p *pane) action(kind filetreeview.IntentKind, key, target, value, source string) {
	token := p.values.Token
	p.report.Actions = append(p.report.Actions, Action{Kind: kind, Scene: p.scene, Token: token, Key: key, Target: target, Value: value, Source: source})
}
func (p *pane) mount(frame filetreeview.Snapshot) {
	p.frame = frame
	p.values = frame.Values()
	v := p.values
	fresh := p.scene != v.Scene
	if fresh {
		p.scene = v.Scene
		p.cursor = -1
		p.resetOpen = true
		p.composing = false
		p.submitted = false
		p.opening = nil
		p.openingToken, p.openingPath = "", ""
	}
	installReading := fresh || p.readingVersion != v.Reading.Version
	if installReading {
		stdwidgets.RestorePosition(&p.tree.List, v.Reading.Position)
		p.readingVersion = v.Reading.Version
	}
	if fresh || p.columnsVersion != v.Reading.ColumnsVersion {
		p.columnResize = stdwidgets.ColumnResize{}
		p.tree.List.Columns = ui.TableLayout{Order: slices.Clone(v.Reading.ColumnOrder), Widths: map[string]float32{}}
		for _, column := range v.Reading.ColumnWidths {
			p.tree.List.Columns.Widths[column.ID] = column.Width
		}
		p.columnsVersion = v.Reading.ColumnsVersion
		p.columnsPending = false
	}
	rowsChanged := p.view != v.Reading.Rows
	targetChanged := p.target != v.TargetKey
	if targetChanged || v.Loading {
		p.pressCanceled = true
	}
	if p.resetOpen || rowsChanged {
		p.tree.Open.Clear()
		for _, key := range v.Expanded {
			p.tree.Open.Add(key)
		}
		p.resetOpen = false
		p.view = v.Reading.Rows
		p.tree.Generation++
	}
	if fresh || targetChanged || p.selection != v.SelectionToken {
		alreadySelected := !targetChanged && !rowsChanged && p.cursor >= 0 && p.cursor < p.tree.Rows() && p.tree.Item(p.cursor) == v.CurrentPath
		p.revealCurrent = !alreadySelected && (!v.Reading.Installed || !installReading && p.selection != v.SelectionToken)
		if !alreadySelected {
			p.tree.List.Choose(-1)
		}
		p.selection = v.SelectionToken
	}
	p.target = v.TargetKey
	p.tree.Indent = 10
	p.tree.List.Selected = &p.cursor
}

// The outline flattens its rows inside the SDK. Resolve a newly installed
// selection or anchor beforehand so its first layout already has both.
func (p *pane) visibleRow(roots []string, path string) int {
	row := 0
	var scan func([]string) bool
	scan = func(keys []string) bool {
		for _, key := range keys {
			if key == path {
				return true
			}
			row++
			if p.tree.Open.Has(key) && scan(p.frame.Children(key)) {
				return true
			}
		}
		return false
	}
	if scan(roots) {
		return row
	}
	return -1
}
func (p *pane) reading() filetreeview.Reading {
	v := p.values.Reading
	v.Position = stdwidgets.SnapshotPosition(&p.tree.List)
	v.Anchor = ""
	if v.Position.Row >= 0 && v.Position.Row < p.tree.Rows() {
		v.Anchor = p.tree.Item(v.Position.Row)
	}
	v.ColumnOrder = slices.Clone(p.tree.List.Columns.Order)
	v.ColumnWidths = nil
	for id, width := range p.tree.List.Columns.Widths {
		v.ColumnWidths = append(v.ColumnWidths, filetreeview.ColumnWidth{ID: id, Width: width})
	}
	slices.SortFunc(v.ColumnWidths, func(a, b filetreeview.ColumnWidth) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return v
}
func (r *Runtime) Reading(scene string) (Report, bool) {
	p := r.panes[scene]
	if p == nil {
		return Report{}, false
	}
	cursor := ""
	if p.cursor >= 0 && p.cursor < p.tree.Rows() {
		cursor = p.tree.Item(p.cursor)
	}
	return Report{Cursor: cursor, Scene: scene, Rows: p.values.Reading.Rows, Reading: p.reading()}, true
}
func (r *Runtime) Focus(c *ui.Context, scene string) bool {
	p := r.panes[scene]
	return p != nil && p.tree.List.Focus(c)
}
func (r *Runtime) FocusWithin(c *ui.Context, scene string) bool {
	p := r.panes[scene]
	return p != nil && p.tree.List.FocusWithin(c)
}
func (r *Runtime) Focused(c *ui.Context, scene string) bool {
	p := r.panes[scene]
	return p != nil && p.tree.List.Focused(c)
}
func (r *Runtime) Outcome(scene string, accepted bool) {
	if p := r.panes[scene]; p != nil {
		p.resetOpen = !accepted
		if !accepted {
			p.cursor = -1
			p.revealCurrent = false
		}
	}
}

// ReadingSource exposes final native pose without exposing a writable list.
type ReadingSource struct {
	runtime *Runtime
	scene   string
}

func (r *Runtime) Source(scene string) ReadingSource { return ReadingSource{r, scene} }
func (s ReadingSource) Read() (Report, bool) {
	if s.runtime == nil {
		return Report{}, false
	}
	return s.runtime.Reading(s.scene)
}
func (r *Runtime) ColumnsOutcome(scene string) {
	if p := r.panes[scene]; p != nil {
		p.columnsPending = false
		p.columnsVersion = ^uint64(0)
	}
}
