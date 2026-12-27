package app

// Native mount. Match message reports and scroll positions to the mounted commit document.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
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
func (a *App) messageToken() string { return cmdkernel.Key(a.commitMessageState()) }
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
	control := func(label, icon, id string, args messageInput) pageview.Control {
		key := id + ":" + cmdkernel.Key(args)
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "button"}
		color := a.paint(c).Control(icon)
		return pageview.Control{IconColor: color, Key: key, Label: tr(c, label), Tooltip: tr(c, label), Icon: icon}
	}
	co := a.messagePanel.Commit()
	v := pageview.MessageValues{Scene: f.scene, Token: f.token, Open: a.messagePanel.Open(), OID: co.OID, Message: co.Message, People: personTooltip(co, c.Locale()), Reading: a.messageReadingValue()}
	v.CopyHash = control("复制完整 hash", "hash", "clipboard.copy", messageInput{Kind: "hash", Target: co.OID, Scope: "message-panel"})
	v.CopyMessage = control("复制完整 message", "copy", "clipboard.copy", messageInput{Kind: "message", Target: co.OID, Scope: "message-panel"})
	v.CopyMessage.Tooltip = tr(c, "复制完整 commit message")
	v.Close = control("关闭", "", "panel.close", messageInput{Panel: "message"})
	f.model = pageview.NewMessage(v, []pageview.Label{{Key: "title", Text: tr(c, "完整提交信息")}, {Key: "body", Text: tr(c, "提交信息正文")}}, []pageview.Icon{{Name: "hash", SVG: appIcons["hash"]}, {Name: "copy", SVG: appIcons["copy"]}})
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
		if !ok {
			return fmt.Errorf("消息控件缺少正式命令")
		}
		if action.Source == "internal" && request.ID != "panel.close" {
			return fmt.Errorf("未知消息原生关闭来源")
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

type messageInput struct {
	cmdexec.Empty
	Scope  string `json:"scope,omitempty"`
	Target string `json:"target,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Panel  string `json:"panel,omitempty"`
}
