package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/updatesui"
	"xggit/internal/updatesview"
)

func (a *App) consumeUpdatesActions(f updatesFrame, actions []updatesui.Action) error {
	v := f.model.Values()
	for _, action := range actions {
		if a.closing || !a.updates.open || a.commandRun() != f.run || a.updates.panelSession != f.session || a.updatesScene() != v.Scene || action.Scene != v.Scene {
			return fmt.Errorf("原更新面板已变化")
		}
		if action.Source != "button" && (action.Source != "internal" || action.Kind != updatesview.Close) {
			return fmt.Errorf("未知更新事件来源")
		}
		request := UICommandRequest{Version: UICommandSchema, ID: "panel.close", Arguments: cmdexec.EncodeArgs(cmdexec.Args{Panel: "updates"}), Source: action.Source}
		if action.Kind != updatesview.Close {
			original, ok := f.requests[action.Kind]
			if !ok || action.Key != f.keys[action.Kind] || action.Token != v.Token || a.updateProjectionToken() != v.Token {
				return fmt.Errorf("原更新动作已失效")
			}
			request = original
		}
		result := a.ExecuteUICommand(request)
		a.updates.actionErrorSession = f.session
		a.updates.actionError = ""
		if result.Error != nil {
			a.updates.actionError = result.Error.Message
			return fmt.Errorf("%s", result.Error.Message)
		}
		return nil
	}
	return nil
}
func (a *App) updatesView(c *ui.Context) {
	if !a.updates.open {
		return
	}
	if a.updatesUI == nil {
		a.updatesUI = updatesui.New()
	}
	frame := a.updatesProjection(c)
	actions := a.updatesUI.Render(c, frame.model)
	a.consumeUpdatesActions(frame, actions)
}
