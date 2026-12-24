package app

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

type resultSelectionSummary struct {
	Kind          string `json:"kind"`
	Revision      string `json:"revision,omitempty"`
	Path          string `json:"path,omitempty"`
	Line          int    `json:"line"`
	Commit        string `json:"commit,omitempty"`
	Index         int    `json:"index"`
	Count         int    `json:"count"`
	SelectedCount int    `json:"selectedCount"`
	SelectionKey  string `json:"selectionKey,omitempty"`
}

var resultSelectionFact = cmdkernel.NewFact[resultSelectionSummary](300, "resultSelection")

// Model selection is never bound to a native table; only its candidate is.
type resultSelected struct {
	members  map[int]struct{}
	revision uint64
}

func (s *resultSelected) Has(i int) bool { _, ok := s.members[i]; return ok }
func (s *resultSelected) Len() int       { return len(s.members) }
func (s *resultSelected) All() iter.Seq[int] {
	keys := make([]int, 0, len(s.members))
	for i := range s.members {
		keys = append(keys, i)
	}
	slices.Sort(keys)
	return func(yield func(int) bool) {
		for _, i := range keys {
			if !yield(i) {
				return
			}
		}
	}
}
func (s *resultSelected) Add(i int) {
	if !s.Has(i) {
		if s.members == nil {
			s.members = map[int]struct{}{}
		}
		s.members[i] = struct{}{}
		s.revision++
	}
}
func (s *resultSelected) Remove(i int) {
	if s.Has(i) {
		delete(s.members, i)
		s.revision++
	}
}
func (s *resultSelected) Clear() {
	if len(s.members) > 0 {
		clear(s.members)
		s.revision++
	}
}
func (s *resultSelected) replace(ids []int) {
	if len(ids) == s.Len() {
		same := true
		for _, i := range ids {
			same = same && s.Has(i)
		}
		if same {
			return
		}
	}
	s.members = make(map[int]struct{}, len(ids))
	for _, i := range ids {
		s.members[i] = struct{}{}
	}
	s.revision++
}

type resultSelectionIntent struct {
	projection, beforeToken string
	before, after           resultSelectionSummary
	rows                    []int // Released at publication, not retained in the completed cache.
	row                     int
	reveal                  bool
}

