// Package filereading owns file reading business values. Native editor States
// are short-lived calculation engines; only filebodyui retains UI components.
package filereading

import (
	"fmt"
	"slices"

	"xggit/internal/filebodyview"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui/editor"
)

type DiffOptions struct {
	Layout, ContextLines, ExpansionLines int
	Dynamic                              bool
}
type View struct {
	Reading                     stdreader.ReadingState
	Cursor                      editor.Pos
	GoTo                        editor.Pos
	HasGoTo                     bool
	LineCount, Matches, Current int
	FindError                   string
}
type DiffView struct {
	Regions        []stdreader.DiffRegion
	Visible        []stdreader.DiffHunkRange
	Headers        []string
	Current        int
	Inside         bool
	Added, Deleted int
}
type Model struct {
	cacheValid         bool
	rangeOptions       stdreader.DiffRangeOptions
	oldLines, newLines int
	cache              DiffView
	find               [3]stdreader.FindSummaryCache
	document           filebodyview.Document
	reading            filebodyview.Reading
	// Frozen text indexes are derived from the immutable document. No method
	// exposes or edits these buffers, and no native State/handle is retained.
	source, old, next *editor.Buffer
	hunks             []editor.DiffHunk
}

func copyReading(reading filebodyview.Reading) filebodyview.Reading {
	return filebodyview.CloneReading(reading)
}
func New(document filebodyview.Document, hasSource bool) (*Model, error) {
	m := &Model{document: document}
	data := document.Values()
	if hasSource {
		if data.SourcePath == "" {
			return nil, fmt.Errorf("源码文档缺少来源路径")
		}
		m.source = editor.NewBuffer(data.Source)
		m.source.SetLanguage(editor.LanguageFor(data.SourcePath))
	}
	if data.HasPatch {
		if err := m.initDiff(); err != nil {
			return nil, err
		}
	}
	return m, nil
}
func (m *Model) Clone() *Model {
	if m == nil {
		return nil
	}
	next := *m
	next.reading = copyReading(m.reading)
	next.hunks = slices.Clone(m.hunks)
	next.rangeOptions.Revealed = slices.Clone(m.rangeOptions.Revealed)
	next.cache = cloneDiffView(m.cache)
	return &next
}
func (m *Model) Document() filebodyview.Document { return m.document }
func (m *Model) HasSource() bool                 { return m != nil && m.source != nil }
func (m *Model) HasPatch() bool                  { return m != nil && m.old != nil && m.next != nil }
func (m *Model) Reading() filebodyview.Reading   { return copyReading(m.reading) }

func (m *Model) Text(target string) (string, error) {
	buffer, err := m.buffer(target)
	if err != nil {
		return "", err
	}
	return buffer.String(), nil
}
func (m *Model) Length(target string) (int, error) {
	buffer, err := m.buffer(target)
	if err != nil {
		return 0, err
	}
	return buffer.Len(), nil
}
func (m *Model) buffer(target string) (*editor.Buffer, error) {
	var buffer *editor.Buffer
	if m != nil {
		switch target {
		case "source":
			buffer = m.source
		case "old":
			buffer = m.old
		case "new":
			buffer = m.next
		}
	}
	if buffer == nil {
		return nil, fmt.Errorf("缺少已安装的原文本侧")
	}
	return buffer, nil
}
func sideReading(reading filebodyview.Reading, target string) stdreader.ReadingState {
	if target == "old" {
		return reading.Diff.Sides[0]
	}
	if target == "new" {
		return reading.Diff.Sides[1]
	}
	return reading.Code
}
func putSide(reading *filebodyview.Reading, target string, value stdreader.ReadingState) {
	if target == "old" {
		reading.Diff.Sides[0] = value
		reading.Diff.OldActive = true
	} else if target == "new" {
		reading.Diff.Sides[1] = value
		reading.Diff.OldActive = false
	} else {
		reading.Code = value
	}
}

// Plain selections need only byte positions in the frozen text. Use the
// reader for folding, normalization, fresh searches and go-to requests.
func plainReaderView(buffer *editor.Buffer, r stdreader.ReadingState, cache *stdreader.FindSummaryCache) (View, bool) {
	if r.ReplaceOpen || r.GoToOpen || r.InSelection || len(r.Folds) != 0 || len(r.Selections) > 1 {
		return View{}, false
	}
	text := buffer.Snapshot()
	var sel editor.Selection
	if len(r.Selections) == 1 {
		sel = r.Selections[0]
		if sel.Head < 0 || sel.Anchor < 0 || sel.Head > text.Len() || sel.Anchor > text.Len() {
			return View{}, false
		}
	}
	v := View{Current: -1}
	if r.FindOpen {
		var ok bool
		v.Matches, v.Current, v.FindError, ok = cache.Lookup(r, sel)
		if !ok {
			return View{}, false
		}
	}
	v.Reading = readingcontrol.CloneReading(r)
	if len(v.Reading.Selections) == 0 {
		v.Reading.Selections = []editor.Selection{sel}
	}
	v.Cursor, v.LineCount = text.Pos(sel.Head), text.LineCount()
	return v, true
}

