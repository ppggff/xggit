package app

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"

	"github.com/egoist/mygo/ui"
)

// Detached counts and identity, never the fold map, graph or an Undo payload.
type UIHistoryGraphSummary struct {
	CollapsedCount int    `json:"collapsedCount"`
	VisibleCount   int    `json:"visibleCount"`
	HiddenCount    int    `json:"hiddenCount"`
	FoldsKey       string `json:"foldsKey"`
	Cursor         string `json:"cursor,omitempty"`
	CursorVisible  bool   `json:"cursorVisible"`
}

var graphFact = cmdkernel.NewFact[UIHistoryGraphSummary](270, "graph")

type UIHistoryGraphCandidate struct {
	Commit    string `json:"commit"`
	Collapsed bool   `json:"collapsed"`
	Foldable  bool   `json:"foldable"`
	Visible   bool   `json:"visible"`
}

type UIHistoryGraphState struct {
	UIHistoryGraphSummary
	ProjectionToken string                    `json:"projectionToken"`
	FoldableCount   int                       `json:"foldableCount"`
	Candidates      []UIHistoryGraphCandidate `json:"candidates"`
	Omitted         int                       `json:"omitted"`
}

func historyGraphCursor(p *page) string {
	if p.row >= 0 && p.row < len(p.graph.Rows) {
		return p.graph.Rows[p.row].Commit.OID
	}
	return p.hiddenGraphCursor
}

// A hidden cursor has no visible row. Keeping its OID avoids silently moving
// the cursor to a different commit and lets expansion/restart restore it.
func remapHistoryGraphCursor(p *page, id string) {
	p.row, p.hiddenGraphCursor = -1, ""
	for i, row := range p.graph.Rows {
		if row.Commit.OID == id {
			p.row = i
			return
		}
	}
	for _, co := range p.commits {
		if co.OID == id {
			p.hiddenGraphCursor = id
			return
		}
	}
}

func historyFoldsKey(folds map[string]bool) (string, int) {
	ids := make([]string, 0, len(folds))
	for id, on := range folds {
		if on {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(ids, "\x00")))), len(ids)
}

func historyGraphSummary(p *page) UIHistoryGraphSummary {
	key, count := historyFoldsKey(p.folds)
	return UIHistoryGraphSummary{CollapsedCount: count, VisibleCount: len(p.graph.Rows), HiddenCount: len(p.commits) - len(p.graph.Rows), FoldsKey: key, Cursor: historyGraphCursor(p), CursorVisible: p.row >= 0 && p.row < len(p.graph.Rows)}
}

func historyGraphState(p *page) *UIHistoryGraphState {
	if !hasHistory(p) {
		return nil
	}
	v := &UIHistoryGraphState{UIHistoryGraphSummary: historyGraphSummary(p), ProjectionToken: historyProjectionToken(p)}
	for _, on := range p.canFold {
		if on {
			v.FoldableCount++
		}
	}
	projection := historyProjection(p)
	var first *gitread.Commit
	if len(p.commits) > 0 {
		first = &p.commits[0]
	}
	if projection.mergeSource != first || projection.commitCount != len(p.commits) {
		projection.mergeSource, projection.commitCount = first, len(p.commits)
		projection.mergeCount = 0
		projection.mergeIDs = projection.mergeIDs[:0]
		for i := range p.commits {
			co := &p.commits[i]
			if len(co.Parents) == 2 {
				projection.mergeCount++
				if len(projection.mergeIDs) < 128 {
					projection.mergeIDs = append(projection.mergeIDs, co.OID)
				}
			}
		}
	}
	v.Omitted = projection.mergeCount - len(projection.mergeIDs)
	v.Candidates = make([]UIHistoryGraphCandidate, 0, len(projection.mergeIDs))
	for _, id := range projection.mergeIDs {
		_, visible := projection.index.Lookup(id)
		v.Candidates = append(v.Candidates, UIHistoryGraphCandidate{Commit: id, Collapsed: p.folds[id], Foldable: p.canFold[id], Visible: visible})
	}
	return v
}

type historyFoldIntent struct {
	projection, foldsKey, hidden string
}

func historyFoldDisabled(p *page) string {
	if p == nil || !hasHistory(p) || p.restoreUnfinished() {
		return "当前页面不支持折叠历史图"
	}
	return ""
}

func historyFoldFormField(mode, key string) bool {
	return key != "target" || mode == "collapse" || mode == "expand"
}

