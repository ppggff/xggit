package app

// Native mount. Draw the repository welcome page and route reports for its current catalog
// frame.

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/connections"
)

func (a *App) welcome(c *ui.Context) {
	frame := a.welcomeFrame(c)
	report := a.connectionComponent().Welcome(c, frame.model)
	if err := a.consumeConnectionReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
}

// noteCatalogResult keeps what the management window tells about its last command.
func (a *App) noteCatalogResult(result cmdexec.Result) {
	a.catalog.State = a.catalog.State.WithResult(result)
}

// welcomeFrame draws the page that is there while no repository is open.
func (a *App) welcomeFrame(c *ui.Context) connectionFrame {
	f := connectionFrame{run: a.commandRun(), jobs: map[string]UICommandRequest{}}
	b, v := a.connectionForm(c)
	page, model := a.catalog.Welcome(b, v, f.run, a.prefs.RecentRepos, a.connectionIcons(c))
	f.model = model
	store := a.catalog.Store()
	f.current = func() error {
		if a.current() != nil || a.catalog.Store() != store {
			return fmt.Errorf("打开仓库现场已变化")
		}
		return nil
	}
	f.tokens = func() connectionform.Tokens {
		return connectionform.Tokens{Panel: v.PanelToken, Draft: a.draftFormState("repository", "").Token}
	}
	f.order = page.Order
	f.ran = func(id string, result cmdexec.Result) {
		if id == catalog.OpenCommand || id == "catalog.activate" {
			a.noteCatalogResult(result)
		}
	}
	return f
}

// catalogFrame draws the management window: one section for the repositories and
// two for the shared profiles, which belong to the connections.
func (a *App) catalogFrame(c *ui.Context) connectionFrame {
	f := connectionFrame{run: a.commandRun(), jobs: map[string]UICommandRequest{}, inputs: []string{"catalog/query"}}
	b, v := a.connectionForm(c)
	a.catalog.Describe(&v, f.run)
	v.Reading, v.InteractionError = a.catalog.Reading(a.catalogHost()), a.catalogProblem()
	v.QueryLifetime = a.textLifetime("catalog/query")
	v.Job = a.connectionJob(c, &f, "catalog-management", a.catalog.Slot())
	f.current = a.catalog.WindowGuard(v.Reading.Version)
	draftToken := func() string { return a.catalog.DraftToken(f.run, v.Target) }
	var drawing catalog.Drawing
	if profile, ok := a.catalog.State.Shown().ProfileTarget(); ok {
		kind, target := profile.Kind, profile.Target
		draftToken = func() string { return a.draftFormState("profile", profile.Key).Token }
		editor := a.connections.Profiles(b, &v, a.catalog.Snapshot(), connections.ProfileInput{
			Kind: kind, Target: target, Draft: a.catalog.Profile(kind, target), Saved: a.catalog.FreshProfile(kind, target),
			Token: draftToken(), Query: profile.Query, Selected: profile.Selected,
		})
		drawing = catalog.Profiles(editor.Rows, editor.Sources)
	} else {
		drawing = a.catalog.Editor(b, &v, f.run, catalog.WindowInput{Opened: a.openSources(), Servers: connections.Known(a.prefs.SSHProfiles)})
	}
	drawing, f.model = drawing.Frame(b, v, a.connectionIcons(c))
	f.tokens = func() connectionform.Tokens {
		return connectionform.Tokens{Panel: a.catalogToken(), Draft: draftToken()}
	}
	f.order = func(tokens connectionform.Tokens, action connectionui.Action) (connectionform.Order, error) {
		if connections.ProfileAction(action.Kind) {
			return connections.ProfileOrder(v, a.catalog.Profile(v.ProfileKind, v.Target), tokens, action)
		}
		return a.catalog.Order(drawing, tokens, action)
	}
	f.reading = func(r connectionview.Reading) error { return a.catalog.KeepReading(v.Reading.Version, r) }
	f.ran = func(_ string, result cmdexec.Result) { a.noteCatalogResult(result) }
	return f
}
