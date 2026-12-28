package stdreader

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type ReadingOrigin struct {
	X float32
	Y float64
}
type ReadingState struct {
	Selections, FindScope                                               []editor.Selection
	X                                                                   float32
	Y                                                                   float64
	AnchorLine                                                          int
	AnchorOffset                                                        float64
	Folds                                                               [][2]int
	FindOpen, ReplaceOpen, CaseSensitive, WholeWord, Regex, InSelection bool
	Find, Replace                                                       string
	GoToOpen                                                            bool
	GoToText                                                            string
	GoToOrigin                                                          *ReadingOrigin `json:",omitempty"`
}
type DiffReadingState struct {
	Sides                         [2]ReadingState
	Y                             float64
	OldActive                     bool
	Revealed                      [][2]int
	Selected                      editor.DiffLineRange
	HasSelection, ExpandUnchanged bool
}
type State struct {
	editor.State
	pose              ReadingState
	awaitSourceOffset bool
	RenderFindBar     func(*ui.Context, ui.Element, *FindBar)
	RenderGoToLine    func(*ui.Context, ui.Element, *GoToLineBar)
	focus             bool
	bounds            ui.Rect
}

func View(c *ui.Context, s *State) ui.Element {
	s.finishSourceOffset()
	toolbar{s.RenderFindBar, s.RenderGoToLine}.render(c, s, editor.DiffNew)
	e := editor.View(c, &s.State)
	s.bounds = e.Bounds()
	if s.focus {
		e.Focus()
		s.focus = false
	}
	return e
}
func (s *State) RequestFocus() { s.focus = true }
func (s *State) SnapshotReading() ReadingState {
	r := s.pose
	r.Selections = s.Selections()
	if s.ViewportHeight() > 0 && !s.awaitSourceOffset {
		first, _ := s.VisibleLines()
		r.Y = s.ScrollY()
		r.AnchorLine = first
		r.AnchorOffset = r.Y - s.LineTop(first)
	}
	return r
}

// Read the SDK's fold starts after an explicit fold action. A detached native
// editor resolves each new range: folding moves a caret inside to the header.
// This also works before a window has laid out any lines.
func (s *State) syncFolds() {
	starts := s.Folded()
	folds := make([][2]int, 0, len(starts))
	saved := s.pose.Folds
	probe := editor.State{Buffer: s.Buffer, ReadOnly: true}
	text := s.Buffer.Snapshot()
	for _, start := range starts {
		if index, ok := slices.BinarySearchFunc(saved, start, func(r [2]int, n int) int { return r[0] - n }); ok {
			folds = append(folds, saved[index])
			continue
		}
		count := text.LineCount() - start - 1
		visible := sort.Search(count, func(i int) bool {
			probe.Unfold(start)
			off := text.LineStart(start + i + 1)
			probe.Select(off, off)
			probe.Fold(start)
			return probe.Cursor() == off
		})
		probe.Unfold(start)
		if visible > 0 {
			folds = append(folds, [2]int{start, start + visible})
		}
	}
	s.pose.Folds = folds
}

func (s *State) Run(cmd editor.Command) bool {
	switch cmd {
	case editor.UseSelectionForFind:
		if text := s.SelectedText(); text != "" {
			s.pose.Find = text
		}
		return true
	case editor.FindInSelection:
		ctl := s.ReadingControl()
		ctl.OpenFind()
		p := s.pose
		ctl.setup(p.Find, FindOptions{CaseSensitive: p.CaseSensitive, WholeWord: p.WholeWord, Regexp: p.Regex, InSelection: !p.InSelection})
		return true
	}
	ok := s.State.Run(cmd)
	if cmd == editor.FoldAll || cmd == editor.UnfoldAll {
		s.syncFolds()
	}
	return ok
}
func (s *State) Fold(line int)   { s.State.Fold(line); s.syncFolds() }
func (s *State) Unfold(line int) { s.State.Unfold(line); s.syncFolds() }

