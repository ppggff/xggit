// Package historyview contains detached values for the complete history surface.
package historyview

import (
	"maps"
	"slices"

	"xggit/internal/historyrow"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

const DefaultGraphLaneSpacing = 24
const MinGraphLaneSpacing = 16
const MaxGraphLaneSpacing = 48
const GraphInset float32 = 8
const GraphTail float32 = 20

const (
	GraphSpacingInputKey  = "graph-spacing-input"
	HistoryColumnsMenuKey = "history-columns-toggle"
)

func NormalizeGraphLaneSpacing(spacing int) int {
	if spacing == 0 {
		return DefaultGraphLaneSpacing
	}
	return min(MaxGraphLaneSpacing, max(MinGraphLaneSpacing, spacing))
}

func GraphLaneX(lane, spacing int) float32 {
	return GraphInset + float32(lane*NormalizeGraphLaneSpacing(spacing))
}

func GraphCanvasWidth(lanes, spacing int) float32 {
	return GraphLaneX(max(0, lanes-1), spacing) + GraphTail
}

type IntentKind uint8

const (
	Edit IntentKind = iota + 1
	Button
	MenuAction
	Check
	Fold
	RecordsPanel
	Copy
	Columns
)

type Choice struct{ ID, Label string }
type Control struct {
	Key, Label, Tooltip, Icon string
	Disabled, Selected        bool
}
type MenuItem struct {
	Key, Label, InputValue       string
	Disabled, Checked, Separator bool
	Children                     []MenuItem
}
type Field struct{ Key, Lifetime, Value, Label, Placeholder string }
type Range struct {
	First, Last string
	Operation   string
}
type Selection struct {
	Reading                                        Reading
	GraphViewport                                  float32
	Sequence                                       uint64
	Projection, Base, Mode, Target, Cursor, Source string
	Ranges                                         []Range
}
type TextRange struct{ Start, End int }
type Edge struct {
	Source, Target string
	From, To       int
	Start, End     float32
	Color          ui.Color
	Focused        bool
}
type Badge struct {
	Matched             bool
	Icon                string
	Key, Label, Tooltip string
	Color, Background   ui.Color
	Menu                []MenuItem
}
type Row struct {
	AuthorEmail, CardDate                                                                        string
	CommitterMatches                                                                             []TextRange
	ComparisonSide                                                                               string
	BodyMatch, IndirectMatch                                                                     bool
	Dimmed                                                                                       bool
	OID, Key, Subject, MessageTooltip, Author, Committer, AuthorTooltip, Date, DateTooltip, Hash string
	SubjectMatches, AuthorMatches                                                                []TextRange
	DateMatches, HashMatches                                                                     []TextRange
	FindPreview                                                                                  string
	FindPreviewMatches                                                                           []TextRange
	Lane, Hidden                                                                                 int
	Color                                                                                        ui.Color
	Edges                                                                                        []Edge
	Head, Focused, FocusActive                                                                   bool
	GraphTooltip                                                                                 string
	Boundary, CanFold, Folded                                                                    bool
	Badges                                                                                       []Badge
	Menu, AuthorMenu                                                                             []MenuItem
}
type NamedControl struct {
	Name    string
	Control Control
}
type GroupMark struct {
	Key, Label string
	Depth      int
	Active     bool
	Menu       []MenuItem
}

func cloneMarks(in []GroupMark) []GroupMark {
	out := slices.Clone(in)
	for i := range out {
		out[i].Menu = cloneMenu(out[i].Menu)
	}
	return out
}

type Condition struct {
	Disabled                bool
	Join                    Control
	OpenGroups, CloseGroups []GroupMark
	Mark                    string
	Highlighted             bool
	Prefix                  string
	IsPath                  bool
	Accessible, Icon        string
	Remove                  Control
	Alternative             bool
	Key, Label, Tooltip     string
	Applied                 bool
	Menu                    []MenuItem
}
type Record struct {
	Key, Title, Detail, Tooltip string
	Disabled                    bool
	Replay, Star, Delete        Control
}
type ColumnWidth = tablecolumns.Width
type ColumnLayout = tablecolumns.Layout
type Reading struct {
	Rows                                                    string
	Version, GraphVersion, ConditionVersion, ColumnsVersion uint64
	Position                                                stdwidgets.ListPosition
	Columns                                                 ColumnLayout
	GraphX, ConditionX, ConditionY                          float32
	RevealSerial                                            uint64
	RevealIndex                                             int
	RevealAlign                                             uint8
}
type Values struct {
	Expression                                                                                                   bool
	SyntaxHint                                                                                                   string
	Pin, LastTerm, ProgressAction                                                                                Control
	Progress                                                                                                     string
	ScopeControls                                                                                                []Control
	HiddenOwner, FilterCount, ComparisonCount, ComparisonPath, ComparisonNotice                                  string
	Compact                                                                                                      Control
	FixedComparison                                                                                              bool
	NoRecordHover, NoRowHover                                                                                    bool
	ComparisonOld, ComparisonNew, OldLabel, NewLabel                                                             string
	ComparisonOpen                                                                                               bool
	ComparisonView                                                                                               string
	LocateMode, LocalSearch, FindInputDisabled                                                                   bool
	ScopeLabel, ScopeTip                                                                                         string
	ScopeMenu                                                                                                    []MenuItem
	ClearConditions, HideConditions                                                                              Control
	SearchMode                                                                                                   []MenuItem
	FindStatus, FindTarget, FindScope, LocateHint                                                                string
	ColumnsToken, Scene, Token, TargetKey, Projection, SelectionToken, Cursor, FocusField                        string
	FocusSerial                                                                                                  uint64
	Query, Path, Since, Until, RecordFilter                                                                      Field
	Kind                                                                                                         string
	Kinds                                                                                                        []Choice
	Regexp, OnlyFile, Follow, FileHistory, FiltersOpen, ConditionsHidden, RecordsOpen                            bool
	Shallow, ShowRegexp                                                                                          bool
	Empty, CodeRevision, Count, CountTooltip, Scope, JobError, SelectionWarning                                  string
	Search, ClearQuery, RegexpControl, Records, AddFilter, CloseFilters, OnlyFileControl, FollowControl, Compare Control
	JobControls, Navigation, ResultControls, LoadControls                                                        []Control
	More, ResultMenu, TableMenu                                                                                  []MenuItem
	Conditions                                                                                                   []Condition
	ClearFields                                                                                                  []NamedControl
	HoverAllowed                                                                                                 bool
	RecordsList                                                                                                  []Record
	RecordsCount                                                                                                 string
	RecordsClear                                                                                                 Control
	Selected                                                                                                     []string
	Reading                                                                                                      Reading
	HashWidth                                                                                                    float32
	Lanes, GraphLaneSpacing                                                                                      int
}
type Style struct {
	Avatars                                                                               viewui.Avatars
	Font                                                                                  string
	FontSize                                                                              float32
	GraphFocusText, GraphFocusBackground                                                  ui.Color
	GraphFocus                                                                            ui.Color
	GraphBackground, Highlight, HighlightBackground, SelectedHighlight, SidebarBackground ui.Color
	InputBorder, MenuBorder                                                               ui.Color
	InputDecorated, MenuDecorated                                                         bool
}
type Icon struct {
	Name  string
	Image *ui.SVG
	Color ui.Color
}
type GraphFocus struct {
	Active, Node, Badges, Ancestor bool
	Edges                          []bool
}
type parentLink struct {
	child, parent int
}

type Snapshot struct {
	parentLinks       []parentLink
	commitFocus       []uint8
	doc               historyrow.Document
	commitStyle       CommitStyle
	badges            map[string][]Badge
	focus             []GraphFocus
	rowByOID          map[string]int
	firstFocusedChild []int
	find              FindMatcher
	values            Values
	rows              []Row
	style             Style
	icons             []Icon
	labels            map[string]string
}

func cloneMenu(items []MenuItem) []MenuItem {
	items = slices.Clone(items)
	for i := range items {
		items[i].Children = cloneMenu(items[i].Children)
	}
	return items
}
func cloneValues(v Values) Values {
	v.SearchMode = cloneMenu(v.SearchMode)
	v.Kinds = slices.Clone(v.Kinds)
	v.Selected = slices.Clone(v.Selected)
	v.Reading.Columns.Order = slices.Clone(v.Reading.Columns.Order)
	v.Reading.Columns.Widths = slices.Clone(v.Reading.Columns.Widths)
	v.JobControls = slices.Clone(v.JobControls)
	v.Navigation = slices.Clone(v.Navigation)
	v.ResultControls = slices.Clone(v.ResultControls)
	v.LoadControls = slices.Clone(v.LoadControls)
	v.ScopeControls = slices.Clone(v.ScopeControls)
	v.More = cloneMenu(v.More)
	v.ScopeMenu = cloneMenu(v.ScopeMenu)
	v.ClearFields = slices.Clone(v.ClearFields)
	v.ResultMenu = cloneMenu(v.ResultMenu)
	v.TableMenu = cloneMenu(v.TableMenu)
	v.Conditions = slices.Clone(v.Conditions)
	for i := range v.Conditions {
		v.Conditions[i].Menu = cloneMenu(v.Conditions[i].Menu)
		v.Conditions[i].OpenGroups = cloneMarks(v.Conditions[i].OpenGroups)
		v.Conditions[i].CloseGroups = cloneMarks(v.Conditions[i].CloseGroups)
	}
	v.RecordsList = slices.Clone(v.RecordsList)
	return v
}
func cloneRow(row Row) Row {
	row.SubjectMatches = slices.Clone(row.SubjectMatches)
	row.AuthorMatches = slices.Clone(row.AuthorMatches)
	row.CommitterMatches = slices.Clone(row.CommitterMatches)
	row.DateMatches = slices.Clone(row.DateMatches)
	row.HashMatches = slices.Clone(row.HashMatches)
	row.FindPreviewMatches = slices.Clone(row.FindPreviewMatches)
	row.Edges = slices.Clone(row.Edges)
	row.Badges = slices.Clone(row.Badges)
	for i := range row.Badges {
		row.Badges[i].Menu = cloneMenu(row.Badges[i].Menu)
	}
	row.Menu = cloneMenu(row.Menu)
	row.AuthorMenu = cloneMenu(row.AuthorMenu)
	return row
}
func New(values Values, rows []Row, style Style, icons []Icon, labels map[string]string) Snapshot {
	rows = slices.Clone(rows)
	index := make(map[string]int, len(rows))
	for i := range rows {
		index[rows[i].OID] = i
		rows[i] = cloneRow(rows[i])
	}
	s := Snapshot{rowByOID: index, values: cloneValues(values), rows: rows, style: style, icons: slices.Clone(icons), labels: maps.Clone(labels)}
	return s.indexParents()
}
func (s Snapshot) Values() Values { return cloneValues(s.values) }
func (s Snapshot) Count() int {
	if s.rows != nil {
		return len(s.rows)
	}
	return s.doc.Count()
}
func (s Snapshot) Row(index int) Row {
	var row Row
	if s.rows != nil {
		row = cloneRow(s.rows[index])
	} else {
		row = s.commitRow(index)
	}
	if s.values.LocateMode && s.find.pattern != nil {
		row = s.find.decorate(row)
	}
	if index < len(s.focus) || index < len(s.commitFocus) {
		focus := s.focusAt(index)
		row.FocusActive, row.Focused = focus.Active, focus.Node
		// Virtual rows with a child index already applied focus when
		// expanding their edges. All other rows use the forward scan.
		if s.firstFocusedChild != nil {
			for i := range row.Edges {
				edge := &row.Edges[i]
				if i < len(focus.Edges) {
					edge.Focused = focus.Edges[i]
					continue
				}
				target, ok := s.Index(edge.Target)
				if !ok || target >= len(s.firstFocusedChild) {
					continue
				}
				if edge.Start == 0 {
					start := s.firstFocusedChild[target]
					edge.Focused = start != 0 && start <= index
				} else {
					parent := s.focusAt(target)
					edge.Focused = focus.Ancestor && parent.Ancestor || focus.Badges && parent.Badges
				}
			}
		}
		if focus.Active && !focus.Badges && !row.Head {
			for i := range row.Badges {
				row.Badges[i].Color.A = 200
				row.Badges[i].Background.A = 64
			}
		}
	}
	return row
}

func (s Snapshot) WithSearchDocument(doc historyrow.Document) Snapshot { s.doc = doc; return s }
func (s Snapshot) WithFind(matcher FindMatcher) Snapshot {
	s.find = matcher
	return s
}
func (s Snapshot) WithGraphFocus(focus []GraphFocus) Snapshot {
	focus = slices.Clone(focus)
	for i := range focus {
		focus[i].Edges = slices.Clone(focus[i].Edges)
	}
	s.focus, s.commitFocus = focus, nil
	return s.focusParents(len(focus))
}

// WithCommitFocus accepts the loaded row order. Bit 1 marks ancestors and bit 2
// descendants. The table owns the copy and expands it only for rows it displays.
func (s Snapshot) WithCommitFocus(flags []uint8) Snapshot {
	s.focus, s.commitFocus = nil, slices.Clone(flags)
	// Virtual rows can resolve the start of each passing highlight as
	// they draw. Raw rows and unindexed layouts still scan once.
	if s.rows == nil && s.doc.HasChildIndex() {
		s.firstFocusedChild = nil
		return s
	}
	return s.focusParents(len(flags))
}

func (s Snapshot) focusAt(row int) GraphFocus {
	if s.commitFocus == nil {
		return s.focus[row]
	}
	bits := s.commitFocus[row]
	return GraphFocus{Active: true, Node: bits != 0, Ancestor: bits&1 != 0, Badges: bits&2 != 0}
}

// Only raw rows lack layout links. Resolve their outgoing edges once,
// retaining the caller's explicit edge order.
func (s Snapshot) indexParents() Snapshot {
	s.parentLinks = make([]parentLink, 0, len(s.rows))
	for child := range s.rows {
		edges := s.rows[child].Edges
		for j := len(edges) - 1; j >= 0; j-- {
			if edges[j].Start == 0 {
				break
			}
			if parent, ok := s.rowByOID[edges[j].Target]; ok {
				s.parentLinks = append(s.parentLinks, parentLink{child, parent})
			}
		}
	}
	return s
}

func (s Snapshot) focusParents(count int) Snapshot {
	s.firstFocusedChild = make([]int, count)
	// Link order is ascending by child. The earliest related child starts
	// the highlight on every passing segment leading to this parent.
	if count == 0 {
		return s
	}
	for i := 0; ; i++ {
		var child, parent int
		if s.rows == nil {
			var ok bool
			child, parent, ok = s.doc.ParentLink(i)
			if !ok {
				break
			}
		} else {
			if i == len(s.parentLinks) {
				break
			}
			child, parent = s.parentLinks[i].child, s.parentLinks[i].parent
		}
		if child >= count {
			break
		}
		if parent >= count || s.firstFocusedChild[parent] != 0 {
			continue
		}
		if s.commitFocus != nil {
			if s.commitFocus[child]&s.commitFocus[parent]&3 != 0 {
				s.firstFocusedChild[parent] = child + 1
			}
		} else {
			c, p := s.focus[child], s.focus[parent]
			if c.Ancestor && p.Ancestor || c.Badges && p.Badges {
				s.firstFocusedChild[parent] = child + 1
			}
		}
	}
	return s
}
func (s Snapshot) Style() Style { return s.style }
func (s Snapshot) Icon(name string) Icon {
	for _, icon := range s.icons {
		if icon.Name == name {
			return icon
		}
	}
	return Icon{}
}
func (s Snapshot) Text(key string) string {
	if text := s.labels[key]; text != "" {
		return text
	}
	return key
}

func (s Snapshot) OID(index int) string {
	if s.rows != nil {
		return s.rows[index].OID
	}
	return s.doc.OID(index)
}
func (s Snapshot) Index(id string) (int, bool) {
	if s.rows != nil {
		i, ok := s.rowByOID[id]
		return i, ok
	}
	return s.doc.Index(id)
}

// MenuSnapshot is a detached, sealed description from the original menu owner.
// Scope is an opaque nonce, never an executable callback or writable owner.
type MenuValues struct {
	Scope, Error string
	Items        []MenuItem
}
type MenuSnapshot struct {
	scope, failure string
	items          []MenuItem
}

func NewMenu(scope string, items []MenuItem, failure string) MenuSnapshot {
	return MenuSnapshot{scope, failure, cloneMenu(items)}
}
func (s MenuSnapshot) Values() MenuValues {
	return MenuValues{Scope: s.scope, Error: s.failure, Items: cloneMenu(s.items)}
}

// Reframe shares only private immutable rows. Every public row getter still
// deep copies its containers, so a renderer can never mutate the shared cache.
func (s Snapshot) Reframe(values Values, style Style, icons []Icon, labels map[string]string) Snapshot {
	s.commitStyle.Projection = values.Projection
	s.values, s.style, s.icons, s.labels = cloneValues(values), style, slices.Clone(icons), maps.Clone(labels)
	return s
}
func (s Snapshot) Scene() string { return s.values.Scene }

// ReadingIdentity exposes only the tokens used to validate a placement
// report. Neither the column slices nor the scope and selection menus
// belong to that operation.
func (s Snapshot) ReadingIdentity() (string, bool, Reading) {
	r := s.values.Reading
	return s.values.Projection, s.values.ComparisonView != "", Reading{Rows: r.Rows, Version: r.Version, GraphVersion: r.GraphVersion, ConditionVersion: r.ConditionVersion}
}
