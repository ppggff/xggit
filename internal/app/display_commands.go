package app

// Cross-feature coordination. Bind a typed display proposal to a page or application
// settings.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/presentation"
	"xggit/internal/pagekind"
)

type displayPlan func(*App, *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error)

type displayChange struct {
	plan                   displayPlan
	columns, checkpoint    bool
	input, clearsReference bool
}
type displayHost struct {
	featureHost
	page *page
}

func (h displayHost) AllowsInput() bool {
	return hasHistory(h.page) || h.page != nil && h.page.Kind() == pagekind.Search
}
func (h displayHost) ListBlocked() string { return h.page.pageListTopDisabled() }

func (h displayHost) prepare(id string, owner cmdexec.Address, global bool, change displayChange) (feature.Intent[presentation.Host], error) {
	v, err := h.a.prepareDisplay(id, owner, global, change)
	if err != nil {
		return nil, err
	}
	return coordinateRead[presentation.Host](h.a, v), nil
}

func (a *App) prepareDisplay(id string, owner cmdexec.Address, global bool, change displayChange) (*readLifecycleIntent, error) {
	if a.workspaceModalOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	start, err := pages.StartRead(id, a.closing, a.navigationFocus)
	if err != nil {
		return nil, err
	}
	v := &readLifecycleIntent{id: start.Command, route: start.Route, application: global, startFocus: start.Focus, display: &change, operation: (*App).applyReadingPresentation, inline: true}
	if !global {
		if err := a.bindReadOwner(v, owner); err != nil {
			return nil, err
		}
		a.guardPageRead(v, false)
		v.origin.captureBodyComponentPose()
	}
	_, after, _, _, err := change.plan(a, v.origin)
	if err != nil {
		return nil, err
	}
	v.presentation = &after
	return a.readyRead(v)
}
func (h displayHost) Configure(r presentation.EditorRequest) (feature.Intent[presentation.Host], error) {
	change := displayChange{plan: func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
		return a.editorPlan(p, r)
	}}
	return h.prepare("editor.configure", r.Address, r.Scope == "defaults", change)
}
func (h displayHost) Reset(r cmdexec.Address) (feature.Intent[presentation.Host], error) {
	change := displayChange{checkpoint: true, plan: func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
		return a.resetTabPlan(p)
	}}
	return h.prepare("layout.reset", r, false, change)
}
func (h displayHost) Resize(r presentation.ResizeRequest) (feature.Intent[presentation.Host], error) {
	change := displayChange{checkpoint: presentation.Shared(r.Panel), plan: func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
		return a.resizePlan(p, r)
	}}
	return h.prepare("layout.resize", r.Address, !presentation.Shared(r.Panel), change)
}
func (h displayHost) Show(r presentation.PanelRequest) (feature.Intent[presentation.Host], error) {
	change := displayChange{plan: func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
		return a.panelPlan(p, r)
	}}
	return h.prepare("layout.panel", r.Address, r.Panel == "sidebar", change)
}
func (h displayHost) Input(r presentation.InputRequest) (feature.Intent[presentation.Host], error) {
	change := displayChange{input: true, clearsReference: r.ClearsReference(), plan: func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
		if p == nil || p.restoreUnfinished() {
			err = fmt.Errorf("请等待页面恢复完成")
			return
		}
		return a.searchInputPlan(p, r)
	}}
	return h.prepare("search.input", r.Address, false, change)
}
func (h displayHost) Top(owner cmdexec.Address) (feature.Intent[presentation.Host], error) {
	return h.prepare("page.top", owner, false, displayChange{plan: func(_ *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
		before, after, swap, err = p.pageListTopPlan()
		return
	}})
}
