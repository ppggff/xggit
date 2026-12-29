package app

// Native mount. Match message reports and scroll positions to the mounted commit document.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/detail"
	"xggit/internal/pageui"
	"xggit/internal/pageview"
	viewstate "xggit/internal/viewstate"

	"github.com/egoist/mygo/ui"
)

type messageFrame struct {
	scene, token string
	model        pageview.Message
	requests     map[string]UICommandRequest
}

func (a *App) messageScene() string {
	return fmt.Sprintf("message:%s:%d", a.commandRun(), a.messagePanel.Session())
}
func (a *App) messageToken() string { return cmdkernel.Key(a.messagePanel.Summary()) }
func (a *App) messageReadingValue() pageview.Reading {
	if a.pageUI != nil && a.messagePanel.Open() {
		pose, ok := a.pageUI.MessageReading()
		if ok && pose.Ready && pose.Scene == a.messageScene() && pose.DocumentID == a.messageToken() && viewstate.ValidCoordinate(float64(pose.X)) && viewstate.ValidCoordinate(float64(pose.Y)) {
			return pageview.Reading{X: pose.X, Y: pose.Y}
		}
	}
	return pageview.Reading{X: a.messagePanel.X(), Y: a.messagePanel.Y()}
}
func (a *App) captureMessageComponentPose() {
	reading := a.messageReadingValue()
	a.messagePanel = a.messagePanel.At(reading.X, reading.Y)
}
func (a *App) projectMessage(c *ui.Context) messageFrame {
	f := messageFrame{scene: a.messageScene(), token: a.messageToken(), requests: map[string]UICommandRequest{}}
	control := func(label, icon, id string, args detail.MessageInput) pageview.Control {
		key := id + ":" + cmdkernel.Key(args)
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "button"}
		color := a.paint(c).Control(icon)
		return pageview.Control{IconColor: color, Key: key, Label: tr(c, label), Tooltip: tr(c, label), Icon: icon}
	}
	f.model = a.messagePanel.View(f.scene, f.token, a.messageReadingValue(), english.History(c.Locale()), english.Text([]string{c.Locale()}), control, appIcons)
	return f
}
func (a *App) consumeMessageReport(frame messageFrame, report pageui.Report) error {
	if a.closing || report.Scene != frame.scene || report.Token != frame.token || frame.scene != a.messageScene() || frame.token != a.messageToken() {
		return fmt.Errorf("消息场景已变化")
	}
	a.captureMessageComponentPose()
	for _, action := range report.Actions {
		if action.Scene != frame.scene || action.Token != frame.token || action.Source != "button" && action.Source != "internal" || frame.scene != a.messageScene() || frame.token != a.messageToken() {
			return fmt.Errorf("原消息意图已失效")
		}
		request, ok := frame.requests[action.Key]
		if err := detail.CheckMessageControl(action.Source, request.ID, ok); err != nil {
			return err
		}
		request.Source = action.Source
		result := a.ExecuteUICommand(request)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}
func (a *App) commitMessageView(c *ui.Context) {
	a.bindClipboard(c)
	a.ensurePageUI()
	frame := a.projectMessage(c)
	report := a.pageUI.RenderMessage(c, frame.model)
	if err := a.consumeMessageReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
}
