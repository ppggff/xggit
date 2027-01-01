package app

// Native mount. Present update state and route installation and restart actions from the
// current panel.

import (
	"encoding/json"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/updates"
	"xggit/internal/updatesui"
	"xggit/internal/updatesview"
)

func (a *App) updatesPanel(c *ui.Context) updates.Panel {
	paint := a.paint(c)
	return a.updates.Panel(a.updatesHost(), updates.Frame{
		Text: func(key string) string { return localize(c.Locale(), key) },
		Disabled: func(command string) string {
			d := commandSummaryFor(command)
			return a.summaryDisabled(d, commandInput{})
		},
		Restart: updates.Action{Command: "app.restart", Arguments: cmdexec.EncodeArgs(restartInput{ProjectionToken: a.restarts.Token(a.restartHost())})},
		Style: updatesview.Values{
			PrimaryDecorated:  paint.Decorated("primary"),
			PrimaryBackground: paint.Widget("primary.background"), PrimaryHover: paint.Widget("primary.hover"),
			PrimaryPressed: paint.Widget("primary.pressed"), PrimaryText: paint.Widget("primary.text"),
		},
	})
}

func (a *App) consumeUpdatesActions(p updates.Panel, actions []updatesui.Action) error {
	for _, action := range actions {
		chosen, err := p.ResolveAction(a.updatesHost(), action)
		if err != nil {
			return err
		}
		session := a.updates.State.Session()
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: chosen.Command, Arguments: json.RawMessage(chosen.Arguments), Source: action.Source})
		a.updates.State = a.updates.State.AfterAction(session, result)
		return a.updates.State.ActionError()
	}
	return nil
}

func (a *App) updatesView(c *ui.Context) {
	if !a.updates.State.Open() {
		return
	}
	if a.updatesUI == nil {
		a.updatesUI = updatesui.New()
	}
	panel := a.updatesPanel(c)
	a.consumeUpdatesActions(panel, a.updatesUI.Render(c, panel.Model))
}

type restartInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
}
