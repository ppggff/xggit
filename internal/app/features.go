package app

// Registration. Bind the ordered feature list to scoped hosts and the four common window
// services.

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/about"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/avatars"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/body"
	"xggit/internal/feature/browse"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/clipboard"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/export"
	"xggit/internal/feature/external"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/files"
	"xggit/internal/feature/history"
	"xggit/internal/feature/keyboard"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/panels"
	"xggit/internal/feature/presentation"
	"xggit/internal/feature/restart"
	"xggit/internal/feature/search"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/tag"
	"xggit/internal/feature/tasks"
	"xggit/internal/feature/theme"
	"xggit/internal/feature/undo"
	"xggit/internal/feature/updates"
	"xggit/internal/feature/versions"
	"xggit/internal/feature/workspace"
)

// registeredFeatures is the only place where a feature package joins the
// application.
func registeredFeatures() []registeredFeature {
	return []registeredFeature{
		bindFeature(avatars.Feature(), observationHost),
		bindFeature(external.Feature(), observationHost),
		bindFeature(presentation.Feature(), func(t availabilityContext) presentation.Host { return displayHost{featureHost{t.App}, t.page} }),
		bindFeature(pages.Feature(), func(t availabilityContext) pages.Host { return openingHost{featureHost{t.App}, t.owner, t.page} }),
		bindFeature(clipboard.Feature(), func(t availabilityContext) clipboard.Host {
			return &clipboardHost{featureHost: featureHost{t.App}, report: t.report.version}
		}),
		bindFeature(panels.Feature(), func(t availabilityContext) panels.Host { return panelsHost{featureHost{t.App}} }),
		bindFeature(tasks.Feature(), func(t availabilityContext) tasks.Host {
			return &taskHost{featureHost: featureHost{t.App}, owner: t.owner, page: t.page}
		}),
		bindFeature(palette.Feature(), func(t availabilityContext) palette.Host { return paletteHost{featureHost{t.App}} }),
		bindFeature(sequence.Feature(), func(t availabilityContext) sequence.Host { return sequenceHost{featureHost{t.App}} }),
		bindFeature(cli.Feature(), func(t availabilityContext) cli.Host {
			return cliHost{featureHost: featureHost{t.App}, before: t.before, report: t.report.version}
		}),
		bindFeature(undo.Feature(), func(t availabilityContext) undo.Host { return undoHost{featureHost{t.App}, t.owner} }),
		bindFeature(workspace.Feature(), func(t availabilityContext) workspace.Host { return workspaceHost{featureHost{t.App}, t.owner, t.page} }),
		bindFeature(about.Feature(), func(t availabilityContext) about.Host { return aboutHost{featureHost{t.App}} }),
		bindFeature(activity.Feature(), func(t availabilityContext) activity.Host { return t.activityHost() }),
		bindFeature(updates.Feature(), func(t availabilityContext) updates.Host { return t.updatesHost() }),
		bindFeature(logs.Feature(), func(t availabilityContext) logs.Host { return t.logsHost() }),
		bindFeature(browse.Feature(), func(t availabilityContext) browse.Host { return t.browseHost() }),
		bindFeature(catalog.Feature(), func(t availabilityContext) catalog.Host { return t.catalogHost() }),
		bindFeature(compare.Feature(), func(t availabilityContext) compare.Host { return t.comparisonHost() }),
		bindFeature(connections.Feature(), func(t availabilityContext) connections.Host { return t.connectionsHost() }),
		bindFeature(blame.Feature(), func(t availabilityContext) blame.Host { return t.blameHost() }),
		bindFeature(export.Feature(), func(t availabilityContext) export.Host { return t.exportHost() }),
		bindFeature(keyboard.Feature(), func(t availabilityContext) keyboard.Host { return t.keyboardHost() }),
		bindFeature(operations.Feature(), func(t availabilityContext) operations.Host { return t.operationsHost() }),
		bindFeature(settings.Feature(), func(t availabilityContext) settings.Host { return t.settingsHost() }),
		bindFeature(theme.Feature(), func(t availabilityContext) theme.Host { return t.themeHost() }),
		bindFeature(restart.Feature(), func(t availabilityContext) restart.Host { return t.restartHost() }),
		bindFeature(history.Feature(), func(t availabilityContext) history.Host {
			return &historyHost{featureHost: featureHost{t.App}, owner: t.owner, page: t.page, source: t.source, present: t.present}
		}),
		bindFeature(discussion.Feature(), func(t availabilityContext) discussion.Host { return &discussionHost{featureHost: featureHost{t.App}} }),
		bindFeature(detail.Feature(), func(t availabilityContext) detail.Host { return &detailHost{pageHost: t.pageHost()} }),
		bindFeature(body.Feature(), func(t availabilityContext) body.Host { return &bodyHost{pageHost: t.pageHost()} }),
		bindFeature(files.Feature(), func(t availabilityContext) files.Host { return t.filesHost() }),
		bindFeature(tag.Feature(), func(t availabilityContext) tag.Host { return newTagHost(t) }),
		bindFeature(versions.Feature(), func(t availabilityContext) versions.Host { return t.versionsHost() }),
		bindFeature(navigator.Feature(), func(t availabilityContext) navigator.Host { return navigatorHost{featureHost{t.App}, t.owner} }),
		bindFeature(sidebar.Feature(), func(t availabilityContext) sidebar.Host { return t.sidebarHost() }),
		bindFeature(favorites.Feature(), func(t availabilityContext) favorites.Host { return t.favoritesHost() }),
		bindFeature(search.Feature(), func(t availabilityContext) search.Host { return t.searchHost() }),
	}
}

// An observation has a state declaration, but needs no service beyond Host.
func observationHost(t availabilityContext) feature.Host { return featureHost{t.App} }

// featureHost gives features the services in feature.Host.
type featureHost struct{ a *App }

func (h featureHost) Closing() bool                    { return h.a.closing }
func (h featureHost) Run() string                      { return h.a.commandRun() }
func (h featureHost) Text(key string) string           { return h.a.tr(key) }
func (h featureHost) StateToken() cmdkernel.StateToken { return h.a.uiStateToken() }
