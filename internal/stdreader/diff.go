package stdreader

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"math"
	"slices"
	"sort"
	"strings"
)

type DiffSeparator struct {
	*editor.DiffSeparator
	Hunk    *DiffHunkRange
	Section string
	Start   int
}

type projectedHunk struct {
	span    DiffHunkRange
	section string
}
type DiffState struct {
	editor.DiffState
	RenderFindBar           func(*ui.Context, ui.Element, *FindBar)
	RenderGoToLine          func(*ui.Context, ui.Element, *GoToLineBar)
	RenderSeparator         func(*ui.Context, ui.Element, *DiffSeparator)
	DynamicHunks            bool
	FixedIndicators         bool
	Viewport                ui.Rect
	ViewportScale           float32
	markerOld, markerNew    *editor.Buffer
	markerHunks             []editor.DiffHunk
	pose                    DiffReadingState
	full                    *editor.FilePatch
	headers                 []editor.PatchHunk
	visible                 editor.DiffState
	lines                   [2][]int
	ranges                  map[string]projectedHunk
	shape                   string
	bounds                  ui.Rect
	focused, focus, restore bool
	restoreScrollOnPaint    bool
	lastNativeSide          editor.DiffSide
	anchor                  *struct {
		line int
		y    float64
	}
}

// PreparedPatch is a parsed read-only patch before its first UI mount. Its
// buffers and Git hunk data belong to one component document. No editor
// gestures, selection, geometry, callbacks or viewport have been installed.
type PreparedPatch struct{ initial DiffState }

func PreparePatch(p editor.FilePatch, full bool, headers []editor.PatchHunk, oldPath, newPath string) (*PreparedPatch, error) {
	prepared := &PreparedPatch{}
	d := &prepared.initial
	if full {
		if len(headers) == 0 {
			return nil, fmt.Errorf("文件正文缺少原始 Git 标题合同")
		}
		if !d.SetFullPatch(p) {
			return nil, fmt.Errorf("文件正文缺少有效完整 Git patch 合同")
		}
		d.SetFullPatchHeaders(headers)
	} else {
		d.SetPatch(p)
	}
	d.Old.SetLanguage(editor.LanguageFor(oldPath))
	d.New.SetLanguage(editor.LanguageFor(newPath))
	return prepared, nil
}

// Mount copies only the pristine template; a previously mounted DiffState
// must never be used as a template. Each reader builds its own visible rows.
func (p *PreparedPatch) Mount() *DiffState {
	reader := p.initial
	return &reader
}

func (d *DiffState) SetPatch(p editor.FilePatch) {
	d.full = nil
	d.shape = ""
	d.headers = p.Hunks
	d.DiffState.SetPatch(p)
}
func (d *DiffState) SetFullPatch(p editor.FilePatch) bool {
	if p.Binary || len(p.Hunks) != 1 || p.Hunks[0].OldStart > 1 || p.Hunks[0].NewStart > 1 {
		return false
	}
	if !completeTextHunk(p.Hunks[0]) && !matchesReconstructedPatch(p) {
		return false
	}
	// SetPatch preserves Git's line numbering without an artificial row
	// after a final newline.
	d.DiffState.SetPatch(p)
	d.full = &p
	d.shape = ""
	return true
}

// For a single hunk spanning both files, the old text consists exactly of
// context and deletion lines. Applying it consumes each of those lines in
// order and emits exactly the context and additions. Verify that invariant
// before the editor builds the two buffers, without building them twice.
// Unusual records and EOF markers still use the original Apply check.
func completeTextHunk(h editor.PatchHunk) bool {
	old, next := 0, 0
	for _, line := range h.Lines {
		if line == "" || strings.ContainsRune(line, '\n') {
			return false
		}
		switch line[0] {
		case ' ':
			old++
			next++
		case '-':
			old++
		case '+':
			next++
		default:
			return false
		}
	}
	return old == h.OldLines && next == h.NewLines &&
		h.OldStart == min(1, old) && h.NewStart == min(1, next)
}