func (s *State) RestoreReading(r ReadingState) {
	s.awaitSourceOffset = false
	if r.InSelection && len(r.FindScope) == 0 {
		r.FindScope = slices.Clone(r.Selections)
	}
	s.pose = r
	if !slices.Equal(r.Selections, s.Selections()) {
		s.SetSelections(r.Selections...)
	}
	for _, l := range s.Folded() {
		s.State.Unfold(l)
	}
	for _, f := range r.Folds {
		s.State.Fold(f[0])
	}
	s.SetScrollY(r.Y)
}

// RestoreSource installs a file reading on its own editor. An explicit reveal
// takes priority. A legacy position without an anchor keeps RestoreReading's Y.
func (s *State) RestoreSource(r ReadingState, reveal bool) {
	s.RestoreReading(r)
	if reveal {
		s.SetSelections(r.Selections...)
		return
	}
	if s.ViewportHeight() > 0 || r.Y <= 0 || r.AnchorLine == 0 && r.AnchorOffset == 0 ||
		r.AnchorLine < 0 || r.AnchorLine >= s.Buffer.LineCount() ||
		r.AnchorOffset < 0 || r.AnchorOffset > r.Y {
		return
	}
	// Before the first layout the SDK interprets Y using its provisional
	// row height. Anchor to the saved line in that coordinate system so
	// the SDK keeps the same line when it learns the font and screen scale.
	for _, fold := range r.Folds {
		if fold[0] < r.AnchorLine && r.AnchorLine <= fold[1] {
			return
		}
	}
	// Even a small offset can fall into the next line when the first
	// layout measures a shorter row. Wait for the measured height before
	// applying any offset. The editor requests a frame on viewport resize.
	s.ScrollTo(r.AnchorLine)
	s.awaitSourceOffset = r.AnchorOffset > 0
}

func (s *State) finishSourceOffset() {
	if !s.awaitSourceOffset || s.ViewportHeight() <= 0 {
		return
	}
	s.awaitSourceOffset = false
	line, offset := s.pose.AnchorLine, s.pose.AnchorOffset
	top := s.LineTop(line)
	// Never override a newer scroll or walk into the next line if the
	// wrapping width changed. A subsequent restore clears the pending bit.
	if s.ScrollY() == top && offset < s.LineTop(line+1)-top {
		s.SetScrollY(top + offset)
	}
}

func (s *State) ReadingControl() ReadingControl { return ReadingControl{s: s} }

type ReadingControl struct {
	s       *State
	changed func(bool)
}
type FindOptions struct{ CaseSensitive, WholeWord, Regexp, InSelection bool }

func (c ReadingControl) SnapshotReading() ReadingState { return c.s.SnapshotReading() }
func (c ReadingControl) CursorPos() editor.Pos         { return c.s.CursorPos() }
func (c ReadingControl) LineCount() int                { return c.s.Buffer.LineCount() }
func (c ReadingControl) matches() ([]editor.Selection, error) {
	p := c.s.pose
	if p.Find == "" {
		return nil, nil
	}
	pattern := p.Find
	if !p.Regex {
		pattern = regexp.QuoteMeta(pattern)
	}
	if p.WholeWord {
		pattern = `\b(?:` + pattern + `)\b`
	}
	if !p.CaseSensitive {
		pattern = "(?i)" + pattern
	}
	rx, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	var out []editor.Selection
	for _, m := range rx.FindAllStringIndex(c.s.Buffer.String(), -1) {
		if p.InSelection && !slices.ContainsFunc(p.FindScope, func(s editor.Selection) bool { return m[0] >= s.Start() && m[1] <= s.End() }) {
			continue
		}
		out = append(out, editor.Selection{Anchor: m[0], Head: m[1]})
	}
	return out, nil
}

// FindSummaryCache belongs to one immutable buffer. Geometry and scroll
// changes do not affect matches. A new document must use a fresh cache.
type FindSummaryCache struct {
	valid          bool
	query          string
	options        FindOptions
	selection      editor.Selection
	scope          []editor.Selection
	count, current int
	message        string
}

