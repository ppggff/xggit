package blame

import (
	"errors"
	"fmt"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

var (
	errRepository = errors.New("仓库暂不可用，请重试")
	errCommit     = errors.New("Blame 行的提交已变化，请重新查询")
	errSelection  = errors.New("结果选择已变化，请重新查询")
)

// The application has used Repository and Page of each request to find the page.
type SelectRequest struct {
	Line            string `json:"line"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	SelectionToken  string `json:"selectionToken,omitempty"`
	Target          string `json:"target,omitempty"`
	Reveal          *bool  `json:"reveal,omitempty"`
}

type MoveRequest struct {
	Direction       string `json:"direction,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	SelectionToken  string `json:"selectionToken,omitempty"`
	Reveal          *bool  `json:"reveal,omitempty"`
}

type OpenRequest struct {
	Line       string `json:"line,omitempty"`
	Page       string `json:"page,omitempty"`
	Repository string `json:"repository,omitempty"`
	Target     string `json:"target,omitempty"`
}

// named finds the line that a command names, or the selected one.
func (s State) named(line string) (int, error) {
	if line == "" {
		if _, ok := s.Selected(); ok {
			return s.row, nil
		}
		return -1, fmt.Errorf("请先选择 Blame 行")
	}
	n, err := strconv.Atoi(line)
	if err != nil || n < 1 {
		return -1, fmt.Errorf("请输入有效的行号")
	}
	if row, ok := s.RowOf(n); ok {
		return row, nil
	}
	return -1, fmt.Errorf("该行号不在当前 Blame 中")
}

func (s State) moved(direction string) int {
	row, last := s.row, len(s.content.lines)-1
	// Absolute destinations do not depend on the previous cursor.
	switch direction {
	case "first":
		return 0
	case "last":
		return max(0, last)
	}
	if row < 0 {
		return 0
	}
	switch direction {
	case "next":
		row++
	case "previous":
		row--
	case "previous-commit":
		row = s.GroupRow(-1)
	case "next-commit":
		row = s.GroupRow(1)
	}
	return max(0, min(last, row))
}

// FormValues are what the form of a command starts with.
func (s State) FormValues(command string) map[string]string {
	v := map[string]string{}
	if line, ok := s.Selected(); ok {
		v["line"] = strconv.Itoa(line.Line)
	}
	switch command {
	case "blame.move":
		v["direction"], v["reveal"] = "next", "true"
	case "blame.select":
		v["reveal"] = "true"
	}
	return v
}

// selecting is one command that selects a line and may scroll to it.
type selecting struct {
	command       string
	page          Page
	guard         cmdkernel.Guard
	row           int
	reveal        bool
	before, after feature.SelectionSummary
}

func selectLine(h Host, args SelectRequest) (feature.Intent[Host], error) {
	return prepareSelecting(h, "blame.select", args.ProjectionToken, args.SelectionToken, args.Reveal, func(s State) (int, error) {
		row, err := s.named(args.Line)
		if err == nil && args.Target != "" && args.Target != s.content.lines[row].OID {
			err = errCommit
		}
		return row, err
	})
}

func moveSelection(h Host, args MoveRequest) (feature.Intent[Host], error) {
	return prepareSelecting(h, "blame.move", args.ProjectionToken, args.SelectionToken, args.Reveal, func(s State) (int, error) {
		return s.moved(args.Direction), nil
	})
}

func prepareSelecting(h Host, command, lines, chosen string, reveal *bool, find func(State) (int, error)) (feature.Intent[Host], error) {
	p := h.Page()
	if p.Unavailable {
		return nil, errRepository
	}
	if reason := p.blocked(); reason != "" {
		return nil, errors.New(reason)
	}
	if lines != "" && lines != p.Lines {
		return nil, fmt.Errorf("结果列表已变化，请重新查询")
	}
	if chosen != "" && chosen != p.Selection {
		return nil, errSelection
	}
	row, err := find(p.State)
	if err != nil {
		return nil, err
	}
	return &selecting{command: command, page: p, row: row, reveal: reveal == nil || *reveal, before: summary(p, p.State.Row()), after: summary(p, row)}, nil
}

func (v *selecting) Start(h Host) (feature.Start, error) {
	location, guard := h.Place()
	v.guard = guard
	return feature.ReadingStart(v.command, location, guard, feature.SelectionFact.Of(&v.after)), nil
}

func (v *selecting) Apply(h Host, e *cmdexec.Execution) error {
	now := h.Page()
	_, guard := h.Place()
	if !v.guard.Matches(guard) || now.Lines != v.page.Lines || now.Selection != v.page.Selection {
		return errSelection
	}
	kind := "blame.selection.applied"
	if v.before == v.after {
		if !v.reveal {
			return nil
		}
		kind = "reading.navigation.requested"
	}
	target := func(selected *feature.SelectionSummary) cmdkernel.Target {
		return cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.SelectionFact.Of(selected)}}
	}
	next := now.State.WithRow(v.row)
	if v.reveal {
		next = next.RevealedTo(v.row)
	}
	if h.Commit(e, []cmdkernel.Effect{{Kind: kind, Before: target(&v.before), After: target(&v.after)}}, func() { h.SetState(next) }) != nil {
		return fmt.Errorf("结果选择已失效")
	}
	if v.row != now.State.Row() {
		h.StopOpening()
	}
	return nil
}