func matchesReconstructedPatch(p editor.FilePatch) bool {
	var old, next strings.Builder
	prev := byte(0)
	oldNL, newNL := true, true
	for _, l := range p.Hunks[0].Lines {
		if l == "" {
			continue
		}
		if l[0] == '\\' {
			if prev != '+' {
				oldNL = false
			}
			if prev != '-' {
				newNL = false
			}
			continue
		}
		prev = l[0]
		if prev != '+' {
			old.WriteString(l[1:])
			old.WriteByte('\n')
		}
		if prev != '-' {
			next.WriteString(l[1:])
			next.WriteByte('\n')
		}
	}
	a, b := old.String(), next.String()
	if !oldNL {
		a = strings.TrimSuffix(a, "\n")
	}
	if !newNL {
		b = strings.TrimSuffix(b, "\n")
	}
	applied, err := p.Apply(a)
	return err == nil && applied == b
}
func (d *DiffState) SetFullPatchHeaders(h []editor.PatchHunk) {
	d.headers = h
	d.shape = ""
}
func header(h editor.PatchHunk) string {
	s := fmt.Sprintf("@@ -%d,%d +%d,%d @@", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
	if h.Section != "" {
		s += " " + h.Section
	}
	return s
}
func (d *DiffState) HunkHeaders() []string {
	var s []string
	for _, h := range d.headers {
		s = append(s, header(h))
	}
	return s
}
func (d *DiffState) gaps() ([]DiffRegion, []DiffHunkRange) {
	if d.full == nil {
		return nil, nil
	}
	h := d.full.Hunks[0]
	opts := DiffRangeOptions{ContextLines: d.ContextLines, DynamicHunks: d.DynamicHunks, ExpandUnchanged: d.ExpandUnchanged, Revealed: d.pose.Revealed}
	return opts.Ranges(d.Hunks(), h.OldLines, h.NewLines)
}

// DiffRangeOptions contains exactly the inputs that change which original
// lines are visible. Both the UI and the reading model use this calculation.
type DiffRangeOptions struct {
	ContextLines                  int
	DynamicHunks, ExpandUnchanged bool
	Revealed                      [][2]int
}

func (o DiffRangeOptions) Ranges(changes []editor.DiffHunk, oldLines, newLines int) ([]DiffRegion, []DiffHunkRange) {
	if len(changes) == 0 {
		return nil, nil
	}
	if o.ExpandUnchanged {
		return nil, []DiffHunkRange{{Anchor: changes[0].OldStart, OldEnd: oldLines, NewEnd: newLines}}
	}
	ctx := o.ContextLines
	if ctx == 0 {
		ctx = 3
	}
	ctx = max(0, ctx)
	pa, pb := 0, 0
	var gaps []DiffRegion
	var regions []DiffHunkRange
	current := DiffHunkRange{Anchor: changes[0].OldStart}
	for i := 0; i <= len(changes); i++ {
		oa, nb := oldLines, newLines
		if i < len(changes) {
			oa, nb = changes[i].OldStart, changes[i].NewStart
		}
		n := min(oa-pa, nb-pb)
		a, z := pa, pa+n
		if i > 0 {
			a += ctx
		}
		if i < len(changes) {
			z -= ctx
		}
		for _, r := range o.Revealed {
			if r[0] <= a && r[1] >= a {
				a = r[1] + 1
			}
			if r[0] < z && r[1] >= z-1 {
				z = r[0]
			}
		}
		if z > a && (o.DynamicHunks || z-a > 1) {
			gaps = append(gaps, DiffRegion{pa, a, z - a, i == 0, i == len(changes)})
			if i > 0 {
				current.OldEnd, current.NewEnd = a, pb+a-pa
				regions = append(regions, current)
			}
			if i < len(changes) {
				current = DiffHunkRange{Anchor: changes[i].OldStart, OldStart: z, NewStart: pb + z - pa}
			}
		} else if i == len(changes) {
			current.OldEnd, current.NewEnd = oa, nb
			regions = append(regions, current)
		}
		if i < len(changes) {
			pa, pb = changes[i].OldEnd, changes[i].NewEnd
		}
	}
	// Each interior gap ends one span and starts the next. Link the spans
	// after appending, so all boundaries live in one stable allocation.
	links := slices.Clone(gaps)
	span := 0
	for i := range links {
		g := &links[i]
		if !g.First {
			regions[span].After = g
			span++
		}
		if !g.Last {
			regions[span].Before = g
		}
	}
	return gaps, regions
}
func (d *DiffState) CollapsedRegions() []DiffRegion          { g, _ := d.gaps(); return g }
func (d *DiffState) VisibleHunks() []DiffHunkRange           { _, r := d.gaps(); return r }
func (d *DiffState) ExpandRegion(start int, dir string) bool { return d.ExpandRegionAt(start, dir, "") }
func (d *DiffState) ExpandRegionAt(start int, dir, edge string) bool {
	for _, g := range d.CollapsedRegions() {
		if start != g.Start {
			continue
		}
		a, z := g.HiddenStart, g.HiddenStart+g.HiddenLines-1
		k := d.ExpansionLines
		if k < 1 {
			k = 100
		}
		switch dir {
		case "up":
			a = max(a, z-k+1)
		case "down":
			z = min(z, a+k-1)
		case "all":
		default:
			return false
		}
		line := -1
		if edge == "above" || edge == "" && dir == "up" {
			line = g.HiddenStart + g.HiddenLines
		} else if edge == "below" || edge == "" && dir == "down" {
			line = g.HiddenStart - 1
		}
		if i, ok := d.local(editor.DiffOld, line); ok && d.visible.ViewportHeight() > 0 {
			d.anchor = &struct {
				line int
				y    float64
			}{line, d.visible.LineTop(editor.DiffOld, i) - d.visible.ScrollY()}
		}
		v := append(slices.Clone(d.pose.Revealed), [2]int{a, z})
		slices.SortFunc(v, func(a, b [2]int) int { return a[0] - b[0] })
		out := v[:0]
		for _, s := range v {
			if len(out) > 0 && s[0] <= out[len(out)-1][1]+1 {
				out[len(out)-1][1] = max(out[len(out)-1][1], s[1])
			} else {
				out = append(out, s)
			}
		}
		d.pose.Revealed = out
		return true
	}
	return false
}

// Exact Git ranges alone carry a section. For many ranges, avoid scanning
// every header for every projected hunk. Preserve the first matching header.
func indexSections(headers []editor.PatchHunk, count int) func(editor.PatchHunk) string {
	key := func(h editor.PatchHunk) [4]int { return [4]int{h.OldStart, h.OldLines, h.NewStart, h.NewLines} }
	if count <= 1 || len(headers) <= 8 {
		return func(h editor.PatchHunk) string {
			for _, original := range headers {
				if key(original) == key(h) {
					return original.Section
				}
			}
			return ""
		}
	}
	sections := make(map[[4]int]string, len(headers))
	for i := len(headers) - 1; i >= 0; i-- {
		sections[key(headers[i])] = headers[i].Section
	}
	return func(h editor.PatchHunk) string { return sections[key(h)] }
}

func (d *DiffState) project() {
	key := fmt.Sprint(d.ContextLines, "/", d.DynamicHunks, "/", d.ExpandUnchanged, "/", d.pose.Revealed)
	if d.shape == key {
		return
	}
	d.shape = key
	p := *d.full
	spans := d.VisibleHunks()
	p.Hunks = make([]editor.PatchHunk, 0, len(spans))
	d.ranges = make(map[string]projectedHunk, len(spans))
	orig := d.full.Hunks[0]
	// The ranges come from the full patch. Cap reservations at the input
	// length even for inconsistent external hunk counts.
	var oldLines, newLines int
	for _, r := range spans {
		oldLines += r.OldEnd - r.OldStart
		newLines += r.NewEnd - r.NewStart
	}
	d.lines[0] = make([]int, 0, min(len(orig.Lines), max(0, oldLines)))
	d.lines[1] = make([]int, 0, min(len(orig.Lines), max(0, newLines)))
	sections := indexSections(d.headers, len(spans))
	pos := [2]int{}
	at := 0
	for _, r := range spans {
		h := editor.PatchHunk{OldStart: r.OldStart + 1, OldLines: r.OldEnd - r.OldStart, NewStart: r.NewStart + 1, NewLines: r.NewEnd - r.NewStart}
		if h.OldLines == 0 {
			h.OldStart--
		}
		if h.NewLines == 0 {
			h.NewStart--
		}
		h.Section = sections(h)
		first := -1
		for at < len(orig.Lines) {
			l := orig.Lines[at]
			if l == "" {
				at++
				continue
			}
			if l[0] == '\\' {
				// Include the EOF marker together with the preceding line.
				at++
				continue
			}
			if pos[0] >= r.OldEnd && pos[1] >= r.NewEnd {
				break
			}
			include := pos[0] >= r.OldStart && pos[1] >= r.NewStart
			if include && first < 0 {
				first = at
			}
			if l[0] != '+' {
				if include {
					d.lines[0] = append(d.lines[0], pos[0])
				}
				pos[0]++
			}
			if l[0] != '-' {
				if include {
					d.lines[1] = append(d.lines[1], pos[1])
				}
				pos[1]++
			}
			at++
		}
		if first >= 0 {
			// Both positions advance monotonically. Every line from first
			// to at belongs to this span, including trailing EOF markers.
			h.Lines = orig.Lines[first:at:at]
		}
		p.Hunks = append(p.Hunks, h)
		d.ranges[header(h)] = projectedHunk{span: r, section: h.Section}
	}
	d.visible = editor.DiffState{SplitPercent: d.visible.SplitPercent}
	d.visible.SetPatch(p)
	d.restore = true
}
func (d *DiffState) local(side editor.DiffSide, line int) (int, bool) {
	if line < 0 {
		return 0, false
	}
	if d.full == nil {
		return line, true
	}
	return slices.BinarySearch(d.lines[side], line)
}
func (d *DiffState) global(side editor.DiffSide, line int) (int, bool) {
	if d.full == nil {
		return line, true
	}
	s := d.lines[side]
	if line < 0 || line >= len(s) {
		return 0, false
	}
	return s[line], true
}
func (d *DiffState) screen() *editor.DiffState {
	if d.full != nil {
		return &d.visible
	}
	return &d.DiffState
}
func (d *DiffState) SplitWidthPercent() float32 {
	return d.screen().SplitPercent
}

func (d *DiffState) SetSplitWidthPercent(percent float32) {
	d.screen().SplitPercent = percent
}

func (d *DiffState) SnapshotReading() DiffReadingState {
	p := d.pose
	p.ExpandUnchanged = d.ExpandUnchanged
	s := d.screen()
	if d.restore || d.restoreScrollOnPaint || s.ViewportHeight() == 0 {
		return p
	}
	p.Y = s.ScrollY()
	if !d.restore && s.DraggingLines() {
		p.OldActive = s.ActiveSide() == editor.DiffOld
	}
	if r, ok := s.SelectedLines(); ok {
		a, aok := d.global(r.Side, r.Start)
		z, zok := d.global(r.Side, r.End)
		if aok && zok {
			r.Start, r.End = a, z
			p.Selected, p.HasSelection = r, true
		}
	} else {
		p.HasSelection = false
	}
	p.Sides[editor.DiffNew].Y = p.Y
	if d.Layout == editor.DiffSplit {
		p.Sides[editor.DiffOld].Y = p.Y
	}
	return p
}
func (d *DiffState) RestoreReading(p DiffReadingState) {
	d.pose = p
	d.ExpandUnchanged = p.ExpandUnchanged
	d.restore = true
}
func (d *DiffState) ReadingControl(side editor.DiffSide) ReadingControl {
	b := d.New
	if side == editor.DiffOld {
		b = d.Old
	}
	s := &State{State: editor.State{Buffer: b, ReadOnly: true}}
	s.RestoreReading(d.pose.Sides[side])
	return ReadingControl{s: s, changed: func(reveal bool) {
		d.pose.Sides[side] = s.SnapshotReading()
		d.pose.OldActive = side == editor.DiffOld
		if reveal {
			d.revealContext(side, s.CursorPos().Line)
		}
	}}
}
func (d *DiffState) Focused() bool { return d.focused }
func (d *DiffState) RequestFocus() { d.focus = true }
func (d *DiffState) ActiveSide() editor.DiffSide {
	if d.Layout == editor.DiffSplit && d.pose.OldActive {
		return editor.DiffOld
	}
	return editor.DiffNew
}
func (d *DiffState) ApplyAnchor(c *ui.Context) {
	if !d.restoreScrollOnPaint && d.anchor == nil {
		return
	}
	s := d.screen()
	if s.ViewportHeight() == 0 {
		return
	}
	before := s.ScrollY()
	if d.restoreScrollOnPaint {
		s.SetScrollY(d.pose.Y)
		d.restoreScrollOnPaint = false
	}
	if d.anchor != nil {
		if i, ok := d.local(editor.DiffOld, d.anchor.line); ok {
			d.visible.SetScrollY(d.visible.LineTop(editor.DiffOld, i) - d.anchor.y)
		}
		d.anchor = nil
	}
	if before != s.ScrollY() {
		c.Invalidate()
	}
}

// IndicatorWidth also aligns the Find and Go To docks with the native panes.
func (d *DiffState) IndicatorWidth() float32 {
	if !d.FixedIndicators {
		return 0
	}
	if d.Layout == editor.DiffSplit {
		return 22
	}
	return 12
}

func DiffView(c *ui.Context, d *DiffState) ui.Element {
	for _, side := range []editor.DiffSide{editor.DiffOld, editor.DiffNew} {
		if side == editor.DiffOld && d.Layout == editor.DiffUnified {
			continue
		}
		if p := d.pose.Sides[side]; p.FindOpen || p.GoToOpen {
			toolbar{d.RenderFindBar, d.RenderGoToLine}.render(c, d.ReadingControl(side).s, side)
		}
	}
	s := d.screen()
	if d.restore {
		d.lastNativeSide = s.ActiveSide()
	}
	if d.full != nil {
		d.project()
		s.Layout = d.Layout
		s.Wrap = d.Wrap
		s.Theme = d.Theme
		s.Indicators = d.Indicators
		s.Font = d.Font
		s.TabSize = d.TabSize
		s.LineSelection = d.LineSelection
		s.Bindings = d.Bindings
		s.LineHeight = d.LineHeight
		s.RenderAnnotation = d.RenderAnnotation
		s.Annotations = s.Annotations[:0]
		for _, a := range d.Annotations {
			if i, ok := d.local(a.Side, a.Line); ok {
				a.Line = i
				s.Annotations = append(s.Annotations, a)
			}
		}
		s.OnGutterButton = func(r editor.DiffLineRange) {
			a, ok := d.global(r.Side, r.Start)
			z, end := d.global(r.Side, r.End)
			if ok && end && d.OnGutterButton != nil {
				r.Start, r.End = a, z
				d.OnGutterButton(r)
			}
		}
	}
	if d.restore {
		p := d.pose
		r := p.Selected
		a, ok := d.local(r.Side, r.Start)
		z, end := d.local(r.Side, r.End)
		r.Start, r.End = a, z
		s.SetSelectedLines(r, p.HasSelection && ok && end)
		// The first layout establishes the scroll range. A split viewer
		// clamps a saved offset to zero until its sides have measured.
		d.restoreScrollOnPaint = p.Y > 0 && s.ViewportHeight() == 0
		s.SetScrollY(p.Y)
		d.restore = false
	}
	var prepared []viewportSeparator
	if d.RenderSeparator != nil && s.ViewportHeight() == 0 && d.Viewport.W > d.IndicatorWidth() && d.Viewport.H > 0 {
		prepared = d.prepareViewport(c, s)
	}
	if d.RenderSeparator != nil {
		s.RenderSeparator = func(c *ui.Context, e ui.Element, sep *editor.DiffSeparator) {
			if prepared != nil {
				i := slices.IndexFunc(prepared, func(row viewportSeparator) bool { return row.separator.Header == sep.Header })
				if i < 0 {
					e.Hidden(true)
					return
				}
				e.Top(prepared[i].bounds.Y)
				prepared[i].mounted = true
			}
			d.renderNativeSeparator(c, e, sep)
		}
	}
	if d.focus {
		s.Focus()
		d.focus = false
	}
	var outer, v ui.Element
	if width := d.IndicatorWidth(); width > 0 {
		// Both change tracks stay outside the horizontally scrolling editors.
		// Keep the editor's original number gutter and its input handlers.
		s.Indicators = editor.DiffNoIndicators
		outer = ui.Row(c).MinWidth(0).MinHeight(0).Clip()
		colors := changeRailColors(s.Theme, c.Theme())
		outer.Children(func() {
			ui.Box(c).Width(width).Shrink(0).FillHeight()
			v = editor.DiffView(c, s).Grow(1).MinWidth(0).FillHeight()
			ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(width).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) { d.drawChangeRail(p, r, s, colors) })
		})
		if s.Old != d.markerOld || s.New != d.markerNew {
			d.markerHunks = s.Hunks()
			d.markerOld, d.markerNew = s.Old, s.New
		}
	} else {
		v = editor.DiffView(c, s)
		outer = v
	}
	if prepared != nil {
		v.Children(func() {
			for _, row := range prepared {
				if row.mounted {
					continue
				}
				bounds := row.bounds
				box := ui.Box(c.Key("first-paint:"+row.separator.Header)).Absolute().Left(bounds.X).Top(bounds.Y).
					Size(bounds.W, bounds.H).Role(ui.RoleGroup).KeepFocus()
				d.renderNativeSeparator(c, box, row.separator)
			}
		})
	}
	if active := s.ActiveSide(); active != d.lastNativeSide {
		d.lastNativeSide = active
		d.pose.OldActive = d.Layout == editor.DiffSplit && active == editor.DiffOld
	}
	v.ObserveInput(func(event ui.InputEvent) {
		if event.Kind == ui.InputPointerDown && event.Button == 0 && d.Layout == editor.DiffSplit {
			share := s.SplitPercent
			if share <= 0 {
				share = 50
			}
			d.pose.OldActive = event.X < d.bounds.W*share/100
		}
	})
	d.focused = v.FocusWithin()
	d.bounds = v.Bounds()
	return outer.DrawOver(func(_ *ui.Painter, _ ui.Rect) { d.ApplyAnchor(c) })
}

