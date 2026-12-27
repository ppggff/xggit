package app

// Cross-feature coordination. Apply reading preferences to the running services, loaded pages
// and native window.

import (
	"xggit/internal/diagnostic"

	"github.com/egoist/mygo"
)

func (a *App) syncReadingSettings() {
	a.reconcileAutomation()
	a.updates.Reschedule(a.updatesHost())
	if a.actions != nil {
		a.actions.SetEnabled(!a.prefs.OperationsDisabled)
	}
	if a.win != nil && a.prefs.Diagnostics != nil {
		diagnostic.Default.Configure(*a.prefs.Diagnostics)
	}
	a.refreshTheme()
	for _, session := range a.sessions.All() {
		for _, page := range session.pages.All() {
			a.configurePageDiff(page)
		}
	}
	a.invalidateNavigator()
	if a.win != nil {
		mygo.App.SetLocale(a.prefs.Language)
		if item := a.about.menuItem; item != nil {
			item.SetLabel(a.tr("关于 xggit"))
		}
		a.win.SetTitle(a.tr("xggit — 只读 Git 浏览器"))
	}
}