// SnapshotReading returns fresh selections from the editor. The other
// range slices and GoTo origin can still be borrowed from RestoreReading.
// Detach just those fields before returning a value to the caller.
func readerSnapshot(state *stdreader.State) stdreader.ReadingState {
	r := state.SnapshotReading()
	selections := r.Selections
	r.Selections = nil
	r = readingcontrol.CloneReading(r)
	r.Selections = selections
	return r
}

func (m *Model) ReaderView(target string, pose filebodyview.Reading) (View, error) {
	buffer, err := m.buffer(target)
	if err != nil {
		return View{}, err
	}
	return m.readerView(target, buffer, pose), nil
}

func (m *Model) readerView(target string, buffer *editor.Buffer, pose filebodyview.Reading) View {
	index := 0 // source, old and new are distinct immutable buffers.
	switch target {
	case "old":
		index = 1
	case "new":
		index = 2
	}
	r := sideReading(pose, target)
	if view, ok := plainReaderView(buffer, r, &m.find[index]); ok {
		return view
	}
	state := &stdreader.State{State: editor.State{Buffer: buffer, ReadOnly: true}}
	state.RestoreReading(r)
	control := state.ReadingControl()
	result := View{LineCount: control.LineCount(), Cursor: control.CursorPos(), Current: -1, Reading: readerSnapshot(state)}
	if result.Reading.FindOpen {
		result.Matches, result.Current, result.FindError = m.find[index].Summary(control)
	}
	result.GoTo, result.HasGoTo = control.GoToTarget()
	return result
}

// ReaderChange binds both observations to the immutable side that handled
// the control. A rejected Go To can still change the editable line draft.
type ReaderChange struct {
	Before, After View
	Pose          filebodyview.Reading
	ControlError  error
}

func (m *Model) PlanReaderChange(target string, request readingcontrol.Request, pose filebodyview.Reading, options DiffOptions) (ReaderChange, error) {
	buffer, err := m.buffer(target)
	if err != nil {
		return ReaderChange{}, err
	}
	next, err := m.planReader(target, buffer, request, pose, options)
	if err != nil && !(request.Mode == "goto.apply" && request.HasLine) {
		return ReaderChange{}, err
	}
	return ReaderChange{Before: m.readerView(target, buffer, pose), After: m.readerView(target, buffer, next), Pose: next, ControlError: err}, nil
}

func (m *Model) PlanReader(target string, request readingcontrol.Request, pose filebodyview.Reading, options DiffOptions) (filebodyview.Reading, error) {
	buffer, err := m.buffer(target)
	if err != nil {
		return filebodyview.Reading{}, err
	}
	return m.planReader(target, buffer, request, pose, options)
}

func (m *Model) planReader(target string, buffer *editor.Buffer, request readingcontrol.Request, pose filebodyview.Reading, options DiffOptions) (filebodyview.Reading, error) {
	state := &stdreader.State{State: editor.State{Buffer: buffer, ReadOnly: true}}
	state.RestoreReading(sideReading(pose, target))
	err := readingcontrol.Apply(state.ReadingControl(), state, request)
	// The new snapshot replaces the entire active side. Leave its old
	// values out of the copy of the untouched sides.
	putSide(&pose, target, stdreader.ReadingState{})
	after := copyReading(pose)
	active := readerSnapshot(state)
	putSide(&after, target, active)
	if err == nil && target != "source" && reveals(request.Mode) {
		m.revealLine(&after, target, buffer.Snapshot().LineOf(active.Selections[len(active.Selections)-1].Head), options)
	}
	return after, err
}
func reveals(mode string) bool {
	return mode == "find.selection" || mode == "find" || mode == "find.edit" || mode == "find.move" || mode == "find.all" || mode == "goto.apply"
}

// Build the canonical line indexes once. The native control itself is
// temporary and cannot carry a reading or callbacks into a later query.
func (m *Model) initDiff() error {
	patch, ok := m.document.Patch()
	if !ok {
		return fmt.Errorf("缺少原 Git patch")
	}
	var d stdreader.DiffState
	if m.document.Values().FullPatch {
		headers := m.document.Headers()
		if len(headers) == 0 || !d.SetFullPatch(patch) {
			return fmt.Errorf("缺少完整 Git patch 合同")
		}
		d.SetFullPatchHeaders(headers)
		// An empty buffer can also represent one blank line. Use Git counts.
		m.oldLines, m.newLines = patch.Hunks[0].OldLines, patch.Hunks[0].NewLines
	} else {
		d.SetPatch(patch)
	}
	m.old, m.next = d.Old, d.New
	m.hunks = d.Hunks()
	m.cache.Added, m.cache.Deleted = d.Stats()
	m.cache.Headers = d.HunkHeaders()
	return nil
}