func (d *DiffState) renderNativeSeparator(c *ui.Context, box ui.Element, sep *editor.DiffSeparator) {
	x := DiffSeparator{DiffSeparator: sep}
	if r, ok := d.ranges[sep.Header]; ok {
		x.Hunk, x.Section = &r.span, r.section
	}
	d.RenderSeparator(c, box, &x)
}

type viewportSeparator struct {
	separator *editor.DiffSeparator
	bounds    ui.Rect
	mounted   bool
}

// MyGo builds header widgets from its previous paint's layout. Prime the
// native editor for a new patch shape at the established viewport before the
// window builds any of its headers. Carry their bounds into the first live
// paint, where rebinding the text system can invalidate cached wrap metrics.
func (d *DiffState) prepareViewport(c *ui.Context, s *editor.DiffState) []viewportSeparator {
	separator, annotation := s.RenderSeparator, s.RenderAnnotation
	s.RenderAnnotation = nil
	scale := d.ViewportScale
	if scale <= 0 {
		scale = 1
	}
	width, height := d.Viewport.W-d.IndicatorWidth(), d.Viewport.H
	theme := c.Theme()
	var rows []viewportSeparator
	record := ui.NewRecorder(func(preflight *ui.Context) {
		preflight.SetTheme(theme)
		rows = make([]viewportSeparator, 0)
		s.RenderSeparator = func(_ *ui.Context, box ui.Element, sep *editor.DiffSeparator) {
			i := len(rows)
			rows = append(rows, viewportSeparator{separator: sep})
			box.Draw(func(_ *ui.Painter, bounds ui.Rect) {
				rows[i].bounds = bounds
			})
		}
		pane := editor.DiffView(preflight, s).Size(width, height)
		// Unwrapped rows need full layout, but no text or hatched spacer
		// pixels. Paint a one-point strip through the headers at the left
		// gutter or center divider. A custom split can move as the panes
		// measure their minimum widths, so leave its full paint intact.
		if !s.Wrap && !s.NoLineNumbers && !s.FitContent && width > 2 &&
			(s.Layout == editor.DiffUnified || s.SplitPercent == 0 || s.SplitPercent == 50) {
			var left float32
			if s.Layout == editor.DiffSplit {
				left = width / 2
			}
			pane.ClipInset(0, width-left-1, 0, left, 0)
		}
		pane.DrawOver(func(*ui.Painter, ui.Rect) {
			d.ApplyAnchor(preflight)
		})
	}, ui.RecorderOptions{
		Width:       int(math.Ceil(float64(width * scale))),
		Height:      int(math.Ceil(float64(height * scale))),
		Scale:       scale,
		Dark:        theme.Dark,
		Preferences: c.Preferences(),
		Locale:      c.Locale(),
		Direction:   c.Direction(),
	})
	record.Frame(0)
	if s.Wrap {
		// The pane can measure wrapped rows during its paint and request an
		// animation frame. Consume that pass before building native headers.
		record.Frame(0)
	}
	record.Close()
	s.RenderSeparator, s.RenderAnnotation = separator, annotation
	return slices.DeleteFunc(rows, func(row viewportSeparator) bool { return row.bounds.W <= 0 || row.bounds.H <= 0 })
}

