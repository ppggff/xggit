package app

// Cross-feature coordination. A command may select a commit for detail, move to a different
// tab, or reuse the original page's read lifecycle.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
)

type historyHost struct {
	featureHost
	owner   *session
	page    *page
	source  string
	present map[string]bool
}

func (h *historyHost) Conditions() history.Conditions { return historyConditionsFor(h.page) }
func historyConditionsFor(p *page) history.Conditions {
	if p == nil {
		return history.Conditions{}
	}
	return p.timeline.PageConditions(p.Kind(), p.hasComparisonTable(), p.restoreUnfinished(), p.primaryJob.Busy, p.historyFilter())
}
func (h *historyHost) SelectionPage(args history.SelectRequest) (history.Projection, map[string]bool, error) {
	s, p, err := h.a.historySelectionPage(cmdexec.Address{Repository: args.Repository, Page: args.Page})
	if err != nil {
		return history.Projection{}, nil, err
	}
	h.owner, h.page = s, p
	return h.a.selectionProjection(s, p), h.present, nil
}

func (h *historyHost) InstallSelection(choice *history.Choice) (feature.Intent[history.Host], error) {
	a := h.a
	v := a.bindSelection(h.owner, h.page, choice)
	if choice.NeedsHandoff(v.ready, v.reuse != nil) {
		if err := a.handoffCollaborationInput(v.owner, v.page); err != nil {
			return nil, err
		}
	}
	return coordinateSelection[history.Host](a, v), nil
}

func (h *historyHost) location(id string, args history.Plan) (feature.Intent[history.Host], error) {
	a := h.a
	route, err := args.LocateRoute(id, h.source)
	if err != nil {
		return nil, err
	}
	v, err := a.resolveHistoryLocation(route.Request)
	if err != nil {
		return nil, err
	}
	if route.Main {
		main := v.owner.pages.At(0)
		facts := history.MainLocation{Active: v.activate, Present: main != nil}
		if main != nil && v.activate && main.repo != nil {
			facts.Kind, facts.SameRepository, facts.Busy = main.Kind(), main.repo.Location() == v.source.repo.Location(), main.primaryJob.Busy
			v.dormant = main.parkedReading()
			if saved := v.dormant; saved != nil {
				facts.Dormant, facts.Inputs = true, main.inputsRestored
				facts.MatchingSnapshot = saved.Kind == main.Kind() && saved.Path == main.repo.Location()
			}
		}
		if err := facts.Check(); err != nil {
			return nil, err
		}
		v.target, v.reference, v.oid = route.MainTarget(v.target, v.reference, v.oid)
		v.refreshScope, v.history, v.latest = true, main, route.Latest
		v.historyGuard = a.historyOwnerGuard(v.owner, main)
	}
	return coordinateLocation[history.Host](a, v), nil
}

// A result step over code matches continues under the search feature's
// guard. It has no history selection or page-read attachment.
type codeStep struct {
	host search.Host
	step feature.Intent[search.Host]
}

func (s *codeStep) Start(history.Host) (feature.Start, error) {
	start, err := s.step.Start(s.host)
	if err != nil {
		return feature.Start{}, err
	}
	release := start.Release
	start.Release = func() {
		if release != nil {
			release()
		}
		*s = codeStep{}
	}
	return start, nil
}
func (s *codeStep) Apply(_ history.Host, e *cmdexec.Execution) error { return s.step.Apply(s.host, e) }
func (s *codeStep) TaskGuard(generation uint64) cmdkernel.Guard {
	if v, ok := s.step.(feature.Reader); ok {
		return v.TaskGuard(generation)
	}
	return feature.Gone()
}

func (h *historyHost) Coordinate(plan history.Plan) (feature.Intent[history.Host], error) {
	a := h.a
	path := plan.CommandPath()
	switch path {
	case history.FindDisplay, history.BackgroundDisplay, history.ColumnsDisplay:
		return h.display(path, plan)
	case history.LocationCommand:
		return h.location(plan.Command, plan)
	case history.SearchCommand:
		location, err := a.resolveSearchLocation(plan)
		if err != nil {
			return nil, err
		}
		if location != nil {
			return coordinateLocation[history.Host](a, location), nil
		}
		if err := h.page.timeline.CheckSearch(plan, h.Conditions()); err != nil {
			return nil, err
		}
	case history.StepCommand:
		_, source, step, err := a.resolveSearchStep(plan)
		if err != nil {
			return nil, err
		}
		if step != nil {
			return &codeStep{host: source, step: step}, nil
		}
	}
	v, err := a.prepareHistoryCommand(plan)
	if err != nil {
		return nil, err
	}
	return coordinateRead[history.Host](a, v), nil
}
