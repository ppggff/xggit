package app

// Cross-feature coordination. Bind history proposals to the current page, navigation and
// follow-on reads.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/feature/pages"
	"xggit/internal/pagekind"
)

// prepareHistoryCommand resolves the history feature's choice before starting
// the execution. A filter can replace its own pending read; graph, file and
// reference commands each keep their distinct guards.
func (a *App) prepareHistoryCommand(plan history.Plan) (*readLifecycleIntent, error) {
	id := plan.Command
	if (id == "search.navigate" || id == "file.history.configure" || id == "history.fold") && a.workspaceModalOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	v, err := a.readingOrigin(id, cmdexec.Address{Repository: plan.Repository, Page: plan.Page})
	if err != nil {
		return nil, err
	}
	s, p := v.owner, v.origin
	v.historyPlan = plan
	switch id {
	case "history.load":
		v.load, err = prepareHistoryLoad(p, plan)
		v.operation = readValue((*App).applyHistoryLoad)
	case "history.fold":
		v.fold, err = prepareHistoryFold(p, plan)
		v.inline = true
		v.operation = readValue((*App).applyHistoryFold)
	case "history.order", "history.condition.remove", "history.scope":
		if err = validateHistoryConfiguration(id, plan, s, p); err != nil {
			return nil, err
		}
		v.referenceScope, err = prepareReferenceScope(id, plan, s, p)
		if v.referenceScope != nil {
			v.operation = readValue((*App).applyReferenceScope)
		} else if id != "history.scope" {
			v.operation = (*App).applyHistoryOrdering
		} else if err == nil {
			return nil, fmt.Errorf("missing formal reading execution contract: %s", id)
		}
	case "history.search", "history.filter.add", "history.filters.clear":
		v.inputs, err = prepareHistoryInputs(id, plan, p)
		if err == nil && v.inputs != nil && id == "history.search" && v.inputs.Kind() == "版本代码" && p.Kind() != pagekind.Search {
			v.route = "code.search"
			request := pages.Code(cmdexec.Address{}, cmdexec.Text(v.inputs.Text()), cmdexec.Bool(v.inputs.Regexp()))
			v.pageAction, err = request.Prepare(openingSource{a: a, owner: s, origin: p, v: v})
		}
		v.operation = (*App).applyHistoryInputs
	case "search.navigate":
		if reason := historyResultsDisabled(p, id); reason != "" {
			return nil, fmt.Errorf("%s", reason)
		}
		v.operation = (*App).applyHistoryStep
	case "file.history.configure":
		err = validateFileReadingOptions(id, plan, p)
		v.inline = true
		v.operation = readValue((*App).applyFileReadingOptions)
	case "history.main":
		v.operation = (*App).applyMainHistory
	case "identity.search", "history.related.open":
		v.historyPlan, err = plan.Opening(p.restorePending(), hasHistory(p), func(target string) bool { return historyRowForMetadata(p, target).OID != "" })
		if id == "identity.search" {
			v.operation = readValue((*App).openIdentitySearch)
		} else {
			v.operation = (*App).applyRelatedHistory
		}
	default:
		return nil, fmt.Errorf("missing formal reading resolver: %s", id)
	}
	if err != nil {
		return nil, err
	}
	a.guardPageRead(v, false)
	return a.finishReadPreparation(v)
}

func (a *App) applyHistoryOrdering(e *cmdexec.Execution) error {
	a.applyHistoryConfiguration(lifecycleOf(e))
	return nil
}

func (a *App) applyHistoryStep(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	delta := 1
	if v.historyPlan.Direction == "previous" {
		delta = -1
	}
	return a.stepHistory(e, v.owner, v.origin, delta)
}
func (a *App) applyMainHistory(e *cmdexec.Execution) error {
	s := lifecycleOf(e).owner
	cancelResultOpen(s)
	a.stopRepositoryOpen()
	s.locateJob.Stop()
	s.stopWorktreeRead()
	a.activateLifecyclePage(s, s.pages.At(0))
	return nil
}
func (a *App) applyRelatedHistory(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	a.openRelatedReferences(v.owner, v.origin, v.historyPlan.Target)
	return nil
}