// Match the editor's per-role fallback for a missing or partial Diff theme.
func changeRailColors(t *editor.Theme, window *ui.Theme) [2]ui.Color {
	var colors [2]ui.Color
	if t != nil {
		colors[editor.DiffOld], colors[editor.DiffNew] = t.Deleted, t.Added
	}
	if colors[editor.DiffOld] == (ui.Color{}) || colors[editor.DiffNew] == (ui.Color{}) {
		defaults := editor.DefaultTheme(window)
		if colors[editor.DiffOld] == (ui.Color{}) {
			colors[editor.DiffOld] = defaults.Deleted
		}
		if colors[editor.DiffNew] == (ui.Color{}) {
			colors[editor.DiffNew] = defaults.Added
		}
	}
	return colors
}

// The SDK provides the row positions including wrapped rows, separators,
// and inline comments. Only visit changed lines within the vertical clip.
func (d *DiffState) drawChangeRail(p *ui.Painter, r ui.Rect, s *editor.DiffState, colors [2]ui.Color) {
	top := s.ScrollY()
	size, spacing := s.Font.Size, s.LineHeight
	if size <= 0 {
		size = 13
	}
	if spacing <= 0 {
		spacing = 1.5
	}
	scale := p.Scale()
	height := float32(math.Round(float64(size*spacing*scale))) / scale
	p.Clip(r, 0, func() {
		for _, side := range []editor.DiffSide{editor.DiffOld, editor.DiffNew} {
			ink := colors[side]
			span := func(h editor.DiffHunk) (int, int) {
				if side == editor.DiffOld {
					return h.OldStart, h.OldEnd
				}
				return h.NewStart, h.NewEnd
			}
			first := sort.Search(len(d.markerHunks), func(i int) bool { _, end := span(d.markerHunks[i]); return s.LineTop(side, end) >= top-float64(height) })
			x := r.X + 6
			if side == editor.DiffNew && s.Layout == editor.DiffSplit {
				x += 10
			}
			for _, h := range d.markerHunks[first:] {
				start, end := span(h)
				if s.LineTop(side, start) > top+float64(r.H) {
					break
				}
				start += sort.Search(end-start, func(i int) bool { return s.LineTop(side, start+i) >= top-float64(height) })
				for line := start; line < end; line++ {
					y := float32(s.LineTop(side, line) - top)
					if y >= r.H {
						break
					}
					y += r.Y + height/2
					p.Fill(ui.Rect{X: x - 3, Y: y - 0.75, W: 6, H: 1.5}, ink, 0)
					if side == editor.DiffNew {
						p.Fill(ui.Rect{X: x - 0.75, Y: y - 3, W: 1.5, H: 6}, ink, 0)
					}
				}
			}
		}
	})
}