// openOrigin shows the commit that a line comes from, and selects the line.
func openOrigin(h Host, args OpenRequest) (feature.Locate, error) {
	p := h.Page()
	if !p.Open {
		return feature.Locate{}, fmt.Errorf("目标页面已关闭或不支持此阅读操作")
	}
	if p.Unavailable || p.Reading {
		return feature.Locate{}, fmt.Errorf("请等待读取完成")
	}
	row, err := p.State.named(args.Line)
	if err != nil {
		return feature.Locate{}, err
	}
	line := p.State.content.lines[row]
	if !Navigable(line.OID) {
		return feature.Locate{}, fmt.Errorf("该行尚无可定位的提交")
	}
	if args.Target != "" && args.Target != line.OID {
		return feature.Locate{}, errCommit
	}
	if !p.Window {
		return feature.Locate{}, fmt.Errorf("此命令需要应用窗口")
	}
	_, guard := h.Place()
	after := cmdkernel.Target{Owner: guard.Owner, Path: p.Path, Revision: p.Revision, Line: line.Line, ObjectIDs: []string{line.OID}}
	before := after.Clone()
	before.Line, before.ObjectIDs = p.State.SelectedLine(), nil
	if selected, ok := p.State.Selected(); ok {
		before.ObjectIDs = []string{selected.OID}
	}
	return feature.Locate{
		Commit: line.OID, Target: after,
		Live: func() bool {
			now := h.Page()
			lines := now.State.content.lines
			return now.Revision == p.Revision && now.Path == p.Path && now.Read == p.Read && row < len(lines) && lines[row].OID == line.OID && lines[row].Line == line.Line
		},
		Effects: []cmdkernel.Effect{{Kind: "blame.line.selected", Before: before, After: after}},
		Install: func() { h.SetState(h.Page().State.WithRow(row)) },
	}, nil
}

var table = feature.Table{Command: "blame.columns", Name: "Blame", Kind: "blame-columns", Columns: Columns}

func arrangeColumns(h Host, args feature.ColumnsRequest) (feature.Intent[Host], error) {
	switch p := h.Page(); {
	case p.Unavailable:
		return nil, errRepository
	case p.Unfinished:
		return nil, fmt.Errorf("请等待页面恢复完成")
	case !p.Open:
		return nil, fmt.Errorf("当前页面不支持Blame列布局")
	}
	return feature.Arrange(h, table, args)
}
