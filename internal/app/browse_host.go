package app

// Native mount. Draw the folder chooser and apply reports against the frame that produced
// them.

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature/browse"
)

func (a *App) browseView(c *ui.Context) {
	if !a.browse.State.Open() {
		return
	}
	frame := a.browseFrame(c)
	report := a.browseComponent().Browser(c, frame)
	if err := a.consumeBrowseReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
}

// browseComponent is apart from the windows that can be open behind it.
func (a *App) browseComponent() *connectionui.Runtime {
	if a.browseUI == nil {
		a.browseUI = connectionui.New()
	}
	return a.browseUI
}

func (a *App) browseFrame(c *ui.Context) connectionview.Snapshot {
	var icons []connectionview.Icon
	for _, name := range browse.Icons {
		icons = append(icons, connectionview.Icon{Name: name, Image: appIcons[name], Color: a.paint(c).Icon(name)})
	}
	return a.browse.Window(a.browseHost(), func(key string) string { return localize(c.Locale(), key) }, connectionview.Values{Style: a.connectionStyle(c)}, icons)
}

// consumeBrowseReport runs what the controls ask for. What was drawn before the
// window changed is left out.
func (a *App) consumeBrowseReport(frame connectionview.Snapshot, report connectionui.Report) error {
	h := a.browseHost()
	if token := a.browse.Report(h).Token; token == "" || token != frame.Values().DraftToken {
		return nil
	}
	for _, input := range report.Inputs {
		if slices.Contains(browse.Inputs(), input.Key) {
			a.registerNativeInput(input.Key, input.Element)
		}
	}
	for _, action := range report.Actions {
		order, ok, err := a.browse.Order(h, frame, action)
		if err != nil || !ok {
			return err
		}
		data, err := json.Marshal(order.Arguments)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: order.Command, Arguments: data, Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}
