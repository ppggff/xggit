package collaborationui

import "xggit/internal/stdwidgets"

import (
	"maps"
	"strings"
	"xggit/internal/collaborationview"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
)

const virtualDiscussionThreshold = collaborationview.WindowedThreshold

type discussionMode uint8

const (
	discussionUndecided discussionMode = iota
	discussionComplete
	discussionWindowed
)

type discussionRowKind uint8

const (
	discussionInset discussionRowKind = iota
	discussionPrelude
	discussionReferenceHeader
	discussionReference
	discussionHeader
	discussionComment
	discussionTodo
	discussionComposer
	discussionEmpty
)

type discussionRow struct {
	key, id     string
	thread      int
	kind        discussionRowKind
	depth       int
	lines       uint64
	top, bottom float32
}

type discussionRows struct {
	rows                                     []discussionRow
	indices                                  map[string]int
	comments                                 map[string]collaboration.Comment
	children                                 map[string][]string
	descendants                              map[string]int
	generation                               uint64
	locationRevision                         uint64
	collapsed                                map[string]bool
	selected, draft, publish, parent, target string
	expanded, hasLabel                       bool
	preludeBody                              string
}

func matchesComposer(m Model, th collaboration.Thread, id string) bool {
	if _, readOnly := m.WorkingOrigins[th.ID]; readOnly {
		return false
	}
	return m.Publish == "comment.reply" && (m.Draft.Parent == id ||
		m.Draft.Parent == "" && m.Draft.Target == th.ID && id == th.Root) ||
		m.Publish == "comment.edit" && m.Draft.Target == id
}

func (plan *discussionRows) update(m Model) bool {
	hasLabel := !m.Compact && m.Label != ""
	if plan.rows != nil && plan.generation == m.DiscussionGeneration && plan.expanded == m.Expanded &&
		plan.locationRevision == m.WorkingLocationRevision &&
		plan.hasLabel == hasLabel && plan.selected == m.Selected && plan.draft == m.Draft.DraftID &&
		plan.publish == m.Publish && plan.parent == m.Draft.Parent && plan.target == m.Draft.Target &&
		maps.Equal(plan.collapsed, m.Collapsed) {
		return false
	}
	*plan = discussionRows{
		indices: map[string]int{}, descendants: map[string]int{}, generation: m.DiscussionGeneration,
		locationRevision: m.WorkingLocationRevision,
		collapsed:        maps.Clone(m.Collapsed), expanded: m.Expanded, hasLabel: hasLabel, selected: m.Selected,
		preludeBody: discussionPreludeBody(m),
		draft:       m.Draft.DraftID, publish: m.Publish, parent: m.Draft.Parent, target: m.Draft.Target,
	}
	add := func(row discussionRow) {
		plan.indices[row.key] = len(plan.rows)
		plan.rows = append(plan.rows, row)
	}
	add(discussionRow{kind: discussionInset, key: "top"})
	if hasLabel || plan.preludeBody != "" {
		add(discussionRow{kind: discussionPrelude, key: "prelude"})
	}
	if hasTodoReferences(m) {
		add(discussionRow{kind: discussionReferenceHeader, key: "references"})
		for i, item := range m.TodoReferences {
			add(discussionRow{kind: discussionReference, key: "reference/" + item.ID, thread: i})
		}
	}
	add(discussionRow{kind: discussionHeader, key: "header", top: 6, bottom: 3})
	if m.Expanded {
		plan.comments, plan.children = commentTree(m.Comments)
		composer := false
		seen := make(map[string]bool, len(m.Comments))
		counter := commentRenderer{children: plan.children}
		var walk func(int, string, int, uint64)
		walk = func(thread int, id string, depth int, lines uint64) {
			if _, exists := plan.comments[id]; !exists || seen[id] || depth > 32 {
				return
			}
			seen[id] = true
			composer = composer || matchesComposer(m, m.Threads[thread], id)
			add(discussionRow{kind: discussionComment, key: "comment/" + id, id: id, thread: thread, depth: depth, lines: lines})
			children := plan.children[id]
			if m.Collapsed[id] {
				plan.descendants[id] = counter.descendants(id, map[string]bool{})
				return
			}
			for i, child := range children {
				continuation := lines
				if i < len(children)-1 {
					continuation |= uint64(1) << depth
				}
				walk(thread, child, depth+1, continuation)
			}
		}
		for i, th := range m.Threads {
			start := len(plan.rows)
			walk(i, th.Root, 0, 0)
			for _, id := range th.TodoIDs {
				if id != m.Selected {
					add(discussionRow{kind: discussionTodo, key: "todo/" + th.ID + "/" + id, id: id})
				}
			}
			if start < len(plan.rows) {
				plan.rows[start].top = 1
				plan.rows[len(plan.rows)-1].bottom = 1
			}
		}
		if !composer && m.Publish != "" {
			add(discussionRow{kind: discussionComposer, key: "composer/" + m.Draft.DraftID, top: 3})
		}
		if len(m.Threads) == 0 && !(m.Compact && m.Publish != "") {
			add(discussionRow{kind: discussionEmpty, key: "empty"})
		}
	}
	plan.rows[len(plan.rows)-1].bottom += 3
	add(discussionRow{kind: discussionInset, key: "bottom"})
	return true
}

