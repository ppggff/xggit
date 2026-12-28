package app

// Cross-feature coordination. A command may select a commit for detail, move to a different
// tab, or reuse the original page's read lifecycle.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"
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
	filter := p.historyFilter()
	return history.Conditions{History: hasHistory(p), Table: p.hasCommitTable(), File: p.Kind() == pagekind.File, Search: p.Kind() == pagekind.Search, Dynamic: p.dynamicReferences(), Restoring: p.restoreUnfinished(), Busy: p.primaryJob.Busy, Reading: filter.reading, Editable: filter.editable, More: p.timeline.More(), Start: p.timeline.Start(), Visible: p.timeline.Visible() > 0, Searched: p.timeline.Criteria().Text != "" || p.timeline.ExactCount() > 0}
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
	if !choice.Unchanged() || !v.ready && v.reuse == nil {
		if err := a.handoffCollaborationInput(v.owner, v.page); err != nil {
			return nil, err
		}
	}
	return coordinateSelection[history.Host](a, v), nil
}

func (h *historyHost) location(id string, args history.Plan) (feature.Intent[history.Host], error) {
	a := h.a
	var v *historyLocationIntent
	var err error
	if id == "history.latest" || id == "history.locate" {
		latest := id == "history.latest"
		if latest {
			args.Target = "HEAD"
		}
		v, err = a.resolveHistoryLocation(args)
		if err == nil && (latest || h.source == "automation") {
			main := v.owner.pages.At(0)
			if !v.activate || main == nil || main.Kind() != pagekind.History || main.repo.Location() != v.source.repo.Location() || main.primaryJob.Busy {
				return nil, fmt.Errorf("主历史尚未就绪")
			}
			// A dormant tab already owns its saved query. Let the location
			// read rebuild it once, without activating the old selection first.
			if saved := main.parkedReading(); saved != nil {
				if !main.inputsRestored || saved.Kind != main.Kind() || saved.Path != main.repo.Location() {
					return nil, fmt.Errorf("主历史尚未就绪")
				}
				v.dormant = saved
			}
			if !latest && args.Target == "HEAD" {
				v.oid = ""
			}
			v.refreshScope = true
			v.history = main
			v.historyGuard = a.historyOwnerGuard(v.owner, main)
			if latest {
				v.latest = true
				v.target, v.reference, v.oid = "latest", "", ""
			}
		}
	} else {
		return nil, fmt.Errorf("missing location contract: %s", id)
	}
	if err != nil {
		return nil, err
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
	switch plan.Command {
	case "history.find", "history.background", "history.columns":
		return h.display(plan)
	}
	a := h.a
	switch plan.Command {
	case "history.latest", "history.locate":
		return h.location(plan.Command, plan)
	case "history.search":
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
	case "search.navigate":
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