func (p ReadingState) findOptions() FindOptions {
	return FindOptions{p.CaseSensitive, p.WholeWord, p.Regex, p.InSelection}
}

// Lookup checks the effective primary selection, query, options and scope
// against this buffer's previous summary without creating a new reader.
func (cache *FindSummaryCache) Lookup(p ReadingState, selection editor.Selection) (int, int, string, bool) {
	options := p.findOptions()
	if !cache.valid || cache.query != p.Find || cache.options != options || cache.selection != selection || !slices.Equal(cache.scope, p.FindScope) {
		return 0, -1, "", false
	}
	return cache.count, cache.current, cache.message, true
}

func (cache *FindSummaryCache) Summary(c ReadingControl) (int, int, string) {
	p := c.s.pose
	selection := c.s.Selection()
	if count, current, message, ok := cache.Lookup(p, selection); ok {
		return count, current, message
	}
	options := p.findOptions()
	count, current, err := c.findSummary()
	*cache = FindSummaryCache{valid: true, query: p.Find, options: options, selection: selection, scope: slices.Clone(p.FindScope), count: count, current: current}
	if err != nil {
		cache.message = err.Error()
	}
	return cache.count, cache.current, cache.message
}

func (c ReadingControl) findSummary() (int, int, error) {
	m, err := c.matches()
	s := c.s.Selection()
	for i, x := range m {
		if x.Start() == s.Start() && x.End() == s.End() {
			return len(m), i, err
		}
	}
	return len(m), -1, err
}
func (c ReadingControl) FindMatches() (int, int) {
	count, current, _ := c.findSummary()
	return count, current
}
func (c ReadingControl) FindError() error { _, e := c.matches(); return e }
func (c ReadingControl) publish(reveal bool) {
	if c.changed != nil {
		c.changed(reveal)
	}
}
func (c ReadingControl) OpenFind() {
	defer c.publish(false)
	c.s.pose.FindOpen = true
	c.s.pose.GoToOpen = false
	if v := c.s.SelectedText(); v != "" {
		c.s.pose.Find = v
	}
}
func (c ReadingControl) setup(q string, o FindOptions) {
	p := &c.s.pose
	p.FindOpen = true
	p.GoToOpen = false
	p.Find = q
	p.Regex = o.Regexp
	p.WholeWord = o.WholeWord
	p.CaseSensitive = o.CaseSensitive
	if o.InSelection && !p.InSelection {
		p.FindScope = c.s.Selections()
	}
	p.InSelection = o.InSelection
}
func (c ReadingControl) step(forward, include bool) {
	defer c.publish(false)
	m, _ := c.matches()
	if len(m) == 0 {
		return
	}
	s := c.s.Selection()
	i := 0
	if forward {
		for i < len(m) && (m[i].Start() < s.Start() || !include && m[i].Start() == s.Start() && s.End() == m[i].End()) {
			i++
		}
		i %= len(m)
	} else {
		i = len(m) - 1
		for i >= 0 && m[i].Start() >= s.Start() {
			i--
		}
		if i < 0 {
			i = len(m) - 1
		}
	}
	c.s.SetSelections(m[i])
}
func (c ReadingControl) EditFind(q string, o FindOptions)      { c.setup(q, o); c.step(true, true) }
func (c ReadingControl) ConfigureFind(q string, o FindOptions) { c.setup(q, o); c.step(true, false) }
func (c ReadingControl) FindNext()                             { c.step(true, false) }
func (c ReadingControl) FindPrevious()                         { c.step(false, false) }
func (c ReadingControl) CloseFind()                            { c.s.pose.FindOpen = false; c.publish(false) }
func (c ReadingControl) SelectAllFind() {
	m, _ := c.matches()
	if len(m) > 0 {
		c.s.SetSelections(m...)
	}
	c.CloseFind()
}
func (c ReadingControl) ConfigureGoTo(v *string) {
	defer c.publish(false)
	p := &c.s.pose
	p.FindOpen = false
	if !p.GoToOpen {
		p.GoToOrigin = &ReadingOrigin{Y: c.s.ScrollY()}
	}
	p.GoToOpen = true
	if v != nil {
		p.GoToText = *v
	}
}
func (c ReadingControl) GoToTarget() (editor.Pos, bool) {
	if !c.s.pose.GoToOpen {
		return editor.Pos{}, false
	}
	s := strings.TrimSpace(c.s.pose.GoToText)
	a, b, hasColumn := strings.Cut(s, ":")
	n, e := strconv.Atoi(a)
	if e != nil {
		return editor.Pos{}, false
	}
	if strings.HasPrefix(a, "+") || strings.HasPrefix(a, "-") {
		n += c.CursorPos().Line + 1
	}
	k := 1
	if hasColumn {
		k, e = strconv.Atoi(b)
	}
	if e != nil || n < 1 || n > c.LineCount() || k < 1 {
		return editor.Pos{}, false
	}
	line := c.s.Buffer.Line(n - 1)
	col := 0
	for i := 1; i < k && col < len(line); i++ {
		_, size := utf8.DecodeRuneInString(line[col:])
		col += size
	}
	return editor.Pos{Line: n - 1, Col: col}, true
}
func (c ReadingControl) ApplyGoTo() bool {
	p, ok := c.GoToTarget()
	if ok {
		c.s.GoTo(p)
		c.s.pose.GoToOpen = false
		c.s.pose.GoToOrigin = nil
		c.publish(true)
	}
	return ok
}
func (c ReadingControl) CloseGoTo() {
	defer c.publish(false)
	c.s.pose.GoToOpen = false
	if o := c.s.pose.GoToOrigin; o != nil {
		c.s.SetScrollY(o.Y)
	}
	c.s.pose.GoToOrigin = nil
}