func (plan *discussionRows) restore(position collaboration.DiscussionPosition, previous []discussionRow) stdwidgets.ListPosition {
	if row, ok := plan.indices[position.RowKey]; ok {
		return stdwidgets.ListPosition{Row: row, Offset: position.Offset}
	}
	if id, comment := strings.CutPrefix(position.RowKey, "comment/"); comment {
		for range 33 {
			node, exists := plan.comments[id]
			if !exists || node.Parent == "" {
				break
			}
			id = node.Parent
			if row, visible := plan.indices["comment/"+id]; visible {
				return stdwidgets.ListPosition{Row: row}
			}
		}
	}
	if len(previous) != 0 {
		start := min(max(0, position.Ordinal), len(previous)-1)
		for i := start + 1; i < len(previous); i++ {
			if row, ok := plan.indices[previous[i].key]; ok {
				return stdwidgets.ListPosition{Row: row}
			}
		}
		for i := start - 1; i >= 0; i-- {
			if row, ok := plan.indices[previous[i].key]; ok {
				return stdwidgets.ListPosition{Row: row}
			}
		}
	}
	return stdwidgets.ListPosition{Row: min(max(0, position.Ordinal), len(plan.rows)-1)}
}

type discussionListState struct {
	list     ui.ListState
	anchor   stdwidgets.ListAnchor
	plan     discussionRows
	reported collaboration.DiscussionPosition
}

