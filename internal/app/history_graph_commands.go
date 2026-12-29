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

type UIHistoryGraphCandidate = history.GraphCandidate
type UIHistoryGraphState = history.GraphState

func historyGraphCursor(p *page) string          { return p.timeline.Cursor() }
func remapHistoryGraphCursor(p *page, id string) { p.timeline = p.timeline.Remapped(id) }

func historyGraphState(p *page) *UIHistoryGraphState {
	if !hasHistory(p) {
		return nil
	}
	token := historyProjectionToken(p)
	return p.historyProjection.Graph(p.timeline, token)
}

type historyFoldIntent = history.Fold

func prepareHistoryFold(p *page, args history.Plan) (*historyFoldIntent, error) {
	if reason := historyConditionsFor(p).Disabled("history.fold", ""); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return p.timeline.PrepareFold(args.FoldRequest(), historyProjectionToken(p), p.hasComparisonTable())
}
func (a *App) applyHistoryFold(v *readLifecycleIntent) error {
	p := v.origin
	now, err := prepareHistoryFold(p, v.historyPlan)
	if err != nil {
		return err
	}
	if err := v.fold.Check(now, v.originGuard.Matches(a.liveOpenPageGuard(v.owner, p))); err != nil {
		return err
	}
	next, changed := p.timeline.ApplyFold(v.fold, v.historyPlan.FoldRequest(), p.historyViewportPosition())
	if !changed {
		return nil
	}
	before, after := p.timeline.FoldTargets(next)
	if !a.publishReadModel(a.commands.active, "history.graph.applied", before, after, func() {
		p.timeline = next
		p.restoreHistoryPosition(next.Position())
		if v.historyPlan.RevealFold(next) {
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
	mode, ok := p.timeline.FoldAction(id, on)
	if !ok {
		return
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
