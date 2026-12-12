// Package filereading owns file reading business values. Native editor States
// are short-lived calculation engines; only filebodyui retains UI components.
package filereading

import "xggit/internal/stdreader"

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/filebodyview"
	"xggit/internal/readingcontrol"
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
	cacheKey string
	cache    DiffView
	find     [3]stdreader.FindSummaryCache
	document filebodyview.Document
	reading  filebodyview.Reading
	// Frozen text indexes are derived from the immutable document. No method
	// exposes or edits these buffers, and no native State/handle is retained.
	source, old, next *editor.Buffer
	hunks             []editor.DiffHunk
	added, deleted    int
}

func copyReading(reading filebodyview.Reading) filebodyview.Reading {
	return filebodyview.New(filebodyview.Values{}, filebodyview.Options{}, reading, filebodyview.Document{}).Reading()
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
		d, err := m.diff(DiffOptions{ContextLines: 3, ExpansionLines: 20})
		if err != nil {
			return nil, err
		}
		m.old, m.next = d.Old, d.New
		m.hunks = d.Hunks()
		m.added, m.deleted = d.Stats()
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
	next.cache = cloneDiffView(m.cache)
	return &next
}
func (m *Model) Document() filebodyview.Document { return m.document }
func (m *Model) HasSource() bool                 { return m != nil && m.source != nil }
func (m *Model) HasPatch() bool                  { return m != nil && m.old != nil && m.next != nil }
func (m *Model) Reading() filebodyview.Reading   { return copyReading(m.reading) }

// Install is a value installation, with no Find/GoTo/focus or execution replay.
func (m *Model) Install(value filebodyview.Reading) { m.reading = copyReading(value) }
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
func (m *Model) ReaderView(target string, pose filebodyview.Reading) (View, error) {
	buffer, err := m.buffer(target)
	if err != nil {
		return View{}, err
	}
	state := &stdreader.State{State: editor.State{Buffer: buffer, ReadOnly: true}}
	state.RestoreReading(sideReading(pose, target))
	control := state.ReadingControl()
	result := View{LineCount: control.LineCount(), Cursor: control.CursorPos(), Current: -1}
	if control.SnapshotReading().FindOpen {
		index := 0 // source, old, new use different immutable buffers.
		switch target {
		case "old":
			index = 1
		case "new":
			index = 2
		}
		result.Matches, result.Current, result.FindError = m.find[index].Summary(control)
	}
	result.Reading = state.SnapshotReading()
	result.GoTo, result.HasGoTo = control.GoToTarget()
	return result, nil
}
func (m *Model) PlanReader(target string, request readingcontrol.Request, pose filebodyview.Reading, options DiffOptions) (filebodyview.Reading, error) {
	buffer, err := m.buffer(target)
	if err != nil {
		return filebodyview.Reading{}, err
	}
	state := &stdreader.State{State: editor.State{Buffer: buffer, ReadOnly: true}}
	state.RestoreReading(sideReading(pose, target))
	err = readingcontrol.Apply(state.ReadingControl(), state, request)
	after := copyReading(pose)
	putSide(&after, target, state.SnapshotReading())
	if err == nil && target != "source" && reveals(request.Mode) {
		m.revealLine(&after, target, buffer.Snapshot().LineOf(state.Selections()[len(state.Selections())-1].Head), options)
	}
	return after, err
}
func reveals(mode string) bool {
	return mode == "find.selection" || mode == "find" || mode == "find.edit" || mode == "find.move" || mode == "find.all" || mode == "goto.apply"
}
func (m *Model) diff(options DiffOptions) (*stdreader.DiffState, error) {
	patch, ok := m.document.Patch()
	if !ok {
		return nil, fmt.Errorf("缺少原 Git patch")
	}
	d := &stdreader.DiffState{DiffState: editor.DiffState{Layout: editor.DiffLayout(options.Layout), ContextLines: options.ContextLines, ExpansionLines: options.ExpansionLines}}
	d.DynamicHunks = options.Dynamic
	if m.document.Values().FullPatch {
		headers := m.document.Headers()
		if len(headers) == 0 || !d.SetFullPatch(patch) {
			return nil, fmt.Errorf("缺少完整 Git patch 合同")
		}
		d.SetFullPatchHeaders(headers)
	} else {
		d.SetPatch(patch)
	}
	return d, nil
}
func (m *Model) DiffView(pose filebodyview.Reading, options DiffOptions) (DiffView, error) {
	key := fmt.Sprint(options.ContextLines, ":", options.Dynamic, ":", pose.Diff.ExpandUnchanged, ":", pose.Diff.Revealed)
	if m.cacheKey != key {
		d, err := m.diff(options)
		if err != nil {
			return DiffView{}, err
		}
		d.RestoreReading(pose.Diff)
		m.cache = DiffView{Regions: d.CollapsedRegions(), Visible: d.VisibleHunks(), Headers: d.HunkHeaders(), Added: m.added, Deleted: m.deleted}
		m.cacheKey = key
	}
	result := cloneDiffView(m.cache)
	result.Current, result.Inside = m.currentHunk(pose, options.Layout)
	return result, nil
}
func (m *Model) Hunks() []editor.DiffHunk { return slices.Clone(m.hunks) }
func (m *Model) Stats() (int, int)        { return m.added, m.deleted }
func cloneDiffView(value DiffView) DiffView {
	value.Regions = slices.Clone(value.Regions)
	value.Visible = slices.Clone(value.Visible)
	value.Headers = slices.Clone(value.Headers)
	for i := range value.Visible {
		if v := value.Visible[i].Before; v != nil {
			copy := *v
			value.Visible[i].Before = &copy
		}
		if v := value.Visible[i].After; v != nil {
			copy := *v
			value.Visible[i].After = &copy
		}
	}
	return value
}
func (m *Model) currentHunk(pose filebodyview.Reading, layout int) (int, bool) {
	old := pose.Diff.OldActive && layout == 0
	reading := pose.Diff.Sides[1]
	buffer := m.next
	if old {
		reading, buffer = pose.Diff.Sides[0], m.old
	}
	if buffer == nil {
		return -1, false
	}
	offset := 0
	if len(reading.Selections) > 0 {
		offset = reading.Selections[len(reading.Selections)-1].Head
	}
	line := buffer.Snapshot().LineOf(max(0, min(offset, buffer.Len())))
	preceding := -1
	for i, h := range m.hunks {
		from, to := h.NewStart, h.NewEnd
		if old {
			from, to = h.OldStart, h.OldEnd
		}
		if from <= line && line < to || from == to && from == line {
			return i, true
		}
		if i == len(m.hunks)-1 && line == buffer.LineCount()-1 && from == to && from >= buffer.LineCount() {
			return i, true
		}
		if from <= line {
			preceding = i
		}
	}
	return preceding, false
}
func (m *Model) PlanHunk(index int, pose filebodyview.Reading, options DiffOptions) (filebodyview.Reading, error) {
	d, err := m.diff(options)
	if err != nil {
		return filebodyview.Reading{}, err
	}
	d.RestoreReading(pose.Diff)
	d.GoToHunk(index)
	next := copyReading(pose)
	next.Diff = d.SnapshotReading()
	return next, nil
}
