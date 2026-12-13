// Package commandui owns command-console widgets and its private native text
// editors. Writable command state, definitions, executions and stores stay Core.
package commandui

import "xggit/internal/stdreader"

import (
	"github.com/egoist/mygo/ui"

	"xggit/internal/commandview"
	"xggit/internal/viewui"
)

type ReaderIntent struct {
	Mode, Query, Line, Direction, Option string
	HasQuery, HasLine, Enabled           bool
}
type Action struct {
	DraftToken                                                                    string
	Kind                                                                          commandview.ActionKind
	Scene, Token, Identity, Lifetime, Name, Value, Target, Mode, Revision, Source string
	Enabled                                                                       bool
	Reader                                                                        ReaderIntent
}
type Input struct {
	Key     string
	Element ui.Element
}
type BodyReading struct {
	InputVersion             uint64
	Identity, Lifetime, Text string
	ReadingVersion           uint64
	Reading                  stdreader.ReadingState
	Focused, Edited          bool
}
type Report struct {
	Actions                                  []Action
	Inputs                                   []Input
	Body                                     BodyReading
	HasBody                                  bool
	PanelReading, ListReading, DetailReading commandview.Reading
	FocusConsumed                            uint64
	FocusIdentity                            string
}
type nativeReader struct {
	lastWidth, lastHeight                    float32
	foundVisible                             bool
	foundAt                                  int
	binding                                  readerFrame
	editor                                   *stdreader.State
	acceptedText                             string
	readingVersion, resetSerial, focusSerial uint64
	identity                                 string
	mount                                    string
	composing                                bool
}
type pane struct {
	wide                                      bool
	visibleSelection, keepSelection           string
	revealed                                  uint64
	scrollVersion, listVersion, detailVersion uint64
	frame                                     commandview.Snapshot
	report                                    Report
	focus                                     viewui.FocusGroup
	scroll, list, details                     ui.ScrollState
	scene                                     string
	readers                                   map[string]*nativeReader
}
type Runtime struct{ panel, library pane }

func New() *Runtime { return &Runtime{} }
func (r *pane) icon(c *ui.Context, name string) ui.Element {
	icon := r.frame.Icon(name)
	return ui.Icon(c, icon.Image).TextColor(icon.Color)
}
func (r *pane) drain() Report { report := r.report; r.report = Report{}; return report }
