package app

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/about"
	"xggit/internal/feature/sidebar"
)

// registeredFeatures is the only place where a feature package joins the
// application.
func registeredFeatures() []registeredFeature {
	return []registeredFeature{
		bindFeature(about.Feature(), func(t availabilityContext) about.Host { return aboutHost{featureHost{t.App}} }),
		bindFeature(sidebar.Feature(), func(t availabilityContext) feature.Host { return featureHost{t.App} }),
	}
}

// featureHost gives features the services in feature.Host.
type featureHost struct{ a *App }

func (h featureHost) Closing() bool                    { return h.a.closing }
func (h featureHost) Run() string                      { return h.a.commandRun() }
func (h featureHost) Text(key string) string           { return h.a.tr(key) }
func (h featureHost) StateToken() cmdkernel.StateToken { return h.a.uiStateToken() }

// featureDefinition lists a feature's command among the application's own.
func featureDefinition(id string) commandDefinition {
	for _, f := range registeredFeatures() {
		for _, c := range f.commands {
			if c.ID == id {
				return commandDefinition{handler: featureHandler(id), contract: contract(c.Availability, c.State, c.Result), admission: c.Admission, undo: undoNone, UICommandSpec: UICommandSpec{ID: id, Title: c.Title, Parameters: c.Parameters}, action: c.Action}
			}
		}
	}
	panic(fmt.Sprintf("no feature provides the command %s", id))
}
