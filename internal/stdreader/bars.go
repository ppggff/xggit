package stdreader

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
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
