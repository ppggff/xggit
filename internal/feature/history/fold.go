package history

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
	"xggit/internal/stdwidgets"
)

// Detached counts and identity, never the fold map, graph or an Undo payload.
type GraphSummary struct {
	CollapsedCount int    `json:"collapsedCount"`
	VisibleCount   int    `json:"visibleCount"`
	HiddenCount    int    `json:"hiddenCount"`
	FoldsKey       string `json:"foldsKey"`
	Cursor         string `json:"cursor,omitempty"`
	CursorVisible  bool   `json:"cursorVisible"`
}

var GraphFact = cmdkernel.NewFact[GraphSummary](270, "graph")

func foldsKey(folds map[string]bool) (string, int) {
	ids := make([]string, 0, len(folds))
	for id, on := range folds {
		if on {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(ids, "\x00")))), len(ids)
}

func (s State) GraphSummary() GraphSummary {
	key, count := foldsKey(s.folds)
	return GraphSummary{CollapsedCount: count, VisibleCount: s.Visible(), HiddenCount: s.Len() - s.Visible(), FoldsKey: key, Cursor: s.Cursor(), CursorVisible: s.Row() >= 0 && s.Row() < s.Visible()}
}

type Fold struct {
	projection, foldsKey, hidden string
}

func FoldField(mode, key string) bool {
	return key != "target" || mode == "collapse" || mode == "expand"
}

func (s State) PrepareFold(args FoldRequest, projection string, comparing bool) (*Fold, error) {

	if args.ProjectionToken != "" && args.ProjectionToken != projection {
		return nil, fmt.Errorf("历史图已变化，请重新查询")
	}
	switch args.Mode {
	case "reveal":
		if args.Target != "" || s.HiddenCursor() == "" || s.Row() >= 0 || comparing || !s.Selected().Has(s.HiddenCursor()) {
			return nil, fmt.Errorf("当前选择未折叠")
		}
	case "collapse-all", "expand-all":
		if args.Target != "" {
			return nil, fmt.Errorf("全部折叠或展开不接受单个提交")
		}
	case "collapse", "expand":
		merge := false
		for _, co := range s.commits {
			if co.OID == args.Target && historyread.FixedRevision(co.OID) && len(co.Parents) == 2 {
				merge = true
				break
			}
		}
		if !merge || args.Mode == "collapse" && !s.Foldable(args.Target) {
			return nil, fmt.Errorf("请选择已加载且可折叠的合并提交")
		}
	default:
		return nil, fmt.Errorf("无效的历史图操作")
	}
	key, _ := foldsKey(s.folds)
	return &Fold{projection: projection, foldsKey: key, hidden: s.HiddenCursor()}, nil
}

// Apply keeps the top row and the fractional scroll offset. If that row
// disappears into a fold, use the nearest preceding visible commit first.
func (s State) ApplyFold(v *Fold, args FoldRequest, position stdwidgets.ListPosition) (State, bool) {
	folds := maps.Clone(s.folds)
	if folds == nil {
		folds = map[string]bool{}
	}
	switch args.Mode {
	case "collapse":
		folds[args.Target] = true
	case "expand":
		delete(folds, args.Target)
	case "collapse-all":
		for id, on := range s.canFold {
			if on {
				folds[id] = true
			}
		}
	case "expand-all":
		clear(folds)
	case "reveal":
		index := s.FoldIndex()
		for id, on := range folds {
			if on && index.Foldable(id)[v.hidden] {
				delete(folds, id)
			}
		}
	}
	key, _ := foldsKey(folds)
	if key == v.foldsKey {
		return s, false
	}
	before := s.Cursor()
	layout := graph.BuildIndexed(s.commits, folds)
	// Preserve the top commit; if hidden, keep the nearest preceding visible
	// row (or following row) and the original fractional scroll offset.

	visible := make(map[string]int, len(layout.Rows))
	for i, row := range layout.Rows {
		visible[row.Commit.OID] = i
	}
	anchor := max(0, min(position.Row, s.Visible()-1))
	found := false
	for i := anchor; i >= 0 && i < s.Visible(); i-- {
		if row, ok := visible[s.VisibleID(i)]; ok {
			position.Row, found = row, true
			break
		}
	}
	if !found {
		for i := anchor + 1; i < s.Visible(); i++ {
			if row, ok := visible[s.VisibleID(i)]; ok {
				position.Row = row
				break
			}
		}
	}
	next := s.Accept(s.commits, layout)
	next.folds = folds
	return next.Remapped(before).WithPosition(position), true
}
func (s State) FoldTargets(next State) (cmdkernel.Target, cmdkernel.Target) {
	target := func(v GraphSummary) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{GraphFact.Of(&v)}}
	}
	return target(s.GraphSummary()), target(next.GraphSummary())
}

// Revealed opens only those folds that hide the requested commit. A visible
// jump never regenerates the graph or invalidates other row references.
func (s State) Revealed(id string) (State, bool) {
	row := func(v State, i int) (State, bool) {
		return v.Clearing().Adding(id).WithRow(i).WithHiddenCursor(""), true
	}
	for i, visible := range s.VisibleIDs() {
		if visible == id {
			return row(s, i)
		}
	}
	if !slices.ContainsFunc(s.commits, func(c gitread.Commit) bool { return c.OID == id }) {
		return s, false
	}
	folds := maps.Clone(s.folds)
	var index *graph.FoldIndex
	for merge, on := range folds {
		if !on {
			continue
		}
		if index == nil {
			index = s.FoldIndex()
		}
		if index.Foldable(merge)[id] {
			delete(folds, merge)
		}
	}
	next := s.Rebuilt(folds)
	for i, visible := range next.VisibleIDs() {
		if visible == id {
			return row(next, i)
		}
	}
	return s, false
}

func (v Plan) FoldRequest() FoldRequest {
	return FoldRequest{Target: v.Target, Mode: v.Mode, ProjectionToken: v.ProjectionToken}
}

func (s State) FoldAction(id string, on bool) (string, bool) {
	if !s.Foldable(id) && !s.Folded(id) {
		return "", false
	}
	if on {
		return "collapse", true
	}
	return "expand", true
}

func (v *Fold) Check(current *Fold, owner bool) error {
	if !owner || *current != *v {
		return fmt.Errorf("历史图已变化，请重新查询")
	}
	return nil
}

func (v Plan) RevealFold(s State) bool { return v.Mode == "reveal" && s.Row() >= 0 }
