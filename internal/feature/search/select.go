package search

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
	errSelection  = errors.New("结果选择已变化，请重新查询")
)

// The application has used Repository and Page of each request to find the page.
type SelectRequest struct {
	Mode            string                   `json:"mode,omitempty"`
	Path            string                   `json:"path,omitempty"`
	Line            string                   `json:"line,omitempty"`
	Repository      string                   `json:"repository,omitempty"`
	Page            string                   `json:"page,omitempty"`
	ProjectionToken string                   `json:"projectionToken,omitempty"`
	SelectionToken  string                   `json:"selectionToken,omitempty"`
	Cursor          string                   `json:"cursor,omitempty"`
	First           string                   `json:"first,omitempty"`
	Last            string                   `json:"last,omitempty"`
	Operation       string                   `json:"operation,omitempty"`
	Ranges          []cmdexec.SelectionRange `json:"ranges,omitempty"`
	Reveal          *bool                    `json:"reveal,omitempty"`
}

// StepRequest goes to the next match, or to the previous one.
type StepRequest struct {
	Previous                        bool
	ProjectionToken, SelectionToken string
}

// Named finds the match that a command names, or the one under the cursor.
func (s State) Named(path, line string) (int, error) {
	if path == "" && line == "" {
		if _, ok := s.Selected(); ok {
			return s.row, nil
		}
		return -1, fmt.Errorf("请先选择搜索结果")
	}
	if path == "" || line == "" {
		return -1, fmt.Errorf("请同时指定结果路径和行号")
	}
	n, err := strconv.Atoi(line)
	if err != nil || n < 1 {
		return -1, fmt.Errorf("请输入有效的行号")
	}
	for i, hit := range s.results.hits {
		if hit.Path == path && hit.Line == n {
			return i, nil
		}
	}
	return -1, fmt.Errorf("此路径和行号不在当前搜索结果中")
}

// chosenBy is where a request puts the cursor and which rows it selects.
func (s State) chosenBy(args SelectRequest) (row int, rows []int, err error) {
	mode := args.Mode
	if mode == "" {
		mode = "replace"
	}
	switch {
	case mode != "replace" && mode != "toggle" && (args.Path != "" || args.Line != ""):
		return -1, nil, fmt.Errorf("此选择方式不接受结果路径和行号")
	case mode != "range" && (args.First != "" || args.Last != "" || args.Operation != ""):
		return -1, nil, fmt.Errorf("此选择方式不接受单个结果区间")
	case mode != "ranges" && args.Ranges != nil:
		return -1, nil, fmt.Errorf("此选择方式不接受结果区间数组")
	case (mode == "all" || mode == "range" || mode == "ranges") && args.ProjectionToken == "":
		return -1, nil, fmt.Errorf("批量选择需要结果列表版本")
	}
	row = s.row
	chosen := make([]bool, len(s.results.hits))
	for _, i := range s.chosen.Sorted() {
		chosen[i] = true
	}
	switch mode {
	case "replace", "toggle":
		if args.Path == "" || args.Line == "" {
			return -1, nil, fmt.Errorf("请同时指定结果路径和行号")
		}
		if row, err = s.Named(args.Path, args.Line); err != nil {
			return -1, nil, err
		}
		if mode == "replace" {
			clear(chosen)
		}
		chosen[row] = !chosen[row]
	case "all":
		for i := range chosen {
			chosen[i] = true
		}
	case "clear":
		clear(chosen)
	case "range", "ranges":
		ranges := args.Ranges
		if mode == "range" {
			ranges = []cmdexec.SelectionRange{{First: args.First, Last: args.Last, Operation: args.Operation}}
		}
		if len(ranges) == 0 {
			return -1, nil, fmt.Errorf("请指定结果区间")
		}
		for _, r := range ranges {
			if err := mark(chosen, r); err != nil {
				return -1, nil, err
			}
		}
	default:
		return -1, nil, fmt.Errorf("结果选择方式无效")
	}
	if args.Cursor != "" {
		if row, err = numbered(args.Cursor, len(chosen)); err != nil {
			return -1, nil, err
		}
	}
	for i, on := range chosen {
		if on {
			rows = append(rows, i)
		}
	}
	return row, rows, nil
}

func mark(chosen []bool, r cmdexec.SelectionRange) error {
	first, err := numbered(r.First, len(chosen))
	if err != nil {
		return err
	}
	last, err := numbered(r.Last, len(chosen))
	if err != nil {
		return err
	}
	switch r.Operation {
	case "", "replace":
		clear(chosen)
	case "add", "remove":
	default:
		return fmt.Errorf("结果区间操作无效")
	}
	for i := min(first, last); i <= max(first, last); i++ {
		chosen[i] = r.Operation != "remove"
	}
	return nil
}

func numbered(value string, count int) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > count {
		return -1, fmt.Errorf("请输入当前结果列表内的行序号")
	}
	return n - 1, nil
}

func (s State) stepped(previous bool) (int, []int) {
	row := s.row + 1
	if previous {
		row = s.row - 1
	}
	row = max(0, min(len(s.results.hits)-1, row))
	return row, []int{row}
}