func resultSelectionCommand(id string) bool {
	return id == "blame.select" || id == "blame.move" || id == "search.select" || id == "search.navigate"
}
func selectedResultRows(p *page) []int {
	out := make([]int, 0, p.matchSelected.Len())
	for i := range p.matches {
		if p.matchSelected.Has(i) {
			out = append(out, i)
		}
	}
	return out
}
func resultSelectionValue(p *page, row int, ids []int) resultSelectionSummary {
	v := resultSelectionSummary{Kind: string(p.kind), Revision: p.sourceRev}
	if p.kind == pagekind.Blame {
		lines := p.blame.Lines()
		v.Path, v.Count = p.currentPath, len(lines)
		if row >= 0 && row < len(lines) {
			v.Line, v.Commit, v.Index, v.SelectedCount = lines[row].Line, lines[row].OID, row+1, 1
		}
	} else {
		v.Kind, v.Count, v.SelectedCount = "code", len(p.matches), len(ids)
		if row >= 0 && row < len(p.matches) {
			v.Path, v.Line, v.Index = p.matches[row].Path, p.matches[row].Line, row+1
		}
		h := sha256.New()
		var buf [8]byte
		for _, i := range ids {
			m := p.matches[i]
			binary.LittleEndian.PutUint64(buf[:], uint64(len(m.Path)))
			h.Write(buf[:])
			h.Write([]byte(m.Path))
			binary.LittleEndian.PutUint64(buf[:], uint64(m.Line))
			h.Write(buf[:])
		}
		v.SelectionKey = fmt.Sprintf("%x", h.Sum(nil))
	}
	return v
}
func prepareResultSelection(id string, args cmdexec.Args, s *session, p *page) (*resultSelectionIntent, error) {
	if !resultSelectionCommand(id) {
		return nil, nil
	}
	if reason := resultPageDisabled(s, p, id); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if id == "search.navigate" && hasHistory(p) {
		return nil, nil
	}
	projection, token := resultProjectionToken(p), resultSelectionToken(p)
	if args.ProjectionToken != "" && args.ProjectionToken != projection {
		return nil, fmt.Errorf("结果列表已变化，请重新查询")
	}
	if args.SelectionToken != "" && args.SelectionToken != token {
		return nil, fmt.Errorf("结果选择已变化，请重新查询")
	}
	v := &resultSelectionIntent{projection: projection, beforeToken: token, row: p.matchRow, reveal: args.Reveal == nil || *args.Reveal}
	if p.kind == pagekind.Blame {
		v.row = p.blame.Row()
		if id == "blame.select" {
			row, err := blameRowForLine(p, args.Line)
			if err != nil {
				return nil, err
			}
			v.row = row
		} else {
			switch args.Direction {
			case "next":
				v.row++
			case "previous":
				v.row--
			case "first":
				v.row = 0
			case "last":
				v.row = len(p.blame.Lines()) - 1
			case "previous-commit":
				v.row = p.blame.GroupRow(-1)
			case "next-commit":
				v.row = p.blame.GroupRow(1)
			}
			if p.blame.Row() < 0 {
				v.row = 0
			}
			v.row = max(0, min(len(p.blame.Lines())-1, v.row))
		}
		if args.Target != "" && args.Target != p.blame.Lines()[v.row].OID {
			return nil, fmt.Errorf("Blame 行的提交已变化，请重新查询")
		}
		v.before, v.after = resultSelectionValue(p, p.blame.Row(), nil), resultSelectionValue(p, v.row, nil)
		return v, nil
	}
	ids := selectedResultRows(p)
	v.before = resultSelectionValue(p, p.matchRow, ids)
	if id == "search.navigate" {
		delta := 1
		if args.Direction == "previous" {
			delta = -1
		}
		v.row = p.matchRow + delta
		if p.matchRow < 0 {
			v.row = 0
		}
		v.row = max(0, min(len(p.matches)-1, v.row))
		v.rows = []int{v.row}
	} else {
		mode := args.Mode
		if mode == "" {
			mode = "replace"
		}
		if err := prepareResultRows(p, args, mode, v, ids); err != nil {
			return nil, err
		}
	}
	v.after = resultSelectionValue(p, v.row, v.rows)
	return v, nil
}
func resultRowIndex(value string, count int) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > count {
		return -1, fmt.Errorf("请输入当前结果列表内的行序号")
	}
	return n - 1, nil
}
func prepareResultRows(p *page, args cmdexec.Args, mode string, v *resultSelectionIntent, ids []int) error {
	if mode != "replace" && mode != "toggle" && (args.Path != "" || args.Line != "") {
		return fmt.Errorf("此选择方式不接受结果路径和行号")
	}
	if mode != "range" && (args.First != "" || args.Last != "" || args.Operation != "") {
		return fmt.Errorf("此选择方式不接受单个结果区间")
	}
	if mode != "ranges" && args.Ranges != nil {
		return fmt.Errorf("此选择方式不接受结果区间数组")
	}
	if (mode == "all" || mode == "range" || mode == "ranges") && args.ProjectionToken == "" {
		return fmt.Errorf("批量选择需要结果列表版本")
	}
	chosen := make([]bool, len(p.matches))
	for _, i := range ids {
		chosen[i] = true
	}
	switch mode {
	case "replace", "toggle":
		if args.Path == "" || args.Line == "" {
			return fmt.Errorf("请同时指定结果路径和行号")
		}
		row, err := searchRowForTarget(p, args)
		if err != nil {
			return err
		}
		v.row = row
		if mode == "replace" {
			clear(chosen)
			chosen[row] = true
		} else {
			chosen[row] = !chosen[row]
		}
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
			return fmt.Errorf("请指定结果区间")
		}
		for _, r := range ranges {
			first, err := resultRowIndex(r.First, len(chosen))
			if err != nil {
				return err
			}
			last, err := resultRowIndex(r.Last, len(chosen))
			if err != nil {
				return err
			}
			op := r.Operation
			if op == "" {
				op = "replace"
			}
			if op != "replace" && op != "add" && op != "remove" {
				return fmt.Errorf("结果区间操作无效")
			}
			if op == "replace" {
				clear(chosen)
			}
			for i := min(first, last); i <= max(first, last); i++ {
				chosen[i] = op != "remove"
			}
		}
	default:
		return fmt.Errorf("结果选择方式无效")
	}
	if args.Cursor != "" {
		row, err := resultRowIndex(args.Cursor, len(chosen))
		if err != nil {
			return err
		}
		v.row = row
	}
	for i, on := range chosen {
		if on {
			v.rows = append(v.rows, i)
		}
	}
	return nil
}
func (v *resultSelectionIntent) matches(p *page) bool {
	if p == nil || resultProjectionToken(p) != v.projection {
		return false
	}
	if p.kind == pagekind.Search {
		return p.matchRow == v.row
	}
	return p.blame.Row() == v.row
}
func (v *resultSelectionIntent) needsContext(p *page) bool {
	return p.kind == pagekind.Search && v.row >= 0 && v.row < len(p.matches) && p.searchReading.row != v.row && !(p.sourceRev != "WORKTREE" && p.searchReading.path == p.matches[v.row].Path && p.searchReading.lines != nil)
}
func (a *App) applyResultSelection(l *readLifecycleIntent) error {
	v, p := l.result, l.origin
	if !l.guard.Matches(a.liveOpenPageGuard(l.owner, p)) || v.projection != resultProjectionToken(p) || v.beforeToken != resultSelectionToken(p) {
		return fmt.Errorf("结果选择已变化，请重新查询")
	}
	if p.kind == pagekind.Blame && v.row != p.blame.Row() {
		for _, e := range a.commands.executions {
			if opensFromBlame(e, p) {
				a.cancelLocationExecution(e, "superseded", "Blame selection changed")
			}
		}
	}
	if p.kind == pagekind.Search && (v.row != p.matchRow || v.row != p.searchReading.row) {
		p.fileJob.Stop()
		p.fileJob.Err = ""
	}
	if v.before != v.after || p.kind == pagekind.Blame && v.reveal {
		kind := "search.selection.applied"
		if p.kind == pagekind.Blame {
			kind = "blame.selection.applied"
			if v.before == v.after {
				kind = "reading.navigation.requested"
			}
		}
		if !a.publishReadModel(a.commands.active, kind, cmdkernel.Target{Facts: cmdkernel.Facts{resultSelectionFact.Of(&v.before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{resultSelectionFact.Of(&v.after)}}, func() {
			if p.kind == pagekind.Blame {
				p.blame.Select(v.row)
				if v.reveal {
					requestBlameReveal(p, v.row)
				}
			} else {
				p.matchRow = v.row
				p.matchSelected.replace(v.rows)
			}
		}) {
			return fmt.Errorf("结果选择已失效")
		}
	}
	v.rows = nil
	if v.reveal {
		if p.kind != pagekind.Blame {
			requestSearchReveal(p, v.row)
		}
	}
	if p.kind == pagekind.Search {
		a.searchContext(p)
	}
	return nil
}

// Candidate operations use the same compact ranges as history selection, but
// their endpoints are 1-based result indexes guarded by projectionToken.
func resultSelectionDefinition() commandDefinition {
	str := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	return commandDefinition{contract: contract(availableResult, stateHistory, feature.ResultSelection), handler: handleReadLifecycle, admission: feature.AdmitResolved, undo: undoNone, UICommandSpec: UICommandSpec{ID: "search.select", Title: "选择代码搜索结果", Parameters: []feature.Parameter{
		{Name: "mode", Title: "选择方式", Type: "string", Enum: []string{"replace", "all", "clear", "toggle", "range", "ranges"}},
		str("path", "文件路径"), str("line", "行号"), str("repository", "仓库 ID"), str("page", "页面 ID"), str("projectionToken", "结果列表版本"), str("selectionToken", "结果选集版本"), str("cursor", "光标行序号"), str("first", "起点行序号"), str("last", "终点行序号"),
		{Name: "operation", Title: "区间操作", Type: "string", Enum: []string{"replace", "add", "remove"}},
		{Name: "ranges", Title: "区间操作数组", Type: "object[]", Fields: []feature.Parameter{str("first", "起点行序号"), str("last", "终点行序号"), {Name: "operation", Title: "区间操作", Type: "string", Enum: []string{"replace", "add", "remove"}}}},
		{Name: "reveal", Title: "滚动到所选行", Type: "boolean"},
	}}, repository: true, page: true, async: true, action: "search-navigation"}
}
func resultSelectionFormField(mode, name string) bool {
	if mode == "" {
		mode = "replace"
	}
	switch name {
	case "path", "line":
		return mode == "replace" || mode == "toggle"
	case "first", "last", "operation":
		return mode == "range"
	case "ranges":
		return mode == "ranges"
	}
	return true
}
