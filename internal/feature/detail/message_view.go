package detail

import (
	"xggit/internal/cmdexec"
	"xggit/internal/historyrow"
	"xggit/internal/pageview"

	"github.com/egoist/mygo/ui"
)

type MessageInput struct {
	cmdexec.Empty
	Scope  string `json:"scope,omitempty"`
	Target string `json:"target,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Panel  string `json:"panel,omitempty"`
}

// View projects the application panel, never the currently selected commit.
func (p Panel) View(scene, token string, reading pageview.Reading, format historyrow.Format, text func(string) string, control func(string, string, string, MessageInput) pageview.Control, icons map[string]*ui.SVG) pageview.Message {
	co := p.commit
	v := pageview.MessageValues{Scene: scene, Token: token, Open: p.Open(), OID: co.OID, Message: co.Message, People: format.Person(co), Reading: reading}
	v.CopyHash = control("复制完整 hash", "hash", "clipboard.copy", MessageInput{Kind: "hash", Target: co.OID, Scope: "message-panel"})
	v.CopyMessage = control("复制完整 message", "copy", "clipboard.copy", MessageInput{Kind: "message", Target: co.OID, Scope: "message-panel"})
	v.CopyMessage.Tooltip = text("复制完整 commit message")
	v.Close = control("关闭", "", "panel.close", MessageInput{Panel: "message"})
	return pageview.NewMessage(v, []pageview.Label{{Key: "title", Text: text("完整提交信息")}, {Key: "body", Text: text("提交信息正文")}}, []pageview.Icon{{Name: "hash", SVG: icons["hash"]}, {Name: "copy", SVG: icons["copy"]}})
}
