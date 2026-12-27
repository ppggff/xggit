package body

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

// ReaderRequest addresses an installed reader. An omitted line opens the
// field; an explicit empty line edits it.
type ReaderRequest struct {
	Address
	Scope           string  `json:"scope,omitempty"`
	Source          string  `json:"source,omitempty"`
	Target          string  `json:"target,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Folds           string  `json:"folds,omitempty"`
	Line            *string `json:"line,omitempty"`
	Query           *string `json:"query,omitempty"`
	CaseSensitive   *bool   `json:"caseSensitive,omitempty"`
	WholeWord       *bool   `json:"wholeWord,omitempty"`
	Regexp          *bool   `json:"regexp,omitempty"`
	InSelection     *bool   `json:"inSelection,omitempty"`
}

type ReaderSummary struct {
	Scope, Source, Side, Identity, Mode, StateKey string
	FindOpen, GoToOpen                            bool
	LineCount                                     int
}

var ReaderFact = cmdkernel.NewFact[ReaderSummary](190, "reader")

// Reader is a snapshot of one mounted side. A text outside a page uses the
// same controls but has an independent identity and publication guard.
type Reader struct {
	Address  ReaderRequest
	Identity string
	Guard    cmdkernel.Guard
	File     *filereading.Model
	Options  filereading.DiffOptions
	Pose     filebodyview.Reading
	Text     *readingcontrol.Text
	Reading  stdreader.ReadingState
}

type ReaderUpdate struct {
	Pose              filebodyview.Reading
	Reading           stdreader.ReadingState
	Reveal, FocusText bool
	Focus             string
}

type readerEdit struct {
	request       ReaderRequest
	file          *filereading.Model
	text          *readingcontrol.Text
	beforeKey     string
	guard         cmdkernel.Guard
	before, after cmdkernel.Target
	next          ReaderUpdate
	failure       error
}

func (r ReaderRequest) Control() readingcontrol.Request {
	v := readingcontrol.Request{Mode: r.Mode, Direction: r.Direction, Folds: r.Folds, HasLine: r.Line != nil, HasProjection: r.ProjectionToken != "", AllowFolds: r.Scope == "definition" || r.Scope == "command-output" || r.Scope == "page" && r.Target == "source", Query: r.Query, CaseSensitive: r.CaseSensitive, WholeWord: r.WholeWord, Regexp: r.Regexp, InSelection: r.InSelection}
	if r.Line != nil {
		v.Line = *r.Line
	}
	return v
}

func (r Reader) Summary(reading stdreader.ReadingState, lines int, mode string) *ReaderSummary {
	reading.X, reading.Y, reading.AnchorLine, reading.AnchorOffset = 0, 0, 0, 0
	reading.GoToOrigin = nil
	return &ReaderSummary{Scope: r.Address.Scope, Source: r.Address.Source, Side: r.Address.Target, Identity: r.Identity, Mode: mode, StateKey: cmdkernel.Key(reading), FindOpen: reading.FindOpen, GoToOpen: reading.GoToOpen, LineCount: lines}
}
func (r Reader) target(reading stdreader.ReadingState, lines int, mode string) cmdkernel.Target {
	return cmdkernel.Target{Owner: r.Guard.Owner, Facts: cmdkernel.Facts{ReaderFact.Of(r.Summary(reading, lines, mode))}}
}

func (r ReaderRequest) delivery(failed bool) ReaderUpdate {
	var u ReaderUpdate
	if !failed {
		switch r.Mode {
		case "find.selection", "find", "find.edit", "find.move", "find.all", "goto.apply":
			u.Reveal = true
		}
		switch r.Mode {
		case "find.close", "find.all", "goto.close", "goto.apply":
			u.FocusText = true
		}
	}
	if (r.Mode == "find.selection" || r.Mode == "find.open" || r.Mode == "find") && r.Query == nil && r.CaseSensitive == nil && r.WholeWord == nil && r.Regexp == nil && r.InSelection == nil || r.Mode == "goto" && r.Line == nil {
		u.Focus = strings.TrimSuffix(strings.TrimSuffix(r.Mode, ".selection"), ".open")
	}
	return u
}

func prepareReader(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	if r.Target == "" {
		r.Target = "source"
	}
	current, err := h.Document().Reader(r, true)
	if err != nil {
		return nil, err
	}
	v := &readerEdit{request: current.Address, guard: current.Guard, file: current.File, text: current.Text}
	v.request.ProjectionToken = current.Identity
	control := r.Control()
	switch {
	case current.File != nil:
		before := current.Pose
		after, err := current.File.PlanReader(r.Target, control, before, current.Options)
		if err != nil && !(r.Mode == "goto.apply" && r.Line != nil && cmdkernel.Key(before) != cmdkernel.Key(after)) {
			return nil, err
		}
		v.failure = err
		from, err := current.File.ReaderView(r.Target, before)
		if err != nil {
			return nil, err
		}
		to, err := current.File.ReaderView(r.Target, after)
		if err != nil {
			return nil, err
		}
		v.before, v.after = current.target(from.Reading, from.LineCount, r.Mode), current.target(to.Reading, to.LineCount, r.Mode)
		v.next = r.delivery(v.failure != nil)
		v.next.Pose = after
	case current.Text != nil:
		before := current.Reading
		after, err := current.Text.Plan(before, control)
		v.beforeKey = cmdkernel.Key(before)
		if err != nil && !(r.Mode == "goto.apply" && r.Line != nil && v.beforeKey != cmdkernel.Key(after)) {
			return nil, err
		}
		v.failure = err
		from, to := current.Text.View(before), current.Text.View(after)
		v.before, v.after = current.target(from.Reading, from.LineCount, r.Mode), current.target(to.Reading, to.LineCount, r.Mode)
		v.next = r.delivery(err != nil)
		v.next.Reading = after
	default:
		return nil, fmt.Errorf("阅读处理器缺少必要正文合同")
	}
	return v, nil
}
func (v *readerEdit) Start(Host) (feature.Start, error) {
	return feature.Start{Guard: v.guard, Target: v.after, Release: func() { *v = readerEdit{} }}, nil
}
func (v *readerEdit) Apply(h Host, e *cmdexec.Execution) error {
	m, err := h.Document().Reader(v.request, false)
	if err != nil {
		return err
	}
	if v.file != nil {
		if m.File != v.file {
			return fmt.Errorf("文件阅读模型已替换")
		}
	} else if m.Text != v.text || cmdkernel.Key(m.Reading) != v.beforeKey {
		return fmt.Errorf("文本阅读状态已变化")
	}
	failure := v.failure
	err = e.Kernel.CommitGuard(v.guard, m.Guard, []cmdkernel.Effect{{Kind: "reader.changed", Before: v.before, After: v.after}}, func() cmdkernel.StateToken {
		h.Document().InstallReader(m.Address, v.next)
		return h.StateToken()
	})
	if err != nil {
		return err
	}
	return failure
}

func prepareContentFind(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	r.Scope = "page"
	r.Mode = "find"
	return prepareReader(h, r)
}
func prepareContentFindMove(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	r.Scope = "page"
	r.Mode = "find.move"
	return prepareReader(h, r)
}
func prepareContentFindClose(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	r.Scope = "page"
	r.Mode = "find.close"
	return prepareReader(h, r)
}
func prepareContentGoto(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	r.Scope = "page"
	r.Mode = "goto"
	return prepareReader(h, r)
}
func prepareContentGotoApply(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	r.Scope = "page"
	r.Mode = "goto.apply"
	return prepareReader(h, r)
}
func prepareContentGotoClose(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	r.Scope = "page"
	r.Mode = "goto.close"
	return prepareReader(h, r)
}
func prepareDiagnosticsFind(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	r.Scope, r.Target = "diagnostic", "source"
	r.Mode = "find"
	return prepareReader(h, r)
}
func prepareDiagnosticsFindMove(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	r.Scope, r.Target = "diagnostic", "source"
	r.Mode = "find.move"
	return prepareReader(h, r)
}
func prepareDiagnosticsFindClose(h Host, r ReaderRequest) (feature.Intent[Host], error) {
	r.Scope, r.Target = "diagnostic", "source"
	r.Mode = "find.close"
	return prepareReader(h, r)
}

// ContentStatus describes the visible document, independently of native reader
// lifetimes. A panel disables a command without hiding the observed text.
type ContentStatus struct {
	DocumentPath                             string
	State                                    State
	Path                                     string
	Preview                                  int
	Hidden, Pending, Covered, Busy, Markdown bool
}

func (v ContentStatus) Ready() bool {
	return v.Path != "" && !v.Hidden && !v.Pending && !v.Busy && v.State.module == nil && !v.State.large &&
		(v.Preview == 1 && v.State.model.HasSource() || v.Preview == 0 && v.State.model.HasPatch())
}
func (v ContentStatus) Reason() string {
	if v.Covered {
		return "请先关闭当前面板"
	}
	if !v.Ready() {
		return "请先打开已加载的文本源码或 Diff"
	}
	return ""
}