// selecting is one command that selects matches and may scroll to one.
type selecting struct {
	h             PageHost
	command       string
	page          Page
	guard         cmdkernel.Guard
	row           int
	rows          []int
	reveal        bool
	before, after feature.SelectionSummary
}

func selectMatches(h PageHost, args SelectRequest) (feature.Intent[PageHost], error) {
	return prepareSelecting(h, "search.select", args.ProjectionToken, args.SelectionToken, args.Reveal, func(s State) (int, []int, error) { return s.chosenBy(args) })
}

// Step prepares search.navigate for a page of results. The application has the
// same command go through a search of the history.
func Step(h PageHost, args StepRequest) (feature.Intent[PageHost], error) {
	return prepareSelecting(h, "search.navigate", args.ProjectionToken, args.SelectionToken, nil, func(s State) (int, []int, error) {
		row, rows := s.stepped(args.Previous)
		return row, rows, nil
	})
}

func prepareSelecting(h PageHost, command, list, selection string, reveal *bool, pick func(State) (int, []int, error)) (feature.Intent[PageHost], error) {
	p := h.Page()
	if p.Unavailable {
		return nil, errRepository
	}
	if reason := p.Blocked(); reason != "" {
		return nil, errors.New(reason)
	}
	if err := p.asked(list, selection); err != nil {
		return nil, err
	}
	row, rows, err := pick(p.State)
	if err != nil {
		return nil, err
	}
	if v, ok := p.State.unreadAt(p.Revision, row); ok && !v.Known() && !p.Window {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	return &selecting{h: h, command: command, page: p, row: row, rows: rows, reveal: reveal == nil || *reveal, before: p.State.Summary(p.Revision), after: p.State.summary(p.Revision, row, rows)}, nil
}

// asked refuses a request that was made of another list or selection.
func (p Page) asked(list, selection string) error {
	if list != "" && list != p.List {
		return fmt.Errorf("结果列表已变化，请重新查询")
	}
	if selection != "" && selection != p.Selection {
		return errSelection
	}
	return nil
}

func (v *selecting) Start(h PageHost) (feature.Start, error) {
	location, guard := h.Place()
	v.guard = guard
	return feature.ReadingStart(v.command, location, guard, feature.SelectionFact.Of(&v.after)), nil
}

// TaskGuard lets the file around a match arrive while the cursor is still on it.
func (v *selecting) TaskGuard(generation uint64) cmdkernel.Guard {
	now := v.h.Page()
	_, live := v.h.Place()
	if v.h.Closing() || !v.guard.Matches(live) || now.List != v.page.List || now.State.Row() != v.row {
		return feature.Gone()
	}
	live.Requests = []cmdkernel.RequestFence{{Lane: "search-context", Generation: generation}}
	return live
}

func (v *selecting) Apply(h PageHost, e *cmdexec.Execution) error {
	now := h.Page()
	_, guard := h.Place()
	if !v.guard.Matches(guard) || now.List != v.page.List || now.Selection != v.page.Selection {
		return errSelection
	}
	if _, unread := now.State.unreadAt(now.Revision, v.row); unread || v.row != now.State.Row() {
		h.StopOpening()
	}
	next := now.State
	if v.before != v.after {
		next = next.WithSelection(v.row, v.rows)
		target := func(selected *feature.SelectionSummary) cmdkernel.Target {
			return cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{feature.SelectionFact.Of(selected)}}
		}
		if h.Commit(e, []cmdkernel.Effect{{Kind: "search.selection.applied", Before: target(&v.before), After: target(&v.after)}}, func() { h.SetState(next) }) != nil {
			return fmt.Errorf("结果选择已失效")
		}
	}
	v.rows = nil // can be long, and the finished command is kept
	if v.reveal {
		// Scrolling alone is not reported.
		h.SetState(next.RevealedTo(v.row))
	}
	h.ReadNearby(e)
	return nil
}

var table = feature.Table{Command: "search.columns", Name: "搜索", Kind: "search-columns", Columns: Columns}

func arrangeColumns(h PageHost, args feature.ColumnsRequest) (feature.Intent[PageHost], error) {
	p := h.Page()
	_, waiting := p.State.Waiting()
	switch {
	case p.Unavailable:
		return nil, errRepository
	case p.Restoring:
		return nil, fmt.Errorf("请等待页面恢复完成")
	case waiting:
		return nil, fmt.Errorf("请等待搜索恢复完成")
	case !p.Open:
		return nil, fmt.Errorf("当前页面不支持搜索列布局")
	}
	return feature.Arrange(h, table, args)
}

// AsksToSelect reports whether the form of search.select shows an argument in a
// mode.
func AsksToSelect(argument, mode string) bool {
	switch argument {
	case "path", "line":
		return mode == "" || mode == "replace" || mode == "toggle"
	case "first", "last", "operation":
		return mode == "range"
	case "ranges":
		return mode == "ranges"
	}
	return true
}
