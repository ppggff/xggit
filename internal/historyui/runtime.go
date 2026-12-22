// Package historyui owns history widgets and native gesture candidates only.
package historyui

import "xggit/internal/stdwidgets"

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"time"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

type Action struct {
	Kind                                           historyview.IntentKind
	Scene, Token, Key, Name, Value, Target, Source string
	Enabled                                        bool
}
type Input struct {
	Key     string
	Element ui.Element
}
type Report struct {
	HasColumns         bool
	MenuResult         historycommand.Result
	SelectionResult    historycommand.SelectionResult
	SelectionSubmitted bool
	MenuExecuted       bool
	Rows               string
	CommandError       string
	Scene              string
	Actions            []Action
	Inputs             []Input
	Selection          historyview.Selection
	HasSelection       bool
	Reading            historyview.Reading
	GraphViewport      float32
	FocusConsumed      uint64
}
type pane struct {
	hoverOwner                   string
	hoverSeen                    time.Time
	columnsPending, resetColumns bool
	showColumns                  bool
	columnResize                 stdwidgets.ColumnResize
	kindOpen, kindFocus          bool
	kindFilter                   string
	kindCursor                   int
	columnsVersion               uint64
	boundRow                     int
	commands, menuCommands       historycommand.Client
	menu                         historyview.MenuSnapshot
	spacingCommands              historycommand.Client
	spacingScope, spacingText    string
	spacingError                 string
	spacingFocus                 bool

	focusAfter                                                                string
	focusQuery                                                                bool
	submitKey                                                                 string
	composing                                                                 map[string]bool
	queryObservation                                                          stdwidgets.Observation
	scene, projection, selectionToken, comparisonView, rows                   string
	frame                                                                     historyview.Snapshot
	values                                                                    historyview.Values
	list                                                                      ui.ListState
	anchor                                                                    stdwidgets.ListAnchor
	selected                                                                  ui.Selection[string]
	selectedRow                                                               int
	selectionSequence                                                         uint64
	resetSelection                                                            bool
	graphScroll, conditionScroll                                              ui.ScrollState
	graphViewport                                                             float32
	graphWindowX                                                              float32
	readingVersion, graphVersion, conditionVersion, revealSerial, focusSerial uint64
	report                                                                    Report
}
type Runtime struct{ panes map[string]*pane }

func New() *Runtime { return &Runtime{panes: map[string]*pane{}} }
func (r *Runtime) QueryPending(scene string) bool {
	if r == nil || r.panes[scene] == nil {
		return false
	}
	p := r.panes[scene]
	observation, ok := p.queryObservation.Capture()
	return ok && (observation.Composing || observation.Queued || observation.Text != p.values.Query.Value)
}