type LineOutline struct {
	Bounds   ui.Rect
	Complete bool
}

func clipRect(r, clip ui.Rect) LineOutline {
	x := max(r.X, clip.X)
	y := max(r.Y, clip.Y)
	w := min(r.X+r.W, clip.X+clip.W) - x
	h := min(r.Y+r.H, clip.Y+clip.H) - y
	if w <= 0 || h <= 0 {
		return LineOutline{}
	}
	return LineOutline{ui.Rect{X: x, Y: y, W: w, H: h}, w == r.W && h == r.H}
}
func (s *State) OutlineLines(first, last int, clip ui.Rect) LineOutline {
	if first < 0 || last < first || last >= s.Buffer.LineCount() {
		return LineOutline{}
	}
	t := s.Buffer.Snapshot()
	a, ok := s.Rect(t.LineStart(first))
	b, end := s.Rect(t.LineEnd(last))
	if !ok || !end {
		return LineOutline{}
	}
	r := s.bounds
	return clipRect(ui.Rect{X: r.X + s.TextX(), Y: r.Y + a.Y, W: r.W - s.TextX(), H: b.Y + b.H - a.Y}, clip)
}

type DiffRegion struct {
	Start       int  `json:"start"`
	HiddenStart int  `json:"hiddenStart"`
	HiddenLines int  `json:"hiddenLines"`
	First       bool `json:"first"`
	Last        bool `json:"last"`
}
type DiffHunkRange struct {
	Anchor   int         `json:"anchor"`
	OldStart int         `json:"oldStart"`
	OldEnd   int         `json:"oldEnd"`
	NewStart int         `json:"newStart"`
	NewEnd   int         `json:"newEnd"`
	Before   *DiffRegion `json:"before,omitempty"`
	After    *DiffRegion `json:"after,omitempty"`
}

func (h DiffHunkRange) Header(section string) string {
	span := func(a, b int) string {
		if b == a {
			return fmt.Sprintf("%d,0", a)
		}
		if b-a == 1 {
			return fmt.Sprint(a + 1)
		}
		return fmt.Sprintf("%d,%d", a+1, b-a)
	}
	s := "@@ -" + span(h.OldStart, h.OldEnd) + " +" + span(h.NewStart, h.NewEnd) + " @@"
	if section != "" {
		s += " " + section
	}
	return s
}
