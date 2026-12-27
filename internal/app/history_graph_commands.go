package app

// Cross-feature coordination. Describe graph candidates, selection and receipt facts for the
// displayed history.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"

	"github.com/egoist/mygo/ui"
)

// Application coordination. The page retains the current projection cache,
// and a committed graph change may request a native scroll.
type UIHistoryGraphSummary = history.GraphSummary

var graphFact = history.GraphFact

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

func historyGraphCursor(p *page) string          { return p.timeline.Cursor() }
func remapHistoryGraphCursor(p *page, id string) { p.timeline = p.timeline.Remapped(id) }

func historyGraphState(p *page) *UIHistoryGraphState {
	if !hasHistory(p) {
		return nil
	}
	v := &UIHistoryGraphState{UIHistoryGraphSummary: historyGraphSummary(p), ProjectionToken: historyProjectionToken(p)}
	v.FoldableCount = p.timeline.FoldableCount()
	projection := historyProjection(p)
	first := p.timeline.CommitKey()
	if projection.mergeSource != first || projection.commitCount != p.timeline.Len() {
		projection.mergeSource, projection.commitCount = first, p.timeline.Len()
		projection.mergeCount = 0
		projection.mergeIDs = projection.mergeIDs[:0]
		for i := range p.timeline.Len() {
			if p.timeline.IsMerge(i) {
				projection.mergeCount++
				if len(projection.mergeIDs) < 128 {
					projection.mergeIDs = append(projection.mergeIDs, p.timeline.ID(i))
				}
			}
		}
	}
	v.Omitted = projection.mergeCount - len(projection.mergeIDs)
	v.Candidates = make([]UIHistoryGraphCandidate, 0, len(projection.mergeIDs))
	for _, id := range projection.mergeIDs {
		_, visible := projection.index.Lookup(id)
		v.Candidates = append(v.Candidates, UIHistoryGraphCandidate{Commit: id, Collapsed: p.timeline.Folded(id), Foldable: p.timeline.Foldable(id), Visible: visible})
	}
	return v
}

type historyFoldIntent = history.Fold

func historyGraphSummary(p *page) UIHistoryGraphSummary { return p.timeline.GraphSummary() }
func historyFoldRequest(args history.Plan) history.FoldRequest {
	return history.FoldRequest{Target: args.Target, Mode: args.Mode, ProjectionToken: args.ProjectionToken}
}
func prepareHistoryFold(p *page, args history.Plan) (*historyFoldIntent, error) {
	if reason := historyConditionsFor(p).Disabled("history.fold", ""); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return p.timeline.PrepareFold(historyFoldRequest(args), historyProjectionToken(p), p.hasComparisonTable())
}
func (a *App) applyHistoryFold(v *readLifecycleIntent) error {
	p := v.origin
	now, err := prepareHistoryFold(p, v.historyPlan)
	if err != nil {
		return err
	}
	if !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, p)) || *now != *v.fold {
		return fmt.Errorf("历史图已变化，请重新查询")
	}

	next, changed := p.timeline.ApplyFold(v.fold, historyFoldRequest(v.historyPlan), p.historyViewportPosition())
	if !changed {
		return nil
	}
	before, after := p.timeline.FoldTargets(next)
	if !a.publishReadModel(a.commands.active, "history.graph.applied", before, after, func() {
		p.timeline = next
		p.restoreHistoryPosition(next.Position())
		if v.historyPlan.Mode == "reveal" && next.Row() >= 0 {
			p.revealHistoryRow(next.Row(), ui.Center)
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
	if !p.timeline.Foldable(id) && !p.timeline.Folded(id) {
		return
	}
	mode := "expand"
	if on {
		mode = "collapse"
	}
	if s := a.sessionForPage(p); s != nil {
		a.invokePageCommand("history.fold", source, s, p, historyFoldInput{Mode: mode, Target: id, ProjectionToken: historyProjectionToken(p)})
	}
}

type historyFoldInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
}

func (v historyFoldInput) WithOwner(owner cmdexec.Address) cmdexec.Payload {
	v.Repository, v.Page = owner.Repository, owner.Page
	return v
}
