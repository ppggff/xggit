package app

// Cross-feature coordination. Apply reading preferences to the running services, loaded pages
// and native window.

import (
	"xggit/internal/diagnostic"
	"xggit/internal/feature/settings"

	"github.com/egoist/mygo"
)

func (a *App) syncReadingSettings() {
	a.reconcileAutomation()
	a.updates.Reschedule(a.updatesHost())
	effects := settings.AppliedReading(a.prefs.Values(), a.win != nil)
	if a.actions != nil {
		a.actions.SetEnabled(effects.RecordOperations)
	}
	if effects.Diagnostics != nil {
		diagnostic.Default.Configure(*effects.Diagnostics)
	}
	a.refreshTheme()
	for _, session := range a.sessions.All() {
		for _, page := range session.pages.All() {
			a.configurePageDiff(page)
		}
	}
	a.invalidateNavigator()
	if a.win != nil {
		mygo.App.SetLocale(effects.Language)
		if item := a.about.menuItem; item != nil {
			item.SetLabel(a.tr("关于 xggit"))
		}
		a.win.SetTitle(a.tr("xggit — 只读 Git 浏览器"))
	}
}
