package panels

import (
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/shellview"

	"github.com/egoist/mygo/ui"
)

// StatusControls is used synchronously while building one frame. Only
// command payloads for displayed controls reach the host's request table.
type StatusControls struct {
	Text  func(string) string
	Icon  func(string) ui.Color
	Token func() string
	Bind  func(key, id string, args []byte)
}
type statusInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Target          string `json:"target,omitempty"`
	Kind            string `json:"kind,omitempty"`
	Panel           string `json:"panel,omitempty"`
}

func (n State) Status(v *shellview.Status, now time.Time, controls StatusControls) {
	active := n.Active(now)
	v.DetailsText = controls.Text("原始详情")
	unread, unreadError := n.Unread()
	v.UnreadError = unreadError
	v.HistoryLabel, v.EmptyLabel = controls.Text("历史记录"), controls.Text("暂无通知记录")
	v.DetailsLabel, v.HideDetailsLabel = controls.Text("查看原始详情"), controls.Text("收起原始详情")
	v.Title = controls.Text("通知记录")
	v.Summary = controls.Text("通知记录")
	if v.UnreadError {
		v.Summary = controls.Text("通知：有未读错误")
	}
	v.Collapse = controls.Text("收起通知")
	historyAction := func(key, mode, label string) shellview.Control {
		controls.Bind(key, "notification.history", cmdexec.EncodeArgs(statusInput{Mode: mode, ProjectionToken: controls.Token()}))
		return shellview.Control{Key: key, Label: label}
	}
	if unread > 0 {
		v.ReadHistory = historyAction("read-history", "read", "")
	}
	if unread < n.Count() {
		v.ClearRead = historyAction("clear-read", "clear-read", controls.Text("清除已读"))
	}

	copyNotice := func(entry Record, key string) shellview.Control {
		label := controls.Text("复制通知内容")
		controls.Bind(key, "clipboard.copy", cmdexec.EncodeArgs(statusInput{Kind: "notification", Target: entry.ID}))
		return shellview.Control{Key: key, Label: label, Tooltip: label, Color: controls.Icon("copy")}
	}
	updateAction := func(entry Record) shellview.Control {
		if entry.Kind != Update {
			return shellview.Control{}
		}
		key, label := "update:"+entry.ID, controls.Text("查看更新")
		controls.Bind(key, "app.updates", nil)
		return shellview.Control{Key: key, Label: label}
	}
	for i := range n.Count() {
		entry := n.At(i)
		if entry.Unread && entry.Kind == Update {
			v.Unread = true
			if !v.UnreadError {
				v.Summary = controls.Text("通知：有未读消息")
			}
		}
		summary := ""
		if entry.Message == "无效历史组件阅读位置" || entry.Message == "无效侧栏阅读位置" {
			summary = controls.Text("阅读位置校验提示")
		}
		v.History = append(v.History, shellview.Notice{ID: entry.ID, Message: Message(entry, controls.Text), Summary: summary, Date: entry.At.Local().Format("01-02 15:04"), Copy: copyNotice(entry, "copy:"+entry.ID), Action: updateAction(entry)})
	}
	if active.ID != "" {
		failure := active.IsError()
		v.Active = shellview.Notice{ID: active.ID, Message: Message(active, controls.Text), Failure: failure, Action: updateAction(active)}
		if active.Kind != "copied" {
			v.Active.Copy = copyNotice(active, "copy-active")
		}
		if !failure {
			v.Seconds = float32(active.At.Add(Duration).Sub(now).Seconds())
		}
		label, panel := controls.Text("关闭通知"), "notification"
		if active.Kind == "exported" {
			label, panel = controls.Text("关闭导出提示"), "export-notice"
		}
		v.Close = shellview.Control{Key: "close-notice", Label: label, Tooltip: label, Color: controls.Icon("close")}
		controls.Bind(v.Close.Key, "panel.close", cmdexec.EncodeArgs(statusInput{Panel: panel, ProjectionToken: active.ID}))
	}
}