func renderWindowedDiscussion(c *ui.Context, root ui.Element, m Model, input *InputRuntime, inlineHeight *float32) ([]Action, collaboration.DiscussionPosition) {
	state := ui.Local(root, "discussion-list/"+m.PanelKey, func() discussionListState { return discussionListState{} })
	r := commentRenderer{model: m, inputRuntime: input}
	plan := &state.plan
	previous := plan.rows
	wasExpanded := plan.expanded
	changed := plan.update(m)
	reading := m.DiscussionReading
	if !m.Expanded {
		// A folded component does not overwrite the last expanded reading position.
		state.reported = collaboration.DiscussionPosition{}
	} else if changed || state.reported != reading {
		pos := state.anchor.Position()
		if wasExpanded && state.reported == reading && pos.Row < len(previous) && pos.Row >= 0 {
			reading = collaboration.DiscussionPosition{RowKey: previous[pos.Row].key, Offset: max(0, pos.Offset), Ordinal: pos.Row}
		}
		state.anchor.Restore(&state.list, plan.restore(reading, previous))
	}
	r.comments, r.children, r.foldCounts = plan.comments, plan.children, plan.descendants
	state.list.Key = func(i int) any { return plan.rows[i].key }
	list := ui.List(c.Key("windowed-discussion/"+m.PanelKey), &state.list, len(plan.rows), func(i int) {
		state.anchor.Row(c, i)
		row := plan.rows[i]
		if row.kind == discussionInset {
			ui.Box(c).Height(discussionOuterInset)
			return
		}
		if row.kind == discussionPrelude {
			ui.Column(c).FillWidth().MinWidth(0).Children(func() { r.prelude(c, plan.preludeBody) })
			return
		}
		if row.kind == discussionReferenceHeader || row.kind == discussionReference {
			ui.Column(c).FillWidth().MinWidth(0).Children(func() {
				if row.kind == discussionReferenceHeader {
					r.actions = append(r.actions, renderReferenceHeader(c, m)...)
				} else {
					r.actions = append(r.actions, renderTodoReference(c, m, row.thread)...)
				}
			})
			return
		}
		first, last := row.kind == discussionHeader, i == len(plan.rows)-2
		ui.Column(c).FillWidth().MinWidth(0).Padding(row.top, 8, row.bottom, 8).
			Draw(func(p *ui.Painter, rect ui.Rect) { drawDiscussionFrame(p, rect, c.Theme().Border, first, last) }).
			Children(func() {
				switch row.kind {
				case discussionHeader:
					r.header(c)
				case discussionComment:
					inset := threadInset(m)
					ui.Column(c).FillWidth().MinWidth(0).Padding(0, 0, 0, inset+float32(row.depth)*commentReplyIndent).
						Draw(func(p *ui.Painter, rect ui.Rect) {
							rect.X += inset
							drawReplyGuides(p, rect, c.Theme().Border, row.depth, row.lines, row.top, row.bottom)
						}).
						Children(func() { r.comment(c.Key(row.id), m.Threads[row.thread], plan.comments[row.id], plan.children[row.id]) })
				case discussionTodo:
					r.linkedTodo(c, row.id)
				case discussionComposer:
					r.actions = append(r.actions, renderComposer(c, m, input)...)
				case discussionEmpty:
					ui.Text(c, m.Text("暂无评论")).FontSize(11).TextColor(c.Theme().TextMuted)
				}
			})
	}).FillWidth().Padding(0, 10).Gap(0).Label(m.Text("评论列表"))
	if inlineHeight == nil {
		list.Grow(1).MinHeight(0)
	} else {
		// Measure at the real width independently of the current annotation
		// slot, whose height is updated by the Diff on the next frame.
		list.MinHeight(0).MaxHeight(inlineDiscussionMaxHeight).Shrink(0).
			Draw(func(_ *ui.Painter, r ui.Rect) {
				if r.H != *inlineHeight {
					*inlineHeight = r.H
					c.Invalidate()
				}
			})
	}
	state.anchor.Track(c, &state.list, list)
	if inlineHeight != nil && m.Expanded {
		state.anchor.ContainVerticalScroll(root)
	}
	state.list.Visible() // Request a frame when layout moves the visible rows.
	if m.Expanded {
		p := state.anchor.Position()
		if p.Row >= 0 && p.Row < len(plan.rows) {
			reading = collaboration.DiscussionPosition{RowKey: plan.rows[p.Row].key, Offset: max(0, p.Offset), Ordinal: p.Row}
		}
		state.reported = reading
	}
	return r.actions, reading
}

func drawDiscussionFrame(p *ui.Painter, r ui.Rect, color ui.Color, first, last bool) {
	var path ui.Path
	l, t, right, bottom := r.X+.5, r.Y, r.X+r.W-.5, r.Y+r.H
	topInset, bottomInset := float32(0), float32(0)
	if first {
		topInset = 3
		t += .5
	}
	if last {
		bottomInset = 3
		bottom -= .5
	}
	path.MoveTo(l, bottom-bottomInset)
	path.LineTo(l, t+topInset)
	if first {
		path.QuadTo(l, t, l+3, t)
		path.LineTo(right-3, t)
		path.QuadTo(right, t, right, t+topInset)
	} else {
		path.MoveTo(right, t)
	}
	path.LineTo(right, bottom-bottomInset)
	if last {
		path.QuadTo(right, bottom, right-3, bottom)
		path.LineTo(l+3, bottom)
		path.QuadTo(l, bottom, l, bottom-bottomInset)
	}
	p.StrokePath(&path, 1, color)
}

func drawReplyGuides(p *ui.Painter, r ui.Rect, color ui.Color, depth int, lines uint64, top, bottom float32) {
	if depth == 0 {
		return
	}
	const elbow = 4
	center := r.Y + commentIconSize/2
	var path ui.Path
	for i := range depth {
		left := r.X + float32(i)*commentReplyIndent
		x := left + commentIconSize/2
		last := i == depth-1
		if lines&(uint64(1)<<i) != 0 {
			path.MoveTo(x, r.Y-top)
			path.LineTo(x, r.Y+r.H+bottom)
		} else if last {
			path.MoveTo(x, r.Y-top)
			path.LineTo(x, center-elbow)
		}
		if last {
			path.MoveTo(x, center-elbow)
			path.QuadTo(x, center, x+elbow, center)
			path.LineTo(left+commentReplyIndent-replyGuideGap, center)
		}
	}
	color.A = uint8(float32(color.A) * 0.9)
	p.StrokePath(&path, 1, color)
}