func prepareHistoryFold(p *page, args cmdexec.Args) (*historyFoldIntent, error) {
	if reason := historyFoldDisabled(p); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	projection := historyProjectionToken(p)
	if args.ProjectionToken != "" && args.ProjectionToken != projection {
		return nil, fmt.Errorf("历史图已变化，请重新查询")
	}
	switch args.Mode {
	case "reveal":
		if args.Target != "" || p.hiddenGraphCursor == "" || p.row >= 0 || p.hasComparisonTable() || !p.selected.Has(p.hiddenGraphCursor) {
			return nil, fmt.Errorf("当前选择未折叠")
		}
	case "collapse-all", "expand-all":
		if args.Target != "" {
			return nil, fmt.Errorf("全部折叠或展开不接受单个提交")
		}
	case "collapse", "expand":
		merge := false
		for _, co := range p.commits {
			if co.OID == args.Target && historyread.FixedRevision(co.OID) && len(co.Parents) == 2 {
				merge = true
				break
			}
		}
		if !merge || args.Mode == "collapse" && !p.canFold[args.Target] {
			return nil, fmt.Errorf("请选择已加载且可折叠的合并提交")
		}
	default:
		return nil, fmt.Errorf("无效的历史图操作")
	}
	key, _ := historyFoldsKey(p.folds)
	return &historyFoldIntent{projection: projection, foldsKey: key, hidden: p.hiddenGraphCursor}, nil
}

func (a *App) applyHistoryFold(v *readLifecycleIntent) error {
	p := v.origin
	now, err := prepareHistoryFold(p, v.args)
	if err != nil {
		return err
	}
	if !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, p)) || *now != *v.fold {
		return fmt.Errorf("历史图已变化，请重新查询")
	}
	folds := maps.Clone(p.folds)
	if folds == nil {
		folds = map[string]bool{}
	}
	switch v.args.Mode {
	case "collapse":
		folds[v.args.Target] = true
	case "expand":
		delete(folds, v.args.Target)
	case "collapse-all":
		for id, on := range p.canFold {
			if on {
				folds[id] = true
			}
		}
	case "expand-all":
		clear(folds)
	case "reveal":
		index := graph.NewFoldIndex(p.commits)
		for id, on := range folds {
			if on && index.Foldable(id)[now.hidden] {
				delete(folds, id)
			}
		}
	}
	key, _ := historyFoldsKey(folds)
	if key == v.fold.foldsKey {
		return nil
	}
	before := historyGraphSummary(p)
	layout := graph.BuildIndexed(p.commits, folds)
	// Preserve the top commit; if hidden, keep the nearest preceding visible
	// row (or following row) and the original fractional scroll offset.
	position := p.historyViewportPosition()
	visible := make(map[string]int, len(layout.Rows))
	for i, row := range layout.Rows {
		visible[row.Commit.OID] = i
	}
	anchor := max(0, min(position.Row, len(p.graph.Rows)-1))
	found := false
	for i := anchor; i >= 0 && i < len(p.graph.Rows); i-- {
		if row, ok := visible[p.graph.Rows[i].Commit.OID]; ok {
			position.Row, found = row, true
			break
		}
	}
	if !found {
		for i := anchor + 1; i < len(p.graph.Rows); i++ {
			if row, ok := visible[p.graph.Rows[i].Commit.OID]; ok {
				position.Row = row
				break
			}
		}
	}
	// Construct only a temporary model to derive the scalar after-summary.
	model := page{historyPageState: historyPageState{commits: p.commits, graph: layout, folds: folds, row: -1}}
	remapHistoryGraphCursor(&model, before.Cursor)
	after := historyGraphSummary(&model)
	if !a.publishReadModel(a.commands.active, "history.graph.applied", cmdkernel.Target{Facts: cmdkernel.Facts{graphFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{graphFact.Of(&after)}}, func() {
		p.folds, p.graph = folds, layout
		p.row, p.hiddenGraphCursor = model.row, model.hiddenGraphCursor
		p.restoreHistoryPosition(position)
		if v.args.Mode == "reveal" && p.row >= 0 {
			p.revealHistoryRow(p.row, ui.Center)
		}

	}) {
		return fmt.Errorf("历史图发布已失效")
	}
	return nil
}

// UI wrappers keep the actual page owner and projection, including background
// pages. Non-actionable nodes/arrow keys retain ordinary table selection.
func (a *App) fold(p *page, id string, on bool) {
	a.foldFrom(p, id, on, "button")
}

func (a *App) foldFrom(p *page, id string, on bool, source string) {
	if !p.canFold[id] && !p.folds[id] {
		return
	}
	mode := "expand"
	if on {
		mode = "collapse"
	}
	if s := a.sessionForPage(p); s != nil {
		a.invokePageCommand("history.fold", source, s, p, cmdexec.Args{Mode: mode, Target: id, ProjectionToken: historyProjectionToken(p)})
	}
}
