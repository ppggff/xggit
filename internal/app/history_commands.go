package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"
)

// Cross-feature coordination. A command may select a commit for detail,
// move to a different tab, or reuse the original page's read lifecycle.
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
	return history.Conditions{History: hasHistory(p), Table: p.hasCommitTable(), File: p.kind == pagekind.File, Search: p.kind == pagekind.Search, Dynamic: p.dynamicReferences(), Restoring: p.restoreUnfinished(), Busy: p.primaryJob.Busy, Reading: filter.reading, Editable: filter.editable, More: p.timeline.More(), Start: p.timeline.Start(), Visible: p.timeline.Visible() > 0, Searched: p.timeline.Criteria().Text != "" || p.timeline.ExactCount() > 0}
}
func (h *historyHost) SelectionPage(args history.SelectRequest) (history.Projection, map[string]bool, error) {
	s, p, err := h.a.historySelectionPage(cmdexec.Args{Repository: args.Repository, Page: args.Page})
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

func (h *historyHost) location(id string, args cmdexec.Args) (feature.Intent[history.Host], error) {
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
			if !v.activate || main == nil || main.kind != pagekind.History || main.repo.Location() != v.source.repo.Location() || main.primaryJob.Busy {
				return nil, fmt.Errorf("主历史尚未就绪")
			}
			// A dormant tab already owns its saved query. Let the location
			// read rebuild it once, without activating the old selection first.
			if saved := main.parkedReading(); saved != nil {
				if !main.inputsRestored || saved.Kind != main.kind || saved.Path != main.repo.Location() {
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
	host search.PageHost
	step feature.Intent[search.PageHost]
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
	args := cmdexec.Args{Present: h.present, Mode: plan.Mode, Target: plan.Target, Repository: plan.Repository, Page: plan.Page, ProjectionToken: plan.ProjectionToken, Worktree: plan.Worktree, Revision: plan.Revision, Scope: plan.Scope, Join: plan.Join, Query: plan.Query, Kind: plan.Kind, Regexp: plan.Regexp, Generation: plan.Generation, Direction: plan.Direction, Path: plan.Path, Since: plan.Since, Until: plan.Until, Enabled: plan.Enabled, Sort: plan.Sort, SelectionToken: plan.SelectionToken, OnlyFile: plan.OnlyFile, Follow: plan.Follow, Name: plan.Name}
	if c := plan.Columns; c != nil {
		args.ColumnOrder, args.ColumnWidths, args.ProjectionToken = c.ColumnOrder, c.ColumnWidths, c.ProjectionToken
		if args.Present["reset"] {
			args.Reset = cmdexec.Bool(c.Reset)
		}
	}
	switch plan.Command {
	case "history.latest", "history.locate":
		return h.location(plan.Command, args)
	case "history.search":
		location, err := a.resolveSearchLocation(args)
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
		_, source, step, err := a.resolveSearchStep(args)
		if err != nil {
			return nil, err
		}
		if step != nil {
			return &codeStep{host: source, step: step}, nil
		}
	}
	v, err := a.resolveReadLifecycle(plan.Command, args)
	if err != nil {
		return nil, err
	}
	return coordinateRead[history.Host](a, v), nil
}
