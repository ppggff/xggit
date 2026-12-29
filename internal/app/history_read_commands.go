package app

// Cross-feature coordination. Bind history proposals to the current page, navigation and
// follow-on reads.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/feature/pages"
)

// prepareHistoryCommand resolves the history feature's choice before starting
// the execution. A filter can replace its own pending read; graph, file and
// reference commands each keep their distinct guards.
func (a *App) prepareHistoryCommand(plan history.Plan) (*readLifecycleIntent, error) {
	id := plan.Command
	path := plan.CommandPath()
	if path.RequiresClearPanel() && a.workspaceModalOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	v, err := a.readingOrigin(id, cmdexec.Address{Repository: plan.Repository, Page: plan.Page})
	if err != nil {
		return nil, err
	}
	s, p := v.owner, v.origin
	v.historyPlan = plan
	v.inline = path.Inline()
	switch path {
	case history.LoadCommand:
		v.load, err = p.timeline.PrepareLoad(historyConditionsFor(p), plan.Mode, p.historyIndex)
		v.operation = readValue((*App).applyHistoryLoad)
	case history.FoldCommand:
		v.fold, err = prepareHistoryFold(p, plan)
		v.operation = readValue((*App).applyHistoryFold)
	case history.ScopeEdit:
		if err = validateHistoryConfiguration(id, plan, s, p); err != nil {
			return nil, err
		}
		v.referenceScope, err = prepareReferenceScope(id, plan, s, p)
		references, err := plan.ScopeOperation(v.referenceScope != nil, err)
		if err != nil {
			return nil, err
		}
		if references {
			v.operation = readValue((*App).applyReferenceScope)
		} else {
			v.operation = readValue((*App).applyHistoryConfiguration)
		}
	case history.SearchCommand, history.InputsCommand:
		v.inputs, err = prepareHistoryInputs(id, plan, p)
		if err == nil && plan.CodeDestination(v.inputs, p.Kind()) {
			v.route = "code.search"
			request := pages.Code(cmdexec.Address{}, cmdexec.Text(v.inputs.Text()), cmdexec.Bool(v.inputs.Regexp()))
			v.pageAction, err = request.Prepare(openingSource{a: a, owner: s, origin: p, v: v})
		}
		v.operation = (*App).applyHistoryInputs
	case history.StepCommand:
		if reason := historyConditionsFor(p).Disabled(id, ""); reason != "" {
			return nil, fmt.Errorf("%s", reason)
		}
		v.operation = (*App).applyHistoryStep
	case history.FileCommand:
		_, err = plan.FileChange(p.fileControls())
		v.operation = readValue((*App).applyFileReadingOptions)
	case history.MainCommand:
		v.operation = (*App).applyMainHistory
	case history.IdentityCommand, history.RelatedCommand:
		v.historyPlan, err = plan.Opening(p.restorePending(), hasHistory(p), func(target string) bool { return historyRowForMetadata(p, target).OID != "" })
		if path == history.IdentityCommand {
			v.operation = readValue((*App).openIdentitySearch)
		} else {
			v.operation = (*App).openRelatedReferences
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

func (a *App) applyHistoryStep(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	return a.stepHistory(e, v.owner, v.origin, v.historyPlan.StepDelta())
}
func (a *App) applyMainHistory(e *cmdexec.Execution) error {
	s := lifecycleOf(e).owner
	a.supersedeNavigation(s)
	a.activateLifecyclePage(s, s.pages.At(0))
	return nil
}
