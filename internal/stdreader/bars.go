package stdreader

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"regexp/syntax"
)

type FindBar struct {
	control ReadingControl
	Side    editor.DiffSide
}

func (f *FindBar) Query() *string       { return &f.control.s.pose.Find }
func (f *FindBar) CaseSensitive() *bool { return &f.control.s.pose.CaseSensitive }
func (f *FindBar) InSelection() *bool   { return &f.control.s.pose.InSelection }
func (f *FindBar) WholeWord() *bool     { return &f.control.s.pose.WholeWord }
func (f *FindBar) Regexp() *bool        { return &f.control.s.pose.Regex }
func (f *FindBar) Status() string {
	n, i := f.control.FindMatches()
	return fmt.Sprintf("%d / %d", i+1, n)
}

// Feedback computes the match summary only once per paint and keeps the
// original parse diagnostic available even in a narrow toolbar.
func (f *FindBar) Feedback(invalid, missing, none string) (label, tip string, bad bool) {
	n, i, err := f.control.findSummary()
	if err != nil {
		if e, ok := err.(*syntax.Error); ok && e.Code == syntax.ErrMissingBracket {
			invalid = missing
		}
		return invalid, err.Error(), true
	}
	if n == 0 && *f.Query() != "" {
		return none, none, false
	}
	label = fmt.Sprintf("%d / %d", i+1, n)
	return label, label, false
}

type GoToLineBar struct {
	control ReadingControl
	Side    editor.DiffSide
}

func (g *GoToLineBar) Text() *string      { return &g.control.s.pose.GoToText }
func (g *GoToLineBar) LineCount() int     { return g.control.LineCount() }
func (g *GoToLineBar) Cursor() editor.Pos { return g.control.CursorPos() }

// GoTo uses the reader's own parser, including relative and line:column forms.
func (g *GoToLineBar) Status(normal, invalid string) (string, bool) {
	if *g.Text() != "" {
		if _, ok := g.control.GoToTarget(); !ok {
			return fmt.Sprintf(invalid, g.LineCount()), false
		}
	}
	pos := g.Cursor()
	return fmt.Sprintf(normal, pos.Line+1, pos.Col+1, g.LineCount()), true
}

type toolbar struct {
	RenderFindBar  func(*ui.Context, ui.Element, *FindBar)
	RenderGoToLine func(*ui.Context, ui.Element, *GoToLineBar)
}

func (t toolbar) render(c *ui.Context, s *State, side editor.DiffSide) {
	if s.pose.FindOpen && t.RenderFindBar != nil {
		t.RenderFindBar(c, ui.Box(c.Key(fmt.Sprintf("find-anchor/%d", side))).Size(0, 0), &FindBar{s.ReadingControl(), side})
	}
	if s.pose.GoToOpen && t.RenderGoToLine != nil {
		t.RenderGoToLine(c, ui.Box(c.Key(fmt.Sprintf("goto-anchor/%d", side))).Size(0, 0), &GoToLineBar{s.ReadingControl(), side})
	}
}