func (m *Model) DiffView(pose filebodyview.Reading, options DiffOptions) (DiffView, error) {
	if !m.HasPatch() {
		return DiffView{}, fmt.Errorf("缺少原 Git patch")
	}
	if m.document.Values().FullPatch {
		o := &m.rangeOptions
		if !m.cacheValid || o.ContextLines != options.ContextLines || o.DynamicHunks != options.Dynamic ||
			o.ExpandUnchanged != pose.Diff.ExpandUnchanged || !slices.Equal(o.Revealed, pose.Diff.Revealed) {
			o.ContextLines, o.DynamicHunks = options.ContextLines, options.Dynamic
			o.ExpandUnchanged = pose.Diff.ExpandUnchanged
			o.Revealed = slices.Clone(pose.Diff.Revealed)
			m.cache.Regions, m.cache.Visible = o.Ranges(m.hunks, m.oldLines, m.newLines)
			m.cacheValid = true
		}
	}
	result := cloneDiffView(m.cache)
	result.Current, result.Inside = m.CurrentHunk(pose, options.Layout)
	return result, nil
}

func (m *Model) Hunks() []editor.DiffHunk { return slices.Clone(m.hunks) }
func (m *Model) Stats() (int, int)        { return m.cache.Added, m.cache.Deleted }
func cloneDiffView(value DiffView) DiffView {
	value.Regions = slices.Clone(value.Regions)
	value.Visible = slices.Clone(value.Visible)
	value.Headers = slices.Clone(value.Headers)
	// Allocate contiguous storage for detached boundary values. The two
	// sides of a gap must remain independent, even within one public view.
	count := 0
	for i := range value.Visible {
		if value.Visible[i].Before != nil {
			count++
		}
		if value.Visible[i].After != nil {
			count++
		}
	}
	boundaries := make([]stdreader.DiffRegion, count)
	clone := func(v *stdreader.DiffRegion) *stdreader.DiffRegion {
		if v == nil {
			return nil
		}
		next := &boundaries[0]
		*next = *v
		boundaries = boundaries[1:]
		return next
	}
	for i := range value.Visible {
		h := &value.Visible[i]
		h.Before = clone(h.Before)
		h.After = clone(h.After)
	}
	return value
}

// CurrentHunk reads only the active side and cursor. Navigation does not
// need to materialize all headers, regions and expanded lines.
func (m *Model) CurrentHunk(pose filebodyview.Reading, layout int) (int, bool) {
	if !m.HasPatch() {
		return -1, false
	}
	old := pose.Diff.OldActive && layout == 0
	reading := pose.Diff.Sides[1]
	buffer := m.next
	if old {
		reading, buffer = pose.Diff.Sides[0], m.old
	}
	offset := 0
	if len(reading.Selections) > 0 {
		offset = reading.Selections[len(reading.Selections)-1].Head
	}
	line := buffer.Snapshot().LineOf(max(0, min(offset, buffer.Len())))
	// Git change runs are ordered on both sides. An insertion or deletion
	// still has a navigable position on the side where its span is empty.
	i, inside := slices.BinarySearchFunc(m.hunks, line, func(h editor.DiffHunk, line int) int {
		from, to := h.NewStart, h.NewEnd
		if old {
			from, to = h.OldStart, h.OldEnd
		}
		switch {
		case line < from:
			return 1
		case line < to || from == to && line == from:
			return 0
		default:
			return -1
		}
	})
	if inside {
		return i, true
	}
	if i == len(m.hunks)-1 && line == buffer.LineCount()-1 {
		h := m.hunks[i]
		from, to := h.NewStart, h.NewEnd
		if old {
			from, to = h.OldStart, h.OldEnd
		}
		if from == to && from >= buffer.LineCount() {
			return i, true
		}
	}
	return i - 1, false
}
func (m *Model) PlanHunk(index int, pose filebodyview.Reading) (filebodyview.Reading, error) {
	if !m.HasPatch() {
		return filebodyview.Reading{}, fmt.Errorf("缺少原 Git patch")
	}
	if index < 0 || index >= len(m.hunks) {
		return copyReading(pose), nil
	}
	h := m.hunks[index]
	side, buffer, line := editor.DiffNew, m.next, h.NewStart
	if pose.Diff.OldActive {
		side, buffer, line = editor.DiffOld, m.old, h.OldStart
	}
	offset := buffer.Offset(editor.Pos{Line: line})
	// Cursor movement replaces just this side's selection. Preserve its
	// folds and Find scope in the detached result.
	pose.Diff.Sides[side].Selections = nil
	next := copyReading(pose)
	next.Diff.Sides[side].Selections = []editor.Selection{{Anchor: offset, Head: offset}}
	return next, nil
}

// TextSnapshot reads the frozen text index. A snapshot exposes no mutable
// editor buffer or component state, and keeps the loaded line coordinates.
func (m *Model) TextSnapshot(target string) (editor.Snapshot, bool) {
	b, err := m.buffer(target)
	if err != nil {
		return editor.Snapshot{}, false
	}
	return b.Snapshot(), true
}
