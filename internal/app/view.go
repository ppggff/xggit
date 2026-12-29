package app

// Native mount. Assemble the window frame and display the active scope, comparison and task
// errors.

import (
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/history"
	"xggit/internal/feature/tasks"
	"xggit/internal/preferences"
	"xggit/internal/viewui"

	"xggit/internal/cmdexec"

	"github.com/egoist/mygo/ui"
)

func (a *App) view(c *ui.Context) {
	c.SetZoom(float32(preferences.Zoom(a.prefs.InterfaceZoom)) / 100)
	a.bindClipboard(c)
	a.beginWorkspaceFrame()
	defer a.endWorkspaceFrame(c)
	if theme := a.colors.Theme(); theme != nil {
		viewui.InstallTheme(c, *theme)
	}
	viewui.ConfigureHover(c, a.prefs.HoverModifier)
	a.advanceHistoryWorkers(c)
	a.registerGlobalShortcuts(c)
	a.shellView(c)
	a.commitMessageView(c)
	a.operationsView(c)
	a.logsView(c)
	a.paletteView(c)
	a.versionsView(c)
	a.updatesView(c)
	a.commandPanelView(c)
	a.commandLibraryView(c)
	a.sshOpenView(c)
	a.themeEditorView(c)
	a.managementView(c)
	a.browseView(c)
	a.aboutView(c)
	a.observeLogSoak(c)
}
func historyScope(s *session, locale ...string) (string, string) {
	p := s.current()
	return p.timeline.DescribeScope(p.Kind(), english.Text(locale), func() history.FixedScope {
		return history.FixedScope{Repository: p.repo.Path, Revision: p.SourceRevision(), RawTag: p.tagContent.Raw(),
			Comparison: func() string { return p.Comparison().New }, Working: func() string { return discussion.ScopeLabel(p.Scope()) }, Tag: p.tagContent.Label}
	})
}

func jobErrorFor(c *ui.Context, j *cmdexec.Slot) string {
	return tasks.JobError(j.Err, j.Executor.SSH.Host != "", func(key string) string { return tr(c, key) })
}