func (d *DiffState) OutlineLines(r editor.DiffLineRange, clip ui.Rect) LineOutline {
	s := d.screen()
	a, ok := d.local(r.Side, r.Start)
	z, end := d.local(r.Side, r.End)
	if !ok || !end {
		return LineOutline{}
	}
	top := s.LineTop(r.Side, a) - s.ScrollY()
	bottom := s.LineTop(r.Side, z+1) - s.ScrollY()
	rect := d.bounds
	if rect.W <= 0 || bottom <= top {
		return LineOutline{}
	}
	if s.Layout == editor.DiffSplit {
		ratio := s.SplitPercent / 100
		if ratio <= 0 {
			ratio = .5
		}
		w := rect.W * ratio
		if r.Side == editor.DiffOld {
			rect.W = w
		} else {
			rect.X += w
			rect.W -= w
		}
	}
	rect.Y += float32(top)
	rect.H = float32(bottom - top)
	return clipRect(rect, clip)
}

func (d *DiffState) revealContext(side editor.DiffSide, line int) {
	old := line
	if side == editor.DiffNew {
		for _, h := range d.Hunks() {
			if h.NewEnd <= line {
				old = line + h.OldEnd - h.NewEnd
			}
		}
	}
	for _, g := range d.CollapsedRegions() {
		if old < g.HiddenStart || old >= g.HiddenStart+g.HiddenLines {
			continue
		}
		a, z := g.Start, g.HiddenStart+g.HiddenLines-1
		if old-g.HiddenStart < g.HiddenLines/2 {
			z = min(z, old+max(1, d.ContextLines))
		} else {
			a = max(a, old-max(1, d.ContextLines))
			for _, h := range d.Hunks() {
				if h.OldStart > old {
					z = h.OldStart - 1
					break
				}
			}
		}
		d.pose.Revealed = append(slices.Clone(d.pose.Revealed), [2]int{a, z})
		return
	}
}
func (d *DiffState) CenterReading(side editor.DiffSide, line int) float64 {
	s := d.screen()
	i, ok := d.local(side, line)
	if !ok {
		return s.ScrollY()
	}
	return max(0, s.LineTop(side, i)-s.ViewportHeight()/2)
}

// ViewportRows reports original buffer indexes, skipping collapsed context.
// Locate the viewport in the displayed patch before translating its rows.
func (d *DiffState) ViewportRows(old bool, limit int) []int {
	if d.bounds.H <= 0 || limit < 1 {
		return nil
	}
	screen := d.screen()
	side, buf := editor.DiffNew, screen.New
	if old {
		side, buf = editor.DiffOld, screen.Old
	}
	if buf == nil {
		return nil
	}
	count := buf.LineCount()
	top := screen.ScrollY()
	start := sort.Search(count, func(i int) bool { return screen.LineTop(side, i+1) > top })
	var rows []int
	for i := start; i < count && len(rows) < limit; i++ {
		y := screen.LineTop(side, i)
		if y >= top+float64(d.bounds.H) {
			break
		}
		if row, ok := d.global(side, i); ok && screen.LineTop(side, i+1) > y {
			rows = append(rows, row)
		}
	}
	return rows
}