func (r *Runtime) ReleaseScenes(live []string) {
	for scene, p := range r.panes {
		if !slices.Contains(live, scene) {
			// Native callbacks can outlive their scene. The host has already
			// captured its reading position. Drop the rows, list callbacks and
			// command clients even if the toolkit still holds this pane.
			p.scene = ""
			p.frame = historyview.Snapshot{}
			p.values = historyview.Values{}
			p.list = ui.ListState{}
			p.anchor = stdwidgets.ListAnchor{}
			p.selected = ui.Selection[string]{}
			p.commands = historycommand.Client{}
			p.menuCommands = historycommand.Client{}
			p.spacingCommands = historycommand.Client{}
			p.menu = historyview.MenuSnapshot{}
			delete(r.panes, scene)
		}
	}
}
func (p *pane) action(v historyview.Values, kind historyview.IntentKind, key, name, value, target, source string, enabled bool) {
	p.report.Actions = append(p.report.Actions, Action{kind, v.Scene, v.Token, key, name, value, target, source, enabled})
}
func (p *pane) mount(frame historyview.Snapshot) {
	p.frame = frame
	p.values = frame.Values()
	v := p.values
	fresh := p.scene != v.Scene
	if fresh {
		p.scene = v.Scene
		p.focusSerial = 0
		p.resetSelection = true
		p.submitKey = ""
		p.menuCommands = historycommand.Client{}
		p.menu = historyview.MenuSnapshot{}
		p.composing = map[string]bool{}
	}
	viewChanged := p.comparisonView != v.ComparisonView
	rowsChanged := v.ComparisonView != "" && p.rows != v.Reading.Rows
	if fresh || viewChanged || p.readingVersion != v.Reading.Version {
		p.anchor.Restore(&p.list, v.Reading.Position)

		p.readingVersion = v.Reading.Version
	}
	if fresh || p.columnsVersion != v.Reading.ColumnsVersion || p.resetColumns {
		p.columnResize = stdwidgets.ColumnResize{}
		p.list.Columns = ui.TableLayout{Order: slices.Clone(v.Reading.Columns.Order), Widths: map[string]float32{}}
		for _, column := range v.Reading.Columns.Widths {
			p.list.Columns.Widths[column.ID] = column.Width
		}
		p.columnsVersion = v.Reading.ColumnsVersion
		p.columnsPending, p.resetColumns = false, false
	}
	if fresh || viewChanged || p.graphVersion != v.Reading.GraphVersion {
		p.graphScroll.X = v.Reading.GraphX
		p.graphVersion = v.Reading.GraphVersion
	}
	if fresh || p.conditionVersion != v.Reading.ConditionVersion {
		p.conditionScroll.X, p.conditionScroll.Y = v.Reading.ConditionX, v.Reading.ConditionY
		p.conditionVersion = v.Reading.ConditionVersion
	}
	if p.resetSelection || viewChanged || rowsChanged || p.projection != v.Projection || p.selectionToken != v.SelectionToken {
		p.selected.Clear()
		for _, id := range v.Selected {
			p.selected.Add(id)
		}
		p.selectedRow = -1
		if i, ok := frame.Index(v.Cursor); ok {
			p.selectedRow = i
		}
		p.boundRow = p.selectedRow
		p.projection, p.selectionToken, p.resetSelection = v.Projection, v.SelectionToken, false
	}
	p.comparisonView, p.rows = v.ComparisonView, v.Reading.Rows
	p.list.Selection, p.list.Selected = &p.selected, &p.selectedRow
	if p.revealSerial != v.Reading.RevealSerial {
		if v.Reading.RevealIndex >= 0 {
			p.anchor = stdwidgets.ListAnchor{}
			p.list.ScrollTo(v.Reading.RevealIndex, ui.Align(v.Reading.RevealAlign))
		}
		p.revealSerial = v.Reading.RevealSerial
	}
}
func (p *pane) reading() historyview.Reading {
	v := p.values.Reading
	v.Position = p.anchor.Position()
	v.Columns = historyview.ColumnLayout{Order: slices.Clone(p.list.Columns.Order)}
	for id, width := range p.list.Columns.Widths {
		v.Columns.Widths = append(v.Columns.Widths, historyview.ColumnWidth{ID: id, Width: width})
	}
	v.GraphX = p.graphScroll.X
	v.ConditionX, v.ConditionY = p.conditionScroll.X, p.conditionScroll.Y
	slices.SortFunc(v.Columns.Widths, func(a, b historyview.ColumnWidth) int {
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
	return Report{Scene: scene, Rows: p.values.Reading.Rows, Reading: p.reading(), GraphViewport: p.graphViewport}, true
}
func (r *Runtime) Focus(c *ui.Context, scene string) bool {
	p := r.panes[scene]
	return p != nil && p.list.Focus(c)
}

func (r *Runtime) Focused(c *ui.Context, scene string) bool {
	p := r.panes[scene]
	return p != nil && p.list.Focused(c)
}
func (r *Runtime) FocusWithin(c *ui.Context, scene string) bool {
	p := r.panes[scene]
	return p != nil && p.list.FocusWithin(c)
}

func (r *Runtime) ColumnsOutcome(scene string, accepted bool) {
	if p := r.panes[scene]; p != nil {
		p.columnsPending = false
		p.resetColumns = !accepted
	}
}
func sameColumnLayout(a, b historyview.ColumnLayout) bool {
	return slices.Equal(a.Order, b.Order) && slices.Equal(a.Widths, b.Widths)
}

// ReadingSource is a scene-bound read-only component capability. Core can
// capture final layout during checkpoint without acquiring a native list,
// callback, renderer access or any business write object.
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
